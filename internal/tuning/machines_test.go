package tuning

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestEachJobGetsTheRunnerItsSamplesFit(t *testing.T) {
	t.Parallel()
	specs := []jobSpec{{name: "build", steps: []any{"Build", 600}}, {name: "test (1)", steps: []any{"Run tests", 300}}, {name: "test (2)", steps: []any{"Run tests", 300}}}
	runs := history(4, func(int) []jobSpec { return specs })
	seen := Readings{}
	for i := range runs {
		for k := range runs[i].Jobs {
			runs[i].Jobs[k].Labels = []string{"ubuntu-latest-8-cores"}
		}
	}
	idle, _ := Read(busy(8, 10, 60))
	seen[runs[0].RunRef] = map[int64]Reading{runs[0].Jobs[0].ID: idle}
	seen[runs[1].RunRef] = map[int64]Reading{runs[1].Jobs[0].ID: idle}
	flow := Flows(runs, mainOf)[0]
	flow.Rate = Rate{Runs: 8, Days: 4, PerMonth: 60}
	list := Machines([]Flow{flow}, seen, cost.DefaultPrices())
	if len(list) != 2 || list[0].Job != "build" || list[1].Job != "test" {
		t.Fatalf("machines = %+v", list)
	}
	b := list[0]
	if b.Sizing.Verdict != VerdictSmaller || b.Usage.Runs != 2 || b.Runs != 4 || b.Legs != 1 || b.RunnerS != 8*600 || b.MonthCostMicros == nil || *b.MonthCostMicros != 60*(b.Sizing.CostMicros-b.Sizing.AfterCost) {
		t.Errorf("build = %+v", b)
	}
	if u := list[1]; u.Sizing.Verdict != VerdictNoSamples || u.Usage != nil || u.Legs != 2 || u.MonthCostMicros != nil {
		t.Errorf("test = %+v", u)
	}
	m, why := Fit(runs, []model.WorkflowJob{{ID: "build", Name: "build"}, {ID: "test", Name: "test"}})
	if why != "" {
		t.Fatal(why)
	}
	m.Sampled(runs, seen)
	if got := m.job("build").Usage; got == nil || got.Runs != 2 || m.job("test").Usage != nil {
		t.Errorf("usage of the model = %+v", got)
	}
}
