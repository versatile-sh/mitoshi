package e2ereport

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const minute = int64(60000)

type job struct {
	artifact, project string
	shard, of         int
	after             time.Duration
	retried           bool
	untimed           bool
}

func (j job) report(part string) *Report {
	start := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC).Add(j.after)
	r := &Report{Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightBlob, Status: "passed", Shard: j.shard, Shards: j.of, Part: part}
	took := int64(0)
	attempt := func(status string, ms int64) model.E2EAttempt {
		at := start.Add(time.Duration(took) * time.Millisecond)
		took += ms
		return model.E2EAttempt{Status: status, StartedAt: &at, DurationMS: &ms, Worker: new(int), Parallel: new(int)}
	}
	rec := model.E2ETestRecord{Test: model.E2ETest{Spec: "a.spec.ts", Project: j.project, TitlePath: []string{fmt.Sprintf("works %d", j.shard)}, Outcome: model.E2EPassed, Expected: "passed"}}
	if j.retried {
		rec.Test.Outcome = model.E2EFlaky
		rec.Attempts = append(rec.Attempts, attempt("failed", minute/2))
	}
	rec.Attempts = append(rec.Attempts, attempt("passed", minute))
	if !j.untimed {
		r.StartedAt, r.DurationMS = &start, &took
	}
	r.Tests = []model.E2ETestRecord{rec}
	r.place(newRoom(), 0)
	return r
}

func upload(jobs ...job) []*Artifact {
	out := make([]*Artifact, len(jobs))
	for i, j := range jobs {
		out[i] = &Artifact{ID: int64(i + 1), Name: j.artifact, Reports: []*Report{j.report("report.zip")}}
	}
	return out
}

func timeline(t *testing.T, arts []*Artifact) model.E2ETimeline {
	t.Helper()
	runs, notes := Build("run", arts)
	rec := model.E2ERecord{Runs: runs, Coverage: notes}
	got := e2estats.Timeline(rec.Report(), rec.Details())
	seen := map[string]bool{}
	for _, l := range got.Lanes {
		if l.Machine == "" || !strings.Contains(l.ID, l.Machine) || seen[l.ID] {
			t.Errorf("lane %q of machine %q", l.ID, l.Machine)
		}
		seen[l.ID] = true
		for i := 1; i < len(l.Spans); i++ {
			if a, b := l.Spans[i-1], l.Spans[i]; b.OffsetMS < a.OffsetMS+a.DurationMS {
				t.Errorf("lane %q runs %q and %q at the same time", l.ID, a.Title, b.Title)
			}
		}
	}
	return got
}

func TestAShardThatOnlySomeMachinesReportedIsMissing(t *testing.T) {
	t.Parallel()
	matrix := func(sameProject bool, names ...string) (out []job) {
		for i, name := range names {
			artifact, n := name[:len(name)-2], int(name[len(name)-1]-'0')
			j := job{artifact: name, project: artifact, shard: n, of: 3, after: time.Duration(i) * time.Second}
			if sameProject {
				j.project = "chromium"
			}
			out = append(out, j)
		}
		return out
	}
	twice := matrix(true, "linux-1", "linux-2", "linux-3", "again-2")
	twice[3].after = twice[1].after
	untimed := matrix(true, "linux-1", "linux-2", "linux-3")
	untimed[1].untimed = true
	other := matrix(false, "chromium-1", "chromium-3", "chromium-2", "setup-1", "setup-2")
	other[3].of, other[4].of = 2, 2
	lost := slices.Delete(slices.Clone(other), 4, 5)
	for name, c := range map[string]struct {
		jobs              []job
		reported, missing []int
		count             int
	}{
		"browser by shard":                  {matrix(false, "chromium-1", "chromium-2", "chromium-3", "firefox-1", "firefox-3"), []int{1, 2, 3}, []int{2}, 1},
		"system by shard":                   {matrix(true, "linux-1", "linux-2", "linux-3", "windows-1", "windows-3"), []int{1, 2, 3}, []int{2}, 1},
		"two machines of one shard":         {matrix(false, "chromium-1", "firefox-1", "webkit-1", "chromium-2", "firefox-3", "webkit-3", "chromium-3"), []int{1, 2, 3}, []int{2}, 2},
		"a shard no machine reported":       {matrix(false, "chromium-1", "chromium-3", "firefox-1", "firefox-3"), []int{1, 3}, []int{2}, 2},
		"both complete":                     {matrix(false, "chromium-1", "chromium-2", "chromium-3", "firefox-1", "firefox-2", "firefox-3"), []int{1, 2, 3}, []int{}, 0},
		"one report uploaded twice":         {twice, []int{1, 2, 3}, []int{}, 0},
		"a report without times":            {untimed, []int{1, 2, 3}, []int{}, 0},
		"two suites with their own shards":  {other, []int{1, 2, 3}, []int{}, 0},
		"a shard lost in the smaller suite": {lost, []int{1, 2, 3}, []int{2}, 1},
	} {
		runs, notes := Build("run", upload(c.jobs...))
		s := runs[0].Run.Shards
		if s == nil || s.Total != 3 || !slices.Equal(s.Reported, c.reported) || !slices.Equal(s.Missing, c.missing) {
			t.Errorf("%s: shards = %+v", name, s)
		}
		if complete := runs[0].Run.Status == "passed"; complete != (c.count == 0) {
			t.Errorf("%s: status = %q", name, runs[0].Run.Status)
		}
		for _, n := range notes {
			if n.Reason == model.SkipMissingShard && (c.count == 0 || n.Shard != c.missing[0] || n.Count != c.count) {
				t.Errorf("%s: note = %+v", name, n)
			}
		}
		if len(c.missing) > 0 && !hasNote(notes, model.SkipMissingShard, c.missing[0]) {
			t.Errorf("%s: notes = %+v", name, notes)
		}
	}
	runs, notes := Build("run", upload(twice...))
	if got := runs[0].Tests[1]; got.Test.Duplicate || len(got.Attempts) != 1 || len(notes) != 0 {
		t.Errorf("a report uploaded twice = %+v with %d attempts, notes %+v", got.Test, len(got.Attempts), notes)
	}
}

