package cost

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func runCost(repo, workflow string, day int, micros int64) RunCost {
	return RunCost{Repo: repo, Workflow: workflow, At: time.Date(2026, 12, day, 9, 0, 0, 0, time.UTC), Measured: true, Classes: map[string]int64{"linux": micros}, Minutes: map[string]int64{"linux": 2}}
}

func TestEveryWayToStackTheDaysAddsUp(t *testing.T) {
	t.Parallel()
	var runs []RunCost
	for i := range 40 {
		r := runCost("o/"+string(rune('a'+i%10)), "w"+string(rune('a'+i%13)), 1+i%6, int64(1000*(i+1)))
		r.Classes["windows"] = 500
		runs = append(runs, r)
	}
	d := ByDay(runs, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC).Add(-12*time.Hour), time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC))
	if len(d.Days) != 7 || d.Days[0] != "2026-12-01" || d.Measured[6] != 0 || d.Runs != 40 {
		t.Fatalf("days = %+v", d.Days)
	}
	for name, bands := range map[string][]Band{"repositories": d.Repositories, "workflows": d.Workflows, "runners": d.Runners} {
		var total int64
		for day := range d.Days {
			var sum int64
			for _, b := range bands {
				sum += b.Micros[day]
			}
			if sum != d.Measured[day] {
				t.Errorf("%s of day %d = %d, want %d", name, day, sum, d.Measured[day])
			}
		}
		for _, b := range bands {
			total += b.Total
		}
		if total != d.TotalMicros || len(bands) > maxBands {
			t.Errorf("%s: %d bands of %d, want %d", name, len(bands), total, d.TotalMicros)
		}
	}
	if last := d.Repositories[len(d.Repositories)-1]; last.Other != 3 || last.Label() != "Other" {
		t.Errorf("the rest = %+v", last)
	}
	for name, table := range map[string][]Share{"repositories": d.Tables.Repositories, "workflows": d.Tables.Workflows, "runners": d.Tables.Runners} {
		var total int64
		for _, s := range table {
			total += s.Micros
		}
		if total != d.TotalMicros {
			t.Errorf("table of %s = %d, want %d", name, total, d.TotalMicros)
		}
	}
	if d.Minutes != 80 || d.Tables.Runners[0].Minutes != 80 || d.Tables.Repositories[0].Minutes != 8 {
		t.Errorf("billed minutes = %d of %+v", d.Minutes, d.Tables.Runners)
	}
	if len(d.Tables.Repositories) != 10 || d.Tables.Runners[0].Runs != 40 {
		t.Errorf("tables = %+v", d.Tables)
	}
}

func TestRunsThatWereNotReadArePricedAsTheirWorkflow(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	all, left := Estimate(
		[]RunCost{runCost("o/a", "CI", 1, 100), runCost("o/a", "CI", 2, 300), runCost("o/a", "Release", 2, 800)},
		[]Unread{{Repo: "o/a", Workflow: "CI", At: at}, {Repo: "o/a", At: at}, {Repo: "o/a", Workflow: "Nightly", At: at}, {Repo: "o/b", At: at}},
	)
	if len(all) != 5 || left != 2 || all[3].Measured || all[3].total() != 200 || all[4].total() != 400 {
		t.Errorf("runs = %+v, left %d", all, left)
	}
	d := ByDay(all, at.Add(-72*time.Hour), at)
	if d.EstimatedRuns != 2 || d.EstimatedMicros != 600 || d.TotalMicros != 1800 {
		t.Errorf("daily = %+v", d)
	}
	if s := d.Tables.Repositories[0]; s.Runs != 5 || s.EstimatedRuns != 2 || s.Estimated != 600 {
		t.Errorf("repository = %+v", s)
	}
}

func lostRun(attempt int, conclusion model.Conclusion, jobs ...model.Job) model.Run {
	start := billT0
	r := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: attempt}, StartedAt: &start, CreatedAt: billT0, Conclusion: conclusion, Jobs: jobs}
	r.MarkJobs()
	return r
}

func TestAJobIsLostOnlyOnce(t *testing.T) {
	t.Parallel()
	p := DefaultPrices()
	kept := billJob("linux", nil, 60)
	early := billT0.Add(-time.Hour)
	end := early.Add(time.Minute)
	kept.ID, kept.StartedAt, kept.CompletedAt = 7, &early, &end
	self := billJob("linux", []string{"self-hosted"}, 61)
	l := p.LostIn([]model.Run{
		lostRun(2, model.ConclusionCancelled, billJob("linux", nil, 90), kept),
		lostRun(1, model.ConclusionCancelled, billJob("linux", nil, 90)),
		lostRun(1, model.ConclusionSuccess, billJob("linux", nil, 90), billJob("linux", nil, 120), self),
	}, nil)
	if l.Reruns != (LostPart{Runs: 1, Jobs: 1, Micros: 12000, ShareBps: 2222}) {
		t.Errorf("reruns = %+v", l.Reruns)
	}
	if l.Cancelled != (LostPart{Runs: 1, Jobs: 1, Micros: 12000, ShareBps: 2222}) {
		t.Errorf("cancelled = %+v", l.Cancelled)
	}
	if l.Rounding != (LostPart{Runs: 1, Jobs: 1, Micros: 3000, ShareBps: 555}) {
		t.Errorf("rounding = %+v", l.Rounding)
	}
	if l.Micros != 27000 {
		t.Errorf("lost = %+v", l)
	}
	if none := p.LostIn(nil, nil); none != (Lost{}) {
		t.Errorf("none = %+v", none)
	}
}

func TestARunStandsForTheOnesLikeIt(t *testing.T) {
	t.Parallel()
	p := DefaultPrices()
	runs := []model.Run{lostRun(1, model.ConclusionCancelled, billJob("linux", nil, 60)), lostRun(1, model.ConclusionSuccess, billJob("linux", nil, 60))}
	runs[1].Workflow = "Nightly"
	l := p.LostIn(runs, func(_, workflow string) float64 {
		if workflow == "Nightly" {
			return 1
		}
		return 3
	})
	if l.Cancelled != (LostPart{Runs: 3, Jobs: 3, Micros: 18000, ShareBps: 7500}) {
		t.Errorf("cancelled = %+v", l.Cancelled)
	}
	top := p.TopJobs(runs, func(string, string) float64 { return 2 })
	if len(top) != 2 || top[0].Micros != 12000 || top[0].Jobs != 2 || top[0].ShareBps != 5000 {
		t.Errorf("top = %+v", top)
	}
}

func TestCostPerMergedPullRequest(t *testing.T) {
	t.Parallel()
	got := PerPull([]Share{{Repo: "o/a", Micros: 900}, {Repo: "o/b", Micros: 500}, {Repo: "o/c", Micros: 70}}, map[string]int{"o/a": 3, "o/b": 0})
	if got.Merged != 3 || got.Micros != 1400 || *got.PerPullMicros != 466 || len(got.Repositories) != 2 {
		t.Fatalf("pulls = %+v", got)
	}
	if a, b := got.Repositories[0], got.Repositories[1]; *a.PerPullMicros != 300 || b.PerPullMicros != nil {
		t.Errorf("repositories = %+v", got.Repositories)
	}
	if none := PerPull(nil, nil); none.PerPullMicros != nil || none.Repositories == nil {
		t.Errorf("none = %+v", none)
	}
}
