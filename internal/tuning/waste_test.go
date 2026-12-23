package tuning

import (
	"fmt"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func shifted(r model.Run, by time.Duration) model.Run {
	r.CreatedAt = r.CreatedAt.Add(by)
	r.CompletedAt = ptr(r.CompletedAt.Add(by))
	jobs := make([]model.Job, len(r.Jobs))
	for i, j := range r.Jobs {
		j.CreatedAt = j.CreatedAt.Add(by)
		j.StartedAt, j.CompletedAt = ptr(j.StartedAt.Add(by)), ptr(j.CompletedAt.Add(by))
		steps := make([]model.Step, len(j.Steps))
		for k, s := range j.Steps {
			s.StartedAt, s.CompletedAt = ptr(s.StartedAt.Add(by)), ptr(s.CompletedAt.Add(by))
			steps[k] = s
		}
		j.Steps = steps
		jobs[i] = j
	}
	r.Jobs = jobs
	return r
}

func onBranch(r model.Run, branch string) model.Run {
	r.Branch, r.Event = branch, "pull_request"
	return r
}

func mainOf(string) string { return "main" }

func lossOf(list []Loss, kind string) *Loss {
	for i := range list {
		if list[i].Kind == kind {
			return &list[i]
		}
	}
	return nil
}

func losses(runs []model.Run, docs Docs) []Loss {
	return Losses(Flows(runs, mainOf), docs, cost.DefaultPrices(), model.Config{})
}

func TestARunOvertakenByANewerCommitLosesOnlyWhatRanAfterIt(t *testing.T) {
	t.Parallel()
	specs := []jobSpec{{name: "unit", steps: []any{"Run tests", 600}}, {name: "late", needs: []string{"unit"}, steps: []any{"Run tests", 120}}}
	old, newer := onBranch(runOf(1, specs), "fix"), onBranch(shifted(runOf(2, specs), 5*time.Minute), "fix")
	l := lossOf(losses([]model.Run{newer, old}, nil), LossSuperseded)
	if l == nil || l.Runs != 1 || l.Of != 2 || l.Jobs != 2 || l.RunnerS != 300+120 {
		t.Fatalf("loss = %+v", l)
	}
	if want := int64(5+2) * 6000; l.CostMicros != want {
		t.Errorf("cost = %d, want %d", l.CostMicros, want)
	}
	if len(l.Examples) != 1 || l.Examples[0].ID != 1 {
		t.Errorf("examples = %+v", l.Examples)
	}
}

func TestRunsThatNoNewerCommitOvertookLoseNothing(t *testing.T) {
	t.Parallel()
	specs := []jobSpec{{name: "unit", steps: []any{"Run tests", 600}}}
	a, b := runOf(1, specs), shifted(runOf(2, specs), 5*time.Minute)
	stopped := onBranch(a, "fix")
	stopped.Conclusion = model.ConclusionCancelled
	push := onBranch(b, "fix")
	push.Event = "push"
	for name, runs := range map[string][]model.Run{
		"the default branch":  {onBranch(b, "main"), onBranch(a, "main")},
		"another branch":      {onBranch(b, "other"), onBranch(a, "fix")},
		"another event":       {push, onBranch(a, "fix")},
		"already cancelled":   {onBranch(b, "fix"), stopped},
		"one after the other": {onBranch(shifted(b, time.Hour), "fix"), onBranch(a, "fix")},
		"no branch":           {onBranch(b, ""), onBranch(a, "")},
	} {
		if l := lossOf(losses(runs, nil), LossSuperseded); l != nil {
			t.Errorf("%s: %+v", name, l)
		}
	}
}

func TestOnlyTheJobsOfTheNewAttemptCountAsRetried(t *testing.T) {
	t.Parallel()
	r := runOf(1, []jobSpec{{name: "unit", steps: []any{"Run tests", 300}}, {name: "e2e", wait: 900, steps: []any{"Run tests", 240}}})
	r.Attempt, r.StartedAt = 2, ptr(at(600))
	r.MarkJobs()
	l := lossOf(losses([]model.Run{r}, nil), LossRetries)
	if l == nil || l.Jobs != 1 || l.RunnerS != 240 || l.CostMicros != 4*6000 {
		t.Errorf("loss = %+v", l)
	}
}

func TestDocumentationOnlyPullRequestsAreCountedWhole(t *testing.T) {
	t.Parallel()
	r := onBranch(runOf(1, pipeline(0)), "docs-typo")
	docs := Docs{"o/r": {"docs-typo": true, "fix": false}}
	l := lossOf(losses([]model.Run{r}, docs), LossDocs)
	if l == nil || l.Runs != 1 || l.Pct != 100 {
		t.Fatalf("loss = %+v", l)
	}
	if l := lossOf(losses([]model.Run{onBranch(r, "fix")}, docs), LossDocs); l != nil {
		t.Errorf("code change counted: %+v", l)
	}
	if l := lossOf(losses([]model.Run{onBranch(r, "unknown")}, docs), LossDocs); l != nil {
		t.Errorf("unknown change counted: %+v", l)
	}
}

func TestDocumentationPaths(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		paths []string
		want  bool
	}{
		{nil, false},
		{[]string{"README.md", "docs/img/a.png", "LICENSE", "guide/x.MDX", "NOTICE.txt"}, true},
		{[]string{"README.md", "main.go"}, false},
		{[]string{"CMakeLists.txt"}, false},
		{[]string{"requirements.txt"}, false},
		{[]string{"docs/../main.go"}, false},
		{[]string{"src/docs/x.ts"}, false},
		{[]string{".github/workflows/ci.yml"}, false},
	} {
		if got := Documentation(c.paths); got != c.want {
			t.Errorf("%v = %v", c.paths, got)
		}
	}
}

