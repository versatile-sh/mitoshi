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
