package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const uploadJSON = `{"config":{"rootDir":"/w","version":"1.66.1"},"suites":[{"title":"a.spec.ts","file":"a.spec.ts","specs":[{"title":%q,
"tests":[{"expectedStatus":"passed","projectName":"chromium","results":[{"status":"passed","retry":0,"duration":5,"errors":[],"attachments":[]}]}]}]}],"errors":[],
"stats":{"startTime":"2026-12-20T10:00:00.000Z","duration":5}}`

type ranJob struct{ name, start, end string }

type made struct {
	id       int
	name, at string
}

type rerunOf struct {
	jobs    map[int][]ranJob
	uploads []made
	broken  map[int]int
	lists   atomic.Int32
	zips    atomic.Int32
}

func at(clock string) *time.Time {
	t, err := time.Parse(time.TimeOnly, clock)
	if err != nil {
		panic(err)
	}
	t = time.Date(2026, 12, 20, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	return &t
}

func (r *rerunOf) jobList(attempt int) (out []wireJob) {
	created := at(fmt.Sprintf("%02d:00:05", 9+attempt))
	for i, j := range r.jobs[attempt] {
		w := wireJob{ID: int64(100*attempt + i), Name: j.name, Status: "completed", CreatedAt: *created, StartedAt: at(j.start), CompletedAt: at(j.end)}
		tested := w.CompletedAt.Add(-30 * time.Second)
		w.Steps = []wireStep{{Name: "Test", StartedAt: w.StartedAt, CompletedAt: &tested}, {Name: "Save", StartedAt: &tested, CompletedAt: w.CompletedAt}}
		out = append(out, w)
	}
	return out
}

func (r *rerunOf) run(attempt int) model.Run {
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: attempt}, Status: model.StatusCompleted}
	run.StartedAt, run.CompletedAt = at(fmt.Sprintf("%02d:00:00", 9+attempt)), at(fmt.Sprintf("%02d:30:00", 9+attempt))
	for _, j := range r.jobList(attempt) {
		run.Jobs = append(run.Jobs, convertJob(j))
	}
	return run
}