func TestEachMachineHasItsOwnLanes(t *testing.T) {
	t.Parallel()
	browsers := []job{{artifact: "blob-webkit", project: "webkit"}, {artifact: "blob-chromium", project: "chromium"}, {artifact: "blob-firefox", project: "firefox"}}
	systems := []job{
		{artifact: "blob-10", project: "chromium"}, {artifact: "blob-9", project: "chromium", after: time.Second}, {artifact: "blob-windows", project: "chromium", after: 2 * time.Second},
	}
	both := []job{
		{artifact: "firefox-2", project: "firefox", shard: 2, of: 2}, {artifact: "firefox-1", project: "firefox", shard: 1, of: 2},
		{artifact: "chromium-2", project: "chromium", shard: 2, of: 2}, {artifact: "chromium-1", project: "chromium", shard: 1, of: 2},
	}
	for name, c := range map[string]struct {
		jobs     []job
		machines []string
	}{
		"one job per browser": {browsers, []string{"blob-chromium", "blob-firefox", "blob-webkit"}},
		"one job per system":  {systems, []string{"blob-9", "blob-10", "blob-windows"}},
		"browser by shard":    {both, []string{"chromium-1", "firefox-1", "chromium-2", "firefox-2"}},
	} {
		got := timeline(t, upload(c.jobs...))
		var names []string
		for _, l := range got.Lanes {
			names = append(names, l.Machine)
			if len(l.Spans) != 1 || *l.Parallel != 0 {
				t.Errorf("%s: lane %+v", name, l)
			}
		}
		if !slices.Equal(names, c.machines) {
			t.Errorf("%s: machines = %q", name, names)
		}
	}
}

func TestATestTakesAsLongAsItsSlowestMachine(t *testing.T) {
	t.Parallel()
	r, notes := run(t, upload(
		job{artifact: "linux", project: "chromium"}, job{artifact: "mac", project: "chromium", after: time.Second, retried: true}, job{artifact: "windows", project: "chromium", after: 2 * time.Second},
	)...)
	want := minute + minute/2
	if got := r.Tests[0].Test; *got.DurationMS != want || !got.Duplicate || len(r.Tests[0].Attempts) != 4 {
		t.Errorf("test = %+v", got)
	}
	if r.Run.Specs[0].DurationMS != want || r.Run.Projects[0].DurationMS != want || *r.Run.Tests[0].DurationMS != want || !hasNote(notes, model.SkipDuplicateTest, 0) {
		t.Errorf("run = %+v, notes %+v", r.Run, notes)
	}
	var on []string
	for _, a := range r.Tests[0].Attempts {
		on = append(on, a.Machine)
	}
	if !slices.Equal(on, []string{"linux", "mac", "mac", "windows"}) {
		t.Errorf("attempts ran on %q", on)
	}
}

