package tuning

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func ideaOf(list []Idea, kind, job string) *Idea {
	for i := range list {
		if list[i].Kind == kind && list[i].Job == job {
			return &list[i]
		}
	}
	return nil
}

func TestIdeasRankWhatMakesARunFaster(t *testing.T) {
	t.Parallel()
	m := steady(t)
	ideas := m.Ideas(cost.DefaultPrices())
	shards := ideaOf(ideas, EditShards, "test")
	if shards == nil || shards.N <= 3 || shards.WallS < worthS || shards.CostMicros >= 0 {
		t.Fatalf("ideas = %+v", ideas)
	}
	undep := ideaOf(ideas, EditUndep, "test")
	if undep == nil || undep.Arg != "build" || undep.WallS < 100 {
		t.Errorf("ideas = %+v", ideas)
	}
	if ideas[0].WallS < ideas[len(ideas)-1].WallS {
		t.Errorf("not ranked: %+v", ideas)
	}
	for _, i := range ideas {
		p, _ := tried(t, m, i.Edits...)
		near(t, i.Kind, m.Plan(cost.DefaultPrices()).WallS-p.WallS, i.WallS, 1e-9)
	}
}

func TestADependencyThatHandsOverFilesIsNotOfferedForRemoval(t *testing.T) {
	t.Parallel()
	m, why := Fit(history(4, func(int) []jobSpec {
		return []jobSpec{
			{name: "build", steps: []any{"Build", 200, "Upload artifact", 5}},
			{name: "e2e", needs: []string{"build"}, steps: []any{"Download artifact", 5, "Run tests", 200}},
		}
	}), []model.WorkflowJob{{ID: "build"}, {ID: "e2e", Needs: []string{"build"}}})
	if why != "" {
		t.Fatal(why)
	}
	if i := ideaOf(m.Ideas(cost.DefaultPrices()), EditUndep, "e2e"); i != nil {
		t.Errorf("offered %+v", i)
	}
}

func TestShortJobsBilledAMinuteEachAreMerged(t *testing.T) {
	t.Parallel()
	m, why := Fit(history(3, func(int) []jobSpec {
		return []jobSpec{
			{name: "fmt", steps: []any{"Lint", 10}},
			{name: "vet", steps: []any{"Lint", 14}},
			{name: "unit", steps: []any{"Run tests", 170}},
		}
	}), nil)
	if why != "" {
		t.Fatal(why)
	}
	i := ideaOf(m.Ideas(cost.DefaultPrices()), EditMerge, "fmt")
	if i == nil || i.CostMicros != 6000 || i.WallS != 0 {
		t.Errorf("ideas = %+v", m.Ideas(cost.DefaultPrices()))
	}
}

func TestAskSaysWhatWasAssumedAndNeverSendsNull(t *testing.T) {
	t.Parallel()
	m := steady(t)
	a, err := m.Ask([]Edit{{Kind: EditShards, Job: "test", N: 6}}, cost.DefaultPrices())
	if err != nil {
		t.Fatal(err)
	}
	if a.After == nil || a.After.WallS >= a.Today.WallS || len(a.Assumptions) != 1+len(Standing) {
		t.Errorf("answer = %+v", a)
	}
	if !slices.Equal(a.Edits, []string{"shards:test:6"}) {
		t.Errorf("edits = %v", a.Edits)
	}
	base, err := m.Ask(nil, cost.DefaultPrices())
	if err != nil || base.After != nil || len(base.Jobs) != 4 {
		t.Errorf("base = %+v %v", base, err)
	}
	for name, v := range map[string]Answer{"base": base, "refused": Refused("o/r", "CI", Model{}, ReasonFewRuns)} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, list := range []string{"jobs", "edits", "assumptions", "ideas"} {
			if strings.Contains(string(raw), `"`+list+`":null`) {
				t.Errorf("%s: %s is null", name, list)
			}
		}
	}
	if _, err := m.Ask([]Edit{{Kind: EditShards, Job: "none", N: 6}}, cost.DefaultPrices()); err == nil {
		t.Error("an unknown job must be an error")
	}
}
