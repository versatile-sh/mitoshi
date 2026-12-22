package e2estats

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type ran1 struct {
	machine string
	shard   int
	spec    string
	project string
	title   string
	status  string
	ended   int
}

func attempt(r ran1) model.E2EAttempt {
	a := model.E2EAttempt{Status: r.status, Machine: r.machine, Shard: r.shard}
	if r.ended > 0 {
		start := at.Add(time.Duration(r.ended-2) * time.Second)
		a.StartedAt, a.DurationMS = &start, ptr(int64(2000))
	}
	return a
}

func record(tool string, rows ...ran1) model.E2ERecord {
	run := model.E2ERunRecord{Run: model.E2ERun{Framework: tool, Totals: model.E2ETotals{Flaky: ptr(0), NotRun: ptr(0)}}}
	index := map[string]int{}
	for _, r := range rows {
		id := r.spec + "|" + r.project + "|" + r.title
		i, ok := index[id]
		if !ok {
			i = len(run.Tests)
			index[id] = i
			outcome := model.E2EPassed
			if r.status == model.E2EAttemptFailed {
				outcome = model.E2EFailed
			}
			run.Tests = append(run.Tests, model.E2ETestRecord{Test: model.E2ETest{ID: id, Spec: r.spec, Project: r.project, TitlePath: []string{r.title}, Outcome: outcome}})
		}
		run.Tests[i].Attempts = append(run.Tests[i].Attempts, attempt(r))
	}
	return model.E2ERecord{Runs: []model.E2ERunRecord{run}}
}

func sent(job int64, tool string, shard int, rows ...ran1) model.JobTests {
	j := model.JobTests{JobID: job, Runner: tool, Suite: &model.SuiteState{Shard: shard}}
	seen := map[string]bool{}
	for _, r := range rows {
		j.Finished = append(j.Finished, model.TestResult{Pkg: r.spec, Name: model.SuiteTestName(r.project, []string{r.title}), Outcome: model.OutcomePass})
		if !seen[r.spec] {
			seen[r.spec] = true
			j.Suite.Specs++
			j.Finished = append(j.Finished, model.TestResult{Pkg: r.spec, Outcome: model.OutcomePass, At: at.Add(time.Duration(r.ended) * time.Second)})
		}
	}
	return j
}