func TestRepeatedStepsAreTheOnesTheInsightFound(t *testing.T) {
	t.Parallel()
	r := runOf(1, pipeline(0))
	want := detectorOf(repeatedID).Detect(model.Input{Run: r, Now: *r.CompletedAt})
	l := lossOf(losses([]model.Run{r}, nil), LossRepeated)
	if len(want) != 1 || l == nil || l.RunnerS != *want[0].Savings.Seconds || l.Step != "Install dependencies" || l.Detector != "PAR005" {
		t.Errorf("loss %+v, insight %+v", l, want)
	}
}

func TestPreparationIsNamedOnlyWhenItIsLarge(t *testing.T) {
	t.Parallel()
	r := runOf(1, []jobSpec{{name: "lint", steps: []any{"Checkout", 10, "Install dependencies", 50, "Lint", 60}}})
	l := lossOf(losses([]model.Run{r}, nil), LossPreparation)
	if l == nil || l.RunnerS != 60 || l.Pct != 50 {
		t.Errorf("loss = %+v", l)
	}
	small := runOf(1, []jobSpec{{name: "lint", steps: []any{"Checkout", 10, "Lint", 600}}})
	if l := lossOf(losses([]model.Run{small}, nil), LossPreparation); l != nil {
		t.Errorf("loss = %+v", l)
	}
}

func kindsSum(all []Share) (s float64) {
	for _, k := range all {
		s += k.RunnerS
	}
	return s
}

func TestTheMapOfTimeAddsUp(t *testing.T) {
	t.Parallel()
	runs := history(3, func(int) []jobSpec { return pipeline(0) })
	runs[2].Workflow = "Nightly"
	m := MapTime(Flows(runs, mainOf), cost.DefaultPrices())
	if len(m.Workflows) != 2 || m.Workflows[0].Label != "CI" || m.Jobs != 18 {
		t.Fatalf("map = %+v", m)
	}
	near(t, "kinds", kindsSum(m.Kinds), m.RunnerS, 0.01)
	sum := func(nodes []Node) (s float64) {
		for _, n := range nodes {
			s += n.RunnerS
		}
		return s
	}
	near(t, "workflows", sum(m.Workflows), m.RunnerS, 0.01)
	for _, w := range m.Workflows {
		near(t, w.Label, sum(w.Children), w.RunnerS, 0.01)
		near(t, w.Label+" by kind", kindsSum(w.Kinds), w.RunnerS, 0.01)
		for _, j := range w.Children {
			near(t, j.Label, sum(j.Children), j.RunnerS, 0.01)
		}
	}
	tests := m.Workflows[0].Children[0]
	if tests.Label != "test" || tests.N != 6 || tests.MedianS != 210 || tests.Children[0].Kind != detect.KindTest {
		t.Errorf("largest job = %+v", tests)
	}
}

