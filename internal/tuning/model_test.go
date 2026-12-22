package tuning

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

type jobSpec struct {
	name   string
	needs  []string
	wait   int
	labels []string
	steps  []any
}

func (s jobSpec) lasts() int {
	total := 0
	for i := 1; i < len(s.steps); i += 2 {
		total += s.steps[i].(int)
	}
	return total
}

func at(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }

func ptr(v time.Time) *time.Time { return &v }

func runOf(id int64, specs []jobSpec) model.Run {
	r := model.Run{
		RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Workflow: "CI", Status: model.StatusCompleted,
		Conclusion: model.ConclusionSuccess, CreatedAt: t0,
	}
	ends := map[string]int{}
	for i, s := range specs {
		ready := 0
		for _, n := range s.needs {
			for _, o := range specs {
				if model.JobKey(model.Job{Name: o.name}) == n {
					ready = max(ready, ends[o.name]+2)
				}
			}
		}
		start := ready + s.wait
		labels := s.labels
		if labels == nil {
			labels = []string{"ubuntu-latest"}
		}
		j := model.Job{
			ID: id*100 + int64(i), Name: s.name, Labels: labels, Status: model.StatusCompleted,
			Conclusion: model.ConclusionSuccess, CreatedAt: at(ready), StartedAt: ptr(at(start)),
		}
		now := start
		for k := 0; k < len(s.steps); k += 2 {
			d := s.steps[k+1].(int)
			j.Steps = append(j.Steps, model.Step{
				Number: k/2 + 1, Name: s.steps[k].(string), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess,
				StartedAt: ptr(at(now)), CompletedAt: ptr(at(now + d)),
			})
			now += d
		}
		j.CompletedAt = ptr(at(now))
		ends[s.name] = now
		r.Jobs = append(r.Jobs, j)
	}
	last := 0
	for _, e := range ends {
		last = max(last, e)
	}
	r.CompletedAt = ptr(at(last))
	return r
}

func pipeline(extra int) []jobSpec {
	shard := func(i, s int) jobSpec {
		return jobSpec{
			name: fmt.Sprintf("test (%d)", i), needs: []string{"build"}, wait: 5,
			steps: []any{"Checkout", 5, "Install dependencies", 45, "Run tests", s + extra},
		}
	}
	return []jobSpec{
		{name: "lint", wait: 3, steps: []any{"Checkout", 5, "Install dependencies", 45, "Lint", 20}},
		{name: "build", wait: 3, steps: []any{"Checkout", 5, "Install dependencies", 45, "Build", 100 + extra}},
		shard(1, 200), shard(2, 160), shard(3, 120),
		{name: "deploy", needs: []string{"test", "lint"}, wait: 4, steps: []any{"Checkout", 5, "Publish", 30}},
	}
}

var pipelineDefs = []model.WorkflowJob{
	{ID: "lint"},
	{ID: "build"},
	{ID: "test", Name: "test (${{ matrix.shard }})", Needs: []string{"build"}},
	{ID: "deploy", Needs: []string{"test", "lint"}},
}

func history(n int, specs func(i int) []jobSpec) []model.Run {
	out := make([]model.Run, 0, n)
	for i := range n {
		out = append(out, runOf(int64(1000-i), specs(i)))
	}
	return out
}

func fitted(t *testing.T) Model {
	t.Helper()
	m, why := Fit(history(9, func(i int) []jobSpec { return pipeline(i % 3) }), pipelineDefs)
	if why != "" {
		t.Fatalf("no model: %s %+v", why, m.Check)
	}
	return m
}

func near(t *testing.T, what string, got, want, within float64) {
	t.Helper()
	if math.Abs(got-want) > within {
		t.Errorf("%s = %.2f, want %.2f within %.2f", what, got, want, within)
	}
}