func (r *rerunOf) source(t *testing.T) *DiagSource {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
		switch {
		case strings.HasSuffix(req.URL.Path, "/zip"):
			r.zips.Add(1)
			for _, u := range r.uploads {
				if strconv.Itoa(u.id) == p[5] {
					_, _ = w.Write(zipOf(t, map[string]string{"r.json": fmt.Sprintf(uploadJSON, u.name+" of "+u.at)}))
				}
			}
		case strings.HasSuffix(req.URL.Path, "/artifacts"):
			var list []string
			for _, u := range r.uploads {
				list = append(list, fmt.Sprintf(`{"id":%d,"name":%q,"size_in_bytes":900,"created_at":%q}`, u.id, u.name, at(u.at).Format(time.RFC3339)))
			}
			_, _ = fmt.Fprintf(w, `{"total_count":%d,"artifacts":[%s]}`, len(list), strings.Join(list, ","))
		case strings.HasSuffix(req.URL.Path, "/jobs"):
			r.lists.Add(1)
			attempt, _ := strconv.Atoi(p[7])
			if code := r.broken[attempt]; code != 0 {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
				w.WriteHeader(code)
				_, _ = io.WriteString(w, `{"message":"API rate limit exceeded"}`)
				return
			}
			raw, _ := json.Marshal(map[string]any{"jobs": r.jobList(attempt)})
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
}

func resultsOf(rec model.E2ERecord) map[string]int {
	out := map[string]int{}
	for _, r := range rec.Runs {
		for _, t := range r.Tests {
			out[t.Test.TitlePath[len(t.Test.TitlePath)-1]] = t.Test.FromAttempt
		}
	}
	return out
}

func note(reason, artifact string) model.CoverageNote {
	return model.CoverageNote{Reason: reason, Artifact: artifact, Count: 1}
}

func TestTheReportOfAnAttemptKeepsWhatDidNotRunAgain(t *testing.T) {
	t.Parallel()
	first := []ranJob{{"shard 1", "10:01:00", "10:05:00"}, {"shard 2", "10:01:00", "10:06:00"}}
	secondAgain := []ranJob{first[0], {"shard 2", "11:01:00", "11:04:00"}}
	together := []ranJob{{"e2e (1)", "10:01:00", "10:05:00"}, {"e2e (2)", "10:01:00", "10:05:00"}}
	silent := []ranJob{{"linux", "10:01:00", "10:05:00"}, {"mac", "10:01:00", "10:05:00"}}
	three := map[int][]ranJob{
		1: {{"shard 1", "10:01:00", "10:05:00"}, {"shard 2", "10:01:00", "10:06:00"}, {"shard 3", "10:01:00", "10:07:00"}},
		2: {{"shard 1", "10:01:00", "10:05:00"}, {"shard 2", "11:01:00", "11:06:00"}, {"shard 3", "11:01:00", "11:07:00"}},
		3: {{"shard 1", "10:01:00", "10:05:00"}, {"shard 2", "11:01:00", "11:06:00"}, {"shard 3", "12:01:00", "12:07:00"}},
	}
	threeUploads := []made{
		{31, "r-1-attempt-1", "10:05:00"}, {32, "r-2-attempt-1", "10:06:00"}, {33, "r-3-attempt-1", "10:07:00"},
		{22, "r-2-attempt-2", "11:06:00"}, {23, "r-3-attempt-2", "11:07:00"}, {13, "r-3-attempt-3", "12:07:00"},
	}
	for name, tc := range map[string]struct {
		attempt int
		jobs    map[int][]ranJob
		uploads []made
		want    map[string]int
		notes   []model.CoverageNote
	}{
		"the newest of two equal names has the lower id": {
			2, map[int][]ranJob{1: first, 2: secondAgain},
			[]made{{9, "report-1", "10:05:00"}, {8, "report-2", "10:06:00"}, {3, "report-2", "11:04:00"}},
			map[string]int{"report-1 of 10:05:00": 1, "report-2 of 11:04:00": 0}, nil,
		},
		"names with the number of the attempt": {
			2, map[int][]ranJob{1: first, 2: secondAgain},
			[]made{{9, "shard-1-attempt-1", "10:05:00"}, {8, "shard-2-attempt-1", "10:06:00"}, {3, "shard-2-attempt-2", "11:04:00"}},
			map[string]int{"shard-1-attempt-1 of 10:05:00": 1, "shard-2-attempt-2 of 11:04:00": 0}, nil,
		},
		"a job that ran again and left no report": {
			2, map[int][]ranJob{1: first, 2: secondAgain},
			[]made{{9, "report-1", "10:05:00"}, {8, "report-2", "10:06:00"}},
			map[string]int{"report-1 of 10:05:00": 1}, []model.CoverageNote{note(model.SkipRanAgain, "report-2")},
		},
		"a job that is not in the attempt": {
			2, map[int][]ranJob{1: first, 2: first[:1]},
			[]made{{9, "report-1", "10:05:00"}, {8, "report-2", "10:06:00"}},
			map[string]int{"report-1 of 10:05:00": 1}, []model.CoverageNote{note(model.SkipRanAgain, "report-2")},
		},
		"the number of a shard is not that of an attempt": {
			2, map[int][]ranJob{1: first, 2: {{"shard 1", "11:01:00", "11:03:00"}, {"shard 2", "11:01:00", "11:04:00"}}},
			[]made{{9, "report-1", "10:05:00"}, {8, "report-2", "10:06:00"}, {3, "report-2", "11:04:00"}},
			map[string]int{"report-2 of 11:04:00": 0}, []model.CoverageNote{note(model.SkipRanAgain, "report-1")},
		},
		"the names tell apart two jobs that end together": {
			2, map[int][]ranJob{1: together, 2: {together[0], {"e2e (2)", "11:01:00", "11:04:00"}}},
			[]made{{9, "e2e-shard-1", "10:05:00"}, {8, "e2e-shard-2", "10:05:00"}},
			map[string]int{"e2e-shard-1 of 10:05:00": 1}, []model.CoverageNote{note(model.SkipRanAgain, "e2e-shard-2")},
		},
		"nothing tells which job made an upload": {
			2, map[int][]ranJob{1: silent, 2: {silent[0], {"mac", "11:01:00", "11:04:00"}}},
			[]made{{9, "report-a", "10:05:00"}},
			map[string]int{"report-a of 10:05:00": 1}, []model.CoverageNote{note(model.SkipMaybeRanAgain, "report-a")},
		},
		"no job was running": {
			2, map[int][]ranJob{1: first, 2: secondAgain}, []made{{9, "report-1", "10:20:00"}},
			map[string]int{"report-1 of 10:20:00": 1}, []model.CoverageNote{note(model.SkipMaybeRanAgain, "report-1")},
		},
		"the third attempt keeps results of both": {
			3, three, threeUploads,
			map[string]int{"r-1-attempt-1 of 10:05:00": 1, "r-2-attempt-2 of 11:06:00": 2, "r-3-attempt-3 of 12:07:00": 0}, nil,
		},
		"the second does not know the third": {
			2, three, threeUploads,
			map[string]int{"r-1-attempt-1 of 10:05:00": 1, "r-2-attempt-2 of 11:06:00": 0, "r-3-attempt-2 of 11:07:00": 0},
			[]model.CoverageNote{note(model.SkipOtherAttempt, "")},
		},
		"the first keeps its own": {
			1, three, threeUploads,
			map[string]int{"r-1-attempt-1 of 10:05:00": 0, "r-2-attempt-1 of 10:06:00": 0, "r-3-attempt-1 of 10:07:00": 0},
			[]model.CoverageNote{{Reason: model.SkipOtherAttempt, Count: 3}},
		},
		"a rerun that starts at once": {
			1, map[int][]ranJob{1: first}, []made{{9, "report-1", "10:30:00"}, {8, "report-1", "10:30:59"}},
			map[string]int{"report-1 of 10:30:00": 0}, []model.CoverageNote{note(model.SkipOtherAttempt, "")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := &rerunOf{jobs: tc.jobs, uploads: tc.uploads}
			d := r.source(t)
			full := r.run(tc.attempt)
			partial := full
			partial.Jobs = nil
			for _, j := range full.Jobs {
				if !j.StartedAt.Before(*full.StartedAt) {
					partial.Jobs = append(partial.Jobs, j)
				}
			}
			for from, run := range map[string]model.Run{"every job": full, "only the jobs that ran again": partial} {
				rec, err := d.E2EReport(context.Background(), run, []string{"*"})
				if err != nil {
					t.Fatal(err)
				}
				if got := resultsOf(rec); !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s: results = %v, want %v", from, got, tc.want)
				}
				if got := append([]model.CoverageNote(nil), rec.Coverage...); !reflect.DeepEqual(got, tc.notes) {
					t.Errorf("%s: notes = %+v, want %+v", from, got, tc.notes)
				}
			}
			if tc.attempt == 1 && r.lists.Load() > 0 {
				t.Errorf("the first attempt asked for %d job lists", r.lists.Load())
			}
		})
	}
}

