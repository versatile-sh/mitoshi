package engine_test

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func readAgain(t *testing.T, attempt int, whole bool) (*engine.Engine, model.Run, model.RunView) {
	t.Helper()
	src := github.NewSource(github.NewClient("t", githubtest.Again(t).URL))
	run, err := src.GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, attempt)
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(src, nil)
	e.AllAttempts = whole
	v, err := e.View(t.Context(), run)
	if err != nil {
		t.Fatal(err)
	}
	return e, run, v
}

func TestTheFiguresOfAnAttemptAreThoseOfTheJobsThatRanInIt(t *testing.T) {
	t.Parallel()
	_, _, v := readAgain(t, 2, true)
	names := map[int64]string{}
	kept := 0
	for _, j := range v.Jobs {
		names[j.ID] = j.Name
		if !j.Kept {
			continue
		}
		kept++
		if j.DurationS != 0 || j.QueueS != 0 || j.OffsetS != 0 || j.BilledMin != 0 || j.Critical {
			t.Errorf("%s ran in attempt 1 and has figures in attempt 2: %+v", j.Name, j)
		}
		if j.StartedAt == nil || j.CompletedAt == nil || len(j.StepViews) == 0 || j.StepViews[0].StartedAt == nil {
			t.Errorf("%s no longer tells when it ran", j.Name)
		}
		for _, s := range j.StepViews {
			if s.DurationS != 0 || s.PctOfJob != 0 {
				t.Errorf("%s, step %s counts in attempt 2", j.Name, s.Name)
			}
		}
	}
	sum := v.Analysis.Totals
	if kept != 24 || v.ElapsedS != 72 || sum.WallS != 72 || sum.RunnerS != 41 || sum.BilledMin["linux"] != 2 {
		t.Errorf("%d jobs kept, %v s long, totals %+v; want 24 kept, 72 s and 41 s of machines in 2 minutes", kept, v.ElapsedS, sum)
	}
	if len(sum.CriticalPath) != 2 || names[sum.CriticalPath[0]] != "rerun-shard (1)" || names[sum.CriticalPath[1]] != "rerun-check" {
		t.Errorf("longest path = %v", sum.CriticalPath)
	}
	if sum.CostUSD == nil || *sum.CostUSD != 0.01 || sum.EarlierUSD == nil || *sum.EarlierUSD != 0.168 {
		t.Errorf("cost %v after %v, want 0.01 after 0.168", value(sum.CostUSD), value(sum.EarlierUSD))
	}
}

func TestARowCostsWhatAllItsAttemptsCost(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		attempt, jobs int
		whole         bool
		cost, longest float64
	}{
		"a first attempt":                           {attempt: 1, jobs: 26, cost: 0.168, longest: 43},
		"a second attempt with the first one":       {attempt: 2, jobs: 2, whole: true, cost: 0.18, longest: 21},
		"a second attempt whose first is not known": {attempt: 2, jobs: 2, cost: 0.168, longest: 21},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, run, v := readAgain(t, c.attempt, c.whole)
			row := e.Summary(run)
			if row.JobsTotal != c.jobs || row.JobsDone != c.jobs || value(row.MaxQueueS) != c.longest || value(row.CostUSD) != c.cost {
				t.Errorf("%d of %d jobs, longest wait %v, cost %v; want %+v", row.JobsDone, row.JobsTotal, value(row.MaxQueueS), value(row.CostUSD), c)
			}
			if told := v.Analysis.Totals.EarlierUSD != nil; told != c.whole {
				t.Errorf("the cost of the attempts before is told: %v, want %v", told, c.whole)
			}
			run.Jobs = nil
			if value(e.Summary(run).CostUSD) != c.cost {
				t.Error("the row without its jobs forgot what the run cost")
			}
		})
	}
}

func value(v *float64) float64 {
	if v == nil {
		return -1
	}
	return *v
}