func TestReplayingTheMeasuredGraphGivesTheMeasuredWallTime(t *testing.T) {
	t.Parallel()
	m := fitted(t)
	if m.Check.Runs != 9 || m.Check.Considered != 9 {
		t.Errorf("fitted on %+v", m.Check)
	}
	near(t, "replay error", m.Check.ReplayPct, 0, 0.01)
	near(t, "worst error", m.Check.WorstPct, 0, 0.01)
	near(t, "typical error", m.Check.TypicalPct, 0, 0.5)
	p := m.Plan(cost.DefaultPrices())
	near(t, "wall", p.WallS, m.Check.WallS, 0.5)
	if got := strings.Join(p.Critical, " "); got != "build test deploy" {
		t.Errorf("critical path = %s", got)
	}
	if p.MachinesMax != 3 {
		t.Errorf("machines at once = %d", p.MachinesMax)
	}
	if want := int64(2+3+5+4+3+1) * 6000; p.CostMicros != want {
		t.Errorf("cost = %d, want %d", p.CostMicros, want)
	}
}

func TestADependencyTheFileDoesNotNameIsRefusedWhenTheTimesContradictIt(t *testing.T) {
	t.Parallel()
	loose := slices.Clone(pipelineDefs)
	loose[2].Needs, loose[3].Needs = nil, nil
	m, why := Fit(history(6, func(int) []jobSpec { return pipeline(0) }), loose)
	if why != ReasonUnexplained {
		t.Fatalf("reason = %q, check %+v", why, m.Check)
	}
	if m.Check.ErrorPct <= MaxErrorPct {
		t.Errorf("error = %.1f%%", m.Check.ErrorPct)
	}
}

func TestDependenciesAreReadFromTheTimesWithoutAWorkflowFile(t *testing.T) {
	t.Parallel()
	runs := history(8, func(i int) []jobSpec {
		s := pipeline(i % 4)
		s[0].steps[5] = 20 + 3*i
		return s
	})
	m, why := Fit(runs, nil)
	if why != "" {
		t.Fatalf("no model: %s %+v", why, m.Check)
	}
	want := map[string][]string{"lint": nil, "build": nil, "test": {"build"}, "deploy": {"test"}}
	for id, needs := range want {
		j := m.job(id)
		if j == nil || !slices.Equal(j.Needs, needs) || !j.Guessed {
			t.Errorf("%s: %+v, want needs %v", id, j, needs)
		}
	}
	near(t, "error", m.Check.ErrorPct, 0, 1)
}

func TestOnlyFirstAttemptsThatPassedWithTheSameJobsCount(t *testing.T) {
	t.Parallel()
	runs := history(8, func(int) []jobSpec { return pipeline(0) })
	runs[0].Conclusion = model.ConclusionFailure
	runs[1].Attempt = 2
	runs[2].Jobs = runs[2].Jobs[:3]
	runs[3].Jobs[1].CompletedAt = nil
	m, why := Fit(runs, pipelineDefs)
	if why != "" || m.Check.Runs != 4 || m.Check.Considered != 8 {
		t.Fatalf("why %q check %+v", why, m.Check)
	}
	if m.Newest.ID != runs[4].ID {
		t.Errorf("newest = %d", m.Newest.ID)
	}
	if _, why := Fit(runs[:3], pipelineDefs); why != ReasonFewRuns {
		t.Errorf("one usable run: %q", why)
	}
	if _, why := Fit(runs[:2], pipelineDefs); why != ReasonNoRuns {
		t.Errorf("no usable run: %q", why)
	}
}

func TestASkippedDependencyPassesOnTheJobsItWaitedFor(t *testing.T) {
	t.Parallel()
	defs := []model.WorkflowJob{{ID: "build"}, {ID: "scan", Needs: []string{"build"}}, {ID: "deploy", Needs: []string{"scan"}}}
	runs := history(4, func(int) []jobSpec {
		return []jobSpec{
			{name: "build", steps: []any{"Build", 60}},
			{name: "deploy", needs: []string{"build"}, steps: []any{"Publish", 30}},
		}
	})
	for i := range runs {
		runs[i].Jobs = append(runs[i].Jobs, model.Job{Name: "scan", Conclusion: model.ConclusionSkipped, Status: model.StatusCompleted})
	}
	m, why := Fit(runs, defs)
	if why != "" || !slices.Equal(m.job("deploy").Needs, []string{"build"}) {
		t.Fatalf("why %q jobs %+v", why, m.Jobs)
	}
}