func TestAJobListThatCannotBeReadLeavesTheUploadsOut(t *testing.T) {
	t.Parallel()
	jobs := map[int][]ranJob{1: {{"shard 1", "10:01:00", "10:05:00"}}, 2: {{"shard 1", "10:01:00", "10:05:00"}, {"shard 2", "11:01:00", "11:04:00"}}}
	uploads := []made{{9, "report-1", "10:05:00"}, {3, "report-2", "11:04:00"}}
	r := &rerunOf{jobs: jobs, uploads: uploads, broken: map[int]int{1: http.StatusBadGateway}}
	rec, err := r.source(t).E2EReport(context.Background(), r.run(2), []string{"*"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.CoverageNote{note(model.SkipFailed, "report-1")}; !reflect.DeepEqual(rec.Coverage, want) {
		t.Errorf("notes = %+v, want %+v", rec.Coverage, want)
	}
	if want := map[string]int{"report-2 of 11:04:00": 0}; !reflect.DeepEqual(resultsOf(rec), want) {
		t.Errorf("results = %v, want %v", resultsOf(rec), want)
	}
	r = &rerunOf{jobs: jobs, uploads: uploads, broken: map[int]int{1: http.StatusForbidden}}
	var limited *RateLimitError
	if _, err := r.source(t).E2EReport(context.Background(), r.run(2), []string{"*"}); !errors.As(err, &limited) {
		t.Errorf("err = %v, a rate limit must stop the read", err)
	}
}

func TestManyAttemptsAskForFewJobLists(t *testing.T) {
	t.Parallel()
	const attempts, shards = 14, 20
	r := &rerunOf{jobs: map[int][]ranJob{}}
	for n := 1; n <= attempts; n++ {
		for s := range shards {
			start := fmt.Sprintf("%02d:%02d:00", 9+n, s+1)
			end := fmt.Sprintf("%02d:%02d:40", 9+n, s+1)
			r.jobs[n] = append(r.jobs[n], ranJob{fmt.Sprintf("shard %d", s), start, end})
			r.uploads = append(r.uploads, made{1000*n + s, fmt.Sprintf("r-%d-attempt-%d", s, n), end})
		}
	}
	d := r.source(t)
	for pass := range 2 {
		rec, err := d.E2EReport(context.Background(), r.run(attempts), []string{"*"})
		if err != nil {
			t.Fatal(err)
		}
		if got := resultsOf(rec); len(got) != shards || slices.ContainsFunc(rec.Coverage, func(n model.CoverageNote) bool { return n.Reason != model.SkipTooManyArtifacts }) {
			t.Errorf("pass %d: %d results, notes %+v", pass, len(got), rec.Coverage)
		}
	}
	if n := r.lists.Load(); n > 2*maxJobLists {
		t.Errorf("%d job lists for two reads without a cache, want at most %d each time", n, maxJobLists)
	}
	if n := r.zips.Load(); n != 2*shards {
		t.Errorf("%d downloads for two reads without a cache, want the %d newest uploads each time", n, shards)
	}
}