func matches(list []model.E2EMachine) string {
	var out []string
	for _, m := range list {
		s := fmt.Sprintf("%s:%d", m.Machine, m.Specs)
		for _, j := range m.Jobs {
			s += fmt.Sprintf(" job%d=%d/%d", j.JobID, j.Specs, j.Totals.Tests)
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func row(machine string, shard int, spec, project string, ended int) ran1 {
	return ran1{machine, shard, spec, project, "works", model.E2EAttemptPassed, ended}
}

func TestMachinesFindTheJobThatSentTheSameResults(t *testing.T) {
	t.Parallel()
	unnamed := func(r ran1, ended int) ran1 { r.project, r.ended = "", ended; return r }
	chrome, fire := row("chromium", 0, "a.spec.ts", "chromium", 100), row("firefox", 0, "a.spec.ts", "firefox", 190)
	one, two := row("s1", 1, "a.spec.ts", "", 0), row("s2", 2, "a.spec.ts", "", 0)
	two.title = "works too"
	tests := map[string]struct {
		rec  model.E2ERecord
		live []model.JobTests
		want string
	}{
		"one job": {
			record("cypress", row("results", 0, "a.cy.ts", "", 0), row("results", 0, "b.cy.ts", "", 0)),
			[]model.JobTests{sent(7, "cypress", 0, row("", 0, "a.cy.ts", "", 0), row("", 0, "b.cy.ts", "", 0), row("", 0, "c.cy.ts", "", 0))},
			"results:2 job7=2/2",
		},
		"a matrix told apart by its times": {
			record("playwright", chrome, fire),
			[]model.JobTests{sent(1, "playwright", 0, unnamed(fire, 191)), sent(2, "playwright", 0, unnamed(chrome, 101))},
			"chromium:1 job2=1/1, firefox:1 job1=1/1",
		},
		"only one machine of a matrix reported": {
			record("playwright", fire),
			[]model.JobTests{sent(1, "playwright", 0, unnamed(chrome, 101)), sent(2, "playwright", 0, unnamed(fire, 191))},
			"firefox:1 job2=1/1",
		},
		"a matrix told apart by its projects": {
			record("playwright", row("chromium", 0, "a.spec.ts", "chromium", 0), row("firefox", 0, "a.spec.ts", "firefox", 0)),
			[]model.JobTests{sent(1, "playwright", 0, row("", 0, "a.spec.ts", "firefox", 5)), sent(2, "playwright", 0, row("", 0, "a.spec.ts", "chromium", 5))},
			"chromium:1 job2=1/1, firefox:1 job1=1/1",
		},
		"twins without any sign get one job each": {
			record("cypress", row("m1", 0, "a.cy.ts", "", 0), row("m2", 0, "a.cy.ts", "", 0)),
			[]model.JobTests{sent(1, "cypress", 0, row("", 0, "a.cy.ts", "", 0)), sent(2, "cypress", 0, row("", 0, "a.cy.ts", "", 0))},
			"m1:1 job1=1/1, m2:1 job2=1/1",
		},
		"shards that share a spec file": {
			record("playwright", one, two),
			[]model.JobTests{sent(1, "playwright", 2, two), sent(2, "playwright", 1, one), sent(3, "playwright", 3, one)},
			"s1:1 job2=1/1, s2:1 job1=1/1",
		},
		"one report of several jobs": {
			record("playwright", row("merged", 0, "a.spec.ts", "", 0), row("merged", 0, "b.spec.ts", "", 0), row("merged", 0, "c.spec.ts", "", 0)),
			[]model.JobTests{sent(1, "playwright", 1, row("", 0, "a.spec.ts", "", 0), row("", 0, "c.spec.ts", "", 0)), sent(2, "playwright", 2, row("", 0, "b.spec.ts", "", 0))},
			"merged:3 job1=2/2 job2=1/1",
		},
		"paths from another folder": {
			record("playwright", row("report", 0, "login.spec.ts", "", 0)),
			[]model.JobTests{sent(1, "spec", 0, row("", 0, "e2e/other-login.spec.ts", "", 0)), sent(2, "spec", 0, row("", 0, "e2e/login.spec.ts", "", 0))},
			"report:1 job2=1/1",
		},
		"another tool, and a job without a suite": {
			record("playwright", row("report", 0, "a.spec.ts", "", 0)),
			[]model.JobTests{sent(1, "cypress", 0, row("", 0, "a.spec.ts", "", 0)), {JobID: 2, Runner: "playwright", Finished: []model.TestResult{{Pkg: "a.spec.ts"}}}},
			"report:1",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := matches(Machines(tc.rec, tc.live)); got != tc.want {
				t.Fatalf("%s, want %s", got, tc.want)
			}
		})
	}
}

func TestMachinesOfARerunAreToldApartByTheSpecsThatRanInIt(t *testing.T) {
	t.Parallel()
	rerun := func(job int64, started, ended int) model.JobTests {
		j := sent(job, "cypress", 1, row("", 1, "carried.cy.ts", "", started), row("", 1, "again.cy.ts", "", ended))
		for i := range j.Finished {
			if j.Finished[i].Pkg == "carried.cy.ts" {
				j.Finished[i].FromAttempt = 1
			}
		}
		return j
	}
	rec := record("cypress",
		row("electron", 1, "carried.cy.ts", "", 900), row("electron", 1, "again.cy.ts", "", 1400),
		row("firefox", 1, "carried.cy.ts", "", 100), row("firefox", 1, "again.cy.ts", "", 1500))
	if got := matches(Machines(rec, []model.JobTests{rerun(1, 1000, 1501), rerun(2, 1300, 1401)})); got != "electron:2 job2=2/2, firefox:2 job1=2/2" {
		t.Fatal(got)
	}
}

func TestMachinesNeverTakeAKeptResultForWhatAJobSendsNow(t *testing.T) {
	t.Parallel()
	kept := func(rec model.E2ERecord, tests ...int) model.E2ERecord {
		for _, i := range tests {
			rec.Runs[0].Tests[i].Attempts[0].FromAttempt = 1
		}
		return rec
	}
	matrix := kept(record("playwright", row("chromium", 0, "a.spec.ts", "chromium", 100)), 0)
	if got := matches(Machines(matrix, []model.JobTests{sent(2, "playwright", 0, row("", 0, "a.spec.ts", "", 900))})); got != "chromium:1" {
		t.Errorf("another job of the matrix runs again: %s", got)
	}
	again := sent(3, "cypress", 1, row("", 1, "carried.cy.ts", "", 900), row("", 1, "again.cy.ts", "", 950))
	again.Finished[0].FromAttempt, again.Finished[1].FromAttempt = 1, 1
	whole := kept(record("cypress", row("e2e", 1, "carried.cy.ts", "", 100), row("e2e", 1, "again.cy.ts", "", 951)), 0)
	if got := matches(Machines(whole, []model.JobTests{again})); got != "e2e:2 job3=2/2" {
		t.Errorf("a report with what it kept: %s", got)
	}
	old := kept(record("cypress", row("e2e", 1, "carried.cy.ts", "", 100), row("e2e", 1, "again.cy.ts", "", 120)), 0, 1)
	if got := matches(Machines(old, []model.JobTests{again})); got != "e2e:2 job3=1/1" {
		t.Errorf("the report of the earlier attempt: %s", got)
	}
}

func TestMachinesNameTheAttemptAllOfThemIsFrom(t *testing.T) {
	t.Parallel()
	rec := record("cypress", row("one", 1, "a.cy.ts", "", 10), row("one", 1, "b.cy.ts", "", 20), row("two", 2, "c.cy.ts", "", 30), row("two", 2, "d.cy.ts", "", 40), row("three", 3, "e.cy.ts", "", 50))
	for _, i := range []int{0, 1, 2} {
		rec.Runs[0].Tests[i].Attempts[0].FromAttempt = 1
	}
	var said []string
	for _, m := range Machines(rec, []model.JobTests{sent(9, "cypress", 7, row("", 7, "z.cy.ts", "", 60))}) {
		s := fmt.Sprintf("%s=%d", m.Machine, m.FromAttempt)
		for _, u := range m.Unsent.List {
			s += fmt.Sprintf(" %s=%d", u.Spec, u.FromAttempt)
		}
		said = append(said, s)
	}
	if got := strings.Join(said, ", "); got != "one=1 b.cy.ts=1 a.cy.ts=1, two=0 d.cy.ts=0 c.cy.ts=1, three=0 e.cy.ts=0" {
		t.Fatal(got)
	}
}

func TestMachinesCountATestOfTwoMachinesByWhatEachSaw(t *testing.T) {
	t.Parallel()
	bad, good := row("one", 0, "a.spec.ts", "", 10), row("two", 0, "a.spec.ts", "", 30)
	bad.status = model.E2EAttemptFailed
	first := good
	first.status, first.ended = model.E2EAttemptFailed, 20
	list := Machines(record("playwright", bad, first, good), nil)
	if one, two := list[0].Totals, list[1].Totals; one.Failed != 1 || two.Failed != 0 || *two.Flaky != 1 || two.Tests != 1 {
		t.Fatalf("%+v %+v", one, two)
	}
	if tr := list[1].Trouble; len(tr) != 1 || !tr[0].At.Equal(at.Add(30*time.Second)) || len(list[1].Jobs) != 0 || list[1].Jobs == nil {
		t.Fatalf("%+v", list[1])
	}
}

func TestMachinesTimeATestByItsSpecWhenTheReportTimesOnlySpecs(t *testing.T) {
	t.Parallel()
	a, b := row("m", 0, "a.cy.ts", "", 0), row("m", 0, "b.cy.ts", "", 0)
	a.status, b.status = model.E2EAttemptFailed, model.E2EAttemptFailed
	rec := record("cypress", a, b)
	rec.Runs[0].Run.Specs = []model.E2ESpec{
		{Path: "a.cy.ts", Runs: []model.E2ESpecRun{{Machine: "m", StartedAt: at, DurationMS: 4000}}},
		{Path: "b.cy.ts", Runs: []model.E2ESpecRun{{Machine: "m", StartedAt: at.Add(5 * time.Second), DurationMS: 4000}}},
		{Path: "empty.cy.ts", Runs: []model.E2ESpecRun{{Machine: "m", StartedAt: at.Add(9 * time.Second), DurationMS: 1000}}},
	}
	m := Machines(rec, nil)[0]
	if m.Specs != 3 || len(m.Trouble) != 2 || m.Trouble[0].Test != "b.cy.ts||works" || !m.Trouble[0].At.Equal(at.Add(9*time.Second)) {
		t.Fatalf("%+v", m)
	}
}

func TestMachinesCoverSpecsWhoseLiveRowsWereLost(t *testing.T) {
	t.Parallel()
	j := sent(1, "cypress", 0, row("", 0, "c.cy.ts", "", 0))
	j.Suite.Specs = 3
	j.Finished = append(j.Finished, model.TestResult{Pkg: "never.cy.ts", Outcome: model.OutcomeSkip})
	rec := record("cypress", row("m", 0, "a.cy.ts", "", 0), row("m", 0, "b.cy.ts", "", 0), row("m", 0, "c.cy.ts", "", 0), row("m", 0, "never.cy.ts", "", 0), row("m", 0, "z.cy.ts", "", 0))
	if got := matches(Machines(rec, []model.JobTests{j})); got != "m:5 job1=3/4" {
		t.Fatal(got)
	}
}

func TestMachinesKeepTestsWithoutAttemptsWithTheirShard(t *testing.T) {
	t.Parallel()
	rec := record("playwright", row("s1", 1, "a.spec.ts", "", 0), row("s2", 2, "b.spec.ts", "", 0))
	rec.Runs[0].Tests = append(rec.Runs[0].Tests, model.E2ETestRecord{Test: model.E2ETest{ID: "x", Spec: "c.spec.ts", Shards: []int{2}, Outcome: model.E2ENotRun}})
	list := Machines(rec, nil)
	if *list[1].Totals.NotRun != 1 || list[1].Specs != 2 || *list[0].Totals.NotRun != 0 {
		t.Fatalf("%+v", list)
	}
}

func TestMachinesFindTheTestsOfAFileThatOneOfThemRan(t *testing.T) {
	t.Parallel()
	ran := func(machine string, second int) []model.E2ESpecRun {
		return []model.E2ESpecRun{{Machine: machine, StartedAt: at.Add(time.Duration(second) * time.Second), DurationMS: 1000}}
	}
	rec := record(model.StackPytest, row("b", 0, "b_test.py", "", 0))
	rec.Runs[0].Run.Specs = []model.E2ESpec{{Path: "a_test.py", Runs: ran("a", 0)}, {Path: "b_test.py", Runs: ran("b", 1)}, {Path: "both_test.py", Runs: append(ran("a", 2), ran("b", 3)...)}}
	for _, spec := range []string{"a_test.py", "a_test.py", "both_test.py"} {
		rec.Runs[0].Tests = append(rec.Runs[0].Tests, model.E2ETestRecord{Test: model.E2ETest{ID: spec, Spec: spec, Outcome: model.E2EPassed}})
	}
	list := Machines(rec, nil)
	if len(list) != 2 || list[0].Totals.Passed != 2 || list[1].Totals.Passed != 1 {
		t.Fatalf("%+v", list)
	}
}

func unsent(list []model.E2EMachine) string {
	var out []string
	for _, m := range list {
		s := m.Machine
		if u := m.Unsent; u != nil {
			s += fmt.Sprintf("+%d/%d", u.Specs, u.Totals.Tests)
			for _, x := range u.List {
				s += fmt.Sprintf(" %s=%s", x.Spec, x.Outcome)
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func TestMachinesTellTheSpecsThatNoJobSent(t *testing.T) {
	t.Parallel()
	a, b, c := row("m", 1, "a.spec.ts", "", 100), row("m", 1, "b.spec.ts", "", 200), row("m", 1, "c.spec.ts", "", 300)
	c.status = model.E2EAttemptFailed
	other := row("other", 2, "d.spec.ts", "", 150)
	odd := row("", 1, "named-in-another-way.spec.ts", "", 101)
	fire := func(spec string, ended int) ran1 { return row("firefox", 0, spec, "firefox", ended) }
	chrome := func(spec string, ended int) ran1 { return row("", 0, spec, "chromium", ended) }
	tests := map[string]struct {
		rec  model.E2ERecord
		live []model.JobTests
		want string
	}{
		"the last ones never came": {record("playwright", a, b, c), []model.JobTests{sent(1, "playwright", 1, a)}, "m+2/2 c.spec.ts=failed b.spec.ts=passed"},
		"every one came":           {record("playwright", a, b), []model.JobTests{sent(1, "playwright", 1, a, b)}, "m"},
		"a machine without a job":  {record("playwright", a, other), []model.JobTests{sent(1, "playwright", 1, a)}, "m, other+1/1 d.spec.ts=passed"},
		"a run without a live job": {record("playwright", a, other), nil, "m, other"},
		"a name nobody reported stands for the oldest one": {
			record("playwright", a, b, c), []model.JobTests{sent(1, "playwright", 1, b, odd)}, "m+1/1 c.spec.ts=failed",
		},
		"never a spec of the twin that still goes": {
			record("playwright", fire("a.spec.ts", 100), fire("b.spec.ts", 200)),
			[]model.JobTests{sent(1, "playwright", 0, chrome("a.spec.ts", 140), chrome("x.spec.ts", 180)), sent(2, "playwright", 0, fire("a.spec.ts", 100))},
			"firefox+1/1 b.spec.ts=passed",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			list := Machines(tc.rec, tc.live)
			if got := unsent(list); got != tc.want {
				t.Fatalf("%s, want %s", got, tc.want)
			}
			for _, m := range list {
				sum := m.Unsent != nil && m.Totals.Tests != m.Unsent.Totals.Tests+sentTests(m)
				if sum || m.Unsent == nil && len(tc.live) > 0 && m.Totals.Tests != sentTests(m) {
					t.Fatalf("a test counts twice or not at all: %+v", m)
				}
			}
		})
	}
}

func sentTests(m model.E2EMachine) int {
	n := 0
	for _, j := range m.Jobs {
		n += j.Totals.Tests
	}
	return n
}

func TestMachinesTellHowAnUnsentSpecEnded(t *testing.T) {
	t.Parallel()
	tests := map[model.E2EOutcome]model.E2ETotals{
		model.E2EFailed:  {Tests: 3, Passed: 1, Failed: 1, Flaky: ptr(1), NotRun: ptr(0)},
		model.E2EFlaky:   {Tests: 2, Passed: 1, Flaky: ptr(1), NotRun: ptr(0)},
		model.E2EPassed:  {Tests: 3, Passed: 1, Skipped: 1, Flaky: ptr(0), NotRun: ptr(1)},
		model.E2ENotRun:  {Tests: 2, Skipped: 1, Flaky: ptr(0), NotRun: ptr(1)},
		model.E2ESkipped: {Tests: 1, Skipped: 1},
	}
	for want, totals := range tests {
		if got := (&specPart{totals: totals}).outcome(); got != want {
			t.Errorf("%+v is %s, want %s", totals, got, want)
		}
	}
	timed := record("cypress", row("m", 0, "a.cy.ts", "", 0), row("m", 0, "b.cy.ts", "", 0))
	timed.Runs[0].Run.Specs = []model.E2ESpec{{Path: "a.cy.ts", Runs: []model.E2ESpecRun{{Machine: "m", StartedAt: at, DurationMS: 4000}}}}
	live := []model.JobTests{sent(1, "cypress", 0, row("", 0, "c.cy.ts", "", 0))}
	live[0].Suite.Specs, live[0].Finished = 0, nil
	list := Machines(timed, live)[0].Unsent.List
	if *list[0].DurationMS != 4000 || !list[0].At.Equal(at.Add(4*time.Second)) || list[1].DurationMS != nil || list[1].At != nil {
		t.Fatalf("%+v", list)
	}
	byTests := Machines(record("playwright", row("m", 0, "a.spec.ts", "", 10), row("m", 0, "a.spec.ts", "two", 20)), []model.JobTests{sent(1, "playwright", 0)})[0].Unsent.List
	if len(byTests) != 1 || *byTests[0].DurationMS != 4000 || !byTests[0].At.Equal(at.Add(20*time.Second)) {
		t.Fatalf("%+v", byTests)
	}
}

func TestMachinesListTheNewestUnsentSpecsAndCountThemAll(t *testing.T) {
	t.Parallel()
	var rows []ran1
	for i := range model.MaxUnsentSpecs + 5 {
		rows = append(rows, row("m", 0, fmt.Sprintf("s%03d.spec.ts", i), "", 10+i))
	}
	u := Machines(record("playwright", rows...), []model.JobTests{sent(1, "playwright", 0)})[0].Unsent
	if u.Specs != model.MaxUnsentSpecs+5 || u.Totals.Passed != u.Specs || len(u.List) != model.MaxUnsentSpecs || u.List[0].Spec != rows[len(rows)-1].spec {
		t.Fatalf("%d specs, %d listed, first %s", u.Specs, len(u.List), u.List[0].Spec)
	}
}