func TestJobsThatWaitForEachOtherAreRefused(t *testing.T) {
	t.Parallel()
	defs := []model.WorkflowJob{{ID: "a", Needs: []string{"b"}}, {ID: "b", Needs: []string{"a"}}}
	runs := history(4, func(int) []jobSpec {
		return []jobSpec{{name: "a", steps: []any{"Build", 60}}, {name: "b", steps: []any{"Build", 60}}}
	})
	if _, why := Fit(runs, defs); why != ReasonUnexplained {
		t.Errorf("why = %q", why)
	}
}

func TestAMatrixOverSystemsKeepsAClassPerMachine(t *testing.T) {
	t.Parallel()
	runs := history(4, func(int) []jobSpec {
		return []jobSpec{
			{name: "test (linux)", labels: []string{"ubuntu-latest"}, steps: []any{"Run tests", 100}},
			{name: "test (mac)", labels: []string{"macos-latest"}, steps: []any{"Run tests", 100}},
		}
	})
	m, why := Fit(runs, nil)
	if why != "" {
		t.Fatal(why)
	}
	j := m.job("test")
	if j.Class() != MixedClass || j.Sharded || j.Shardable() {
		t.Errorf("job = %+v", j)
	}
	if got, want := m.Plan(cost.DefaultPrices()).CostMicros, int64(2*6000+2*62000); got != want {
		t.Errorf("cost = %d, want %d", got, want)
	}
}

func TestCeilingIsWhatIsLeftBeforeAnotherJobSetsTheEnd(t *testing.T) {
	t.Parallel()
	m, why := Fit(history(3, func(int) []jobSpec {
		return []jobSpec{
			{name: "long", steps: []any{"Run tests", 300}},
			{name: "short", steps: []any{"Run tests", 200}},
		}
	}), nil)
	if why != "" {
		t.Fatal(why)
	}
	near(t, "ceiling of the long job", m.CeilingS("long"), 100, 0.01)
	near(t, "ceiling of the short job", m.CeilingS("short"), 0, 0.01)
	near(t, "ceiling of an unknown job", m.CeilingS("none"), 0, 0)
}

func TestFitSurvivesHostileRuns(t *testing.T) {
	t.Parallel()
	bad := runOf(1, pipeline(0))
	bad.Jobs[0].StartedAt, bad.Jobs[0].CompletedAt = bad.Jobs[0].CompletedAt, bad.Jobs[0].StartedAt
	twice := runOf(2, pipeline(0))
	twice.Jobs[1].Name = twice.Jobs[0].Name
	wide := make([]jobSpec, 400)
	for i := range wide {
		wide[i] = jobSpec{name: fmt.Sprintf("test (%d)", i), steps: []any{"Run tests", 1}}
	}
	for name, runs := range map[string][]model.Run{
		"none": nil, "empty": {{}}, "reversed": {bad, bad, bad}, "same name twice": {twice, twice, twice},
	} {
		if _, why := Fit(runs, pipelineDefs); why != ReasonNoRuns {
			t.Errorf("%s: %q", name, why)
		}
	}
	if _, why := Fit(history(3, func(int) []jobSpec { return wide }), nil); why != ReasonTooLarge {
		t.Errorf("400 machines: %q", why)
	}
}

func TestNaturalOrderReadsNumbers(t *testing.T) {
	t.Parallel()
	names := []string{"test (10)", "test (2)", "lint", "test (1)", "test (02)"}
	slices.SortFunc(names, natural)
	if got := strings.Join(names, "|"); got != "lint|test (1)|test (02)|test (2)|test (10)" {
		t.Errorf("order = %s", got)
	}
}