func TestAWorkflowWeighsWhatAllItsRunsWouldHave(t *testing.T) {
	t.Parallel()
	specs := []jobSpec{{name: "unit", steps: []any{"Run tests", 600}}}
	runs := []model.Run{onBranch(shifted(runOf(2, specs), 5*time.Minute), "fix"), onBranch(runOf(1, specs), "fix")}
	flow := Flows(runs, mainOf)[0]
	flow.Rate = Rate{Runs: 10, Days: 5, PerMonth: 60}
	m := MapTime([]Flow{flow}, cost.DefaultPrices())
	if m.RunnerS != 6000 || m.Runs != 10 || m.Analysed != 2 || m.CostMicros != 10*10*6000 || m.Jobs != 10 || m.Workflows[0].MedianS != 600 {
		t.Errorf("map = %+v", m)
	}
	l := lossOf(Losses([]Flow{flow}, nil, cost.DefaultPrices(), model.Config{}), LossSuperseded)
	if l == nil || l.RunnerS != 5*300 || l.CostMicros != 5*5*6000 || l.Pct != 25 || l.Runs != 1 || l.Of != 2 {
		t.Fatalf("loss = %+v", l)
	}
	s := suggestionOf(Suggest([]Subject{{Flow: flow, Why: ReasonFewRuns}}, []Loss{*l}, cost.DefaultPrices()), SuggestConcurrency)
	if s.Saving.RunnerS != 150 || s.Saving.CostMicros != 15000 || *s.Saving.MonthRunnerS != 9000 {
		t.Errorf("saving = %+v", s.Saving)
	}
}

func TestTheMapStaysSmallAndKeepsTheTotal(t *testing.T) {
	t.Parallel()
	specs := make([]jobSpec, 40)
	for i := range specs {
		specs[i] = jobSpec{name: fmt.Sprintf("job-%02d", i), steps: []any{"Run tests", 60 + i}}
	}
	m := MapTime(Flows([]model.Run{runOf(1, specs)}, mainOf), cost.DefaultPrices())
	jobs := m.Workflows[0].Children
	if len(jobs) != treeJobs || !jobs[len(jobs)-1].Rest || jobs[len(jobs)-1].N != 40-treeJobs+1 {
		t.Fatalf("jobs = %+v", jobs)
	}
	var s float64
	for _, j := range jobs {
		s += j.RunnerS
	}
	near(t, "total", s, m.RunnerS, 0.01)
	if k := m.Workflows[0].Kinds; len(k) != 1 || k[0].Kind != detect.KindTest || k[0].Pct != 100 {
		t.Errorf("the steps that are too small to show lost their kind: %+v", k)
	}
	runs := make([]model.Run, treeFlows+3)
	for i := range runs {
		runs[i] = runOf(int64(i+1), []jobSpec{{name: "unit", steps: []any{"Run tests", 60}}})
		runs[i].Workflow = fmt.Sprintf("flow-%02d", i)
	}
	flows := MapTime(Flows(runs, mainOf), cost.DefaultPrices()).Workflows
	rest := flows[len(flows)-1]
	if len(flows) != treeFlows || !rest.Rest || len(rest.Kinds) != 1 || rest.Kinds[0].RunnerS != 240 || rest.Kinds[0].Kind != detect.KindTest {
		t.Errorf("the workflows that are too small to show = %+v", rest)
	}
	if empty := MapTime(nil, cost.DefaultPrices()); empty.Workflows == nil || empty.Kinds == nil {
		t.Error("an empty map must not be null")
	}
}