func TestSpecsOfSeveralMachinesKeepTheirOwnTimes(t *testing.T) {
	t.Parallel()
	file := func(start string, seconds int, state string) string {
		return fmt.Sprintf(`{"schema":"mitoshi.cypress/1","browser":"electron","spec":"cypress/e2e/a.cy.js","started_at":"2026-12-21T12:00:%s.000Z","ended_at":"2026-12-21T12:00:%d.000Z",
"tests":[{"title":["a"],"state":"%s","duration_ms":%d,"attempts":[{"state":"%s"}]}],"screenshots":[],"video":""}`, start, seconds, state, 1000*seconds, state)
	}
	arts := []*Artifact{
		collect(t, 1, "cypress-linux", archive(t, map[string]string{"results/1-0-100-0123456789abcdef.json": file("05", 25, "failed")})),
		collect(t, 2, "cypress-mac", archive(t, map[string]string{"results/1-0-100-0123456789abcdef.json": file("00", 40, "passed")})),
		collect(t, 3, "cypress-copy", archive(t, map[string]string{"results/1-0-100-0123456789abcdef.json": file("00", 40, "passed")})),
	}
	r, _ := run(t, arts...)
	s := r.Run.Specs[0]
	if len(s.Runs) != 2 || s.Runs[0].Machine != "cypress-mac" || s.Runs[0].Failed || !s.Runs[1].Failed || s.DurationMS != 40000 || !s.StartedAt.Equal(s.Runs[0].StartedAt) {
		t.Errorf("spec = %+v", s)
	}
	got := timeline(t, arts)
	if len(got.Lanes) != 2 || got.Unit != "spec" || got.Lanes[0].Machine != "cypress-linux" || got.Lanes[0].Spans[0].Status != "failed" || got.Lanes[1].Spans[0].Status != "passed" {
		t.Errorf("timeline = %+v", got)
	}
}

func TestTheMachineIsTheArtifactOrThePartThatTellsItApart(t *testing.T) {
	t.Parallel()
	alone, late := job{}, job{after: time.Hour}
	first, second := job{shard: 1, of: 2}, job{shard: 2, of: 2, after: time.Hour}
	long := strings.Repeat("a", 230)
	for name, c := range map[string]struct {
		artifact string
		parts    []string
		jobs     []job
		want     []string
	}{
		"one report":                       {"blob-1", []string{"deep/report.zip"}, []job{alone}, []string{"blob-1"}},
		"folders":                          {"record", []string{"cypress/0/results.json", "cypress/1/results.json"}, []job{alone, alone}, []string{"record/0", "record/1"}},
		"files":                            {"all", []string{"home/runner/work/report-1.zip", "home/runner/work/report-2.zip"}, []job{alone, alone}, []string{"all/report-1.zip", "all/report-2.zip"}},
		"only as deep as needed":           {"all", []string{"a/x/r.zip", "b/x/r.zip", "b/y/r.zip"}, []job{alone, alone, alone}, []string{"all/a", "all/b/x", "all/b/y"}},
		"shards that ran in turn":          {"record", []string{"0/r.json", "1/r.json"}, []job{first, second}, []string{"record/0", "record/1"}},
		"two commands of one machine":      {"blob", []string{"smoke/r.zip", "full/r.zip"}, []job{alone, late}, []string{"blob", "blob"}},
		"one report twice in one artifact": {"blob", []string{"a.zip", "b.zip"}, []job{alone, alone}, []string{"blob", "blob"}},
		"long names":                       {long, []string{"1.zip", "2.zip"}, []job{alone, alone}, nil},
		"control codes":                    {"a\u202eb", []string{"1.zip", "2.zip"}, []job{alone, alone}, nil},
	} {
		a := &Artifact{ID: 1, Name: c.artifact}
		for i, part := range c.parts {
			j := c.jobs[i]
			if name != "one report twice in one artifact" {
				j.after += time.Duration(i) * time.Second
			}
			a.Reports = append(a.Reports, j.report(part))
		}
		names := machines(a.Name, a.Reports)
		var got []string
		for _, r := range a.Reports {
			got = append(got, names[r])
		}
		if c.want == nil {
			if got[0] == got[1] || len(got[0]) > maxMachine || strings.Contains(got[0], "\u202e") || !strings.HasPrefix(got[0], "a") {
				t.Errorf("%s: %q", name, got)
			}
			continue
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	same := timeline(t, upload(job{artifact: "blob", project: "a"}, job{artifact: "blob", project: "b"}))
	if len(same.Lanes) != 2 || same.Lanes[0].Machine != "blob #1" || same.Lanes[1].Machine != "blob #2" {
		t.Errorf("two artifacts of one name = %+v", same.Lanes)
	}
}
