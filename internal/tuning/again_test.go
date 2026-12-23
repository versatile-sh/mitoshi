package tuning_test

import (
	"math"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

func TestTheMapOfTheTimeHoldsEachJobAsOftenAsItRan(t *testing.T) {
	t.Parallel()
	src := github.NewSource(github.NewClient("t", githubtest.Again(t).URL))
	run, err := src.GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, 2)
	if err != nil {
		t.Fatal(err)
	}
	run.Earlier = model.AttemptsBefore(t.Context(), src, run.RunRef)
	flows := tuning.Flows([]model.Run{run}, func(string) string { return "main" })
	p := cost.DefaultPrices()
	whole := tuning.MapTime(flows, p)
	if whole.RunnerS != 846+41 || whole.CostMicros != 30*6000 || whole.Analysed != 1 {
		t.Errorf("map = %v s for %d of %d runs, want 887 s for 180000 of 1 run", whole.RunnerS, whole.CostMicros, whole.Analysed)
	}
	var again *tuning.Loss
	for _, l := range tuning.Losses(flows, nil, p, model.Config{}) {
		if l.Kind == tuning.LossRetries {
			again = &l
		}
		if l.Kind == tuning.LossRepeated && l.Runs != 1 {
			t.Errorf("%s of one run was repeated in %d runs", l.Step, l.Runs)
		}
	}
	if again == nil || again.Jobs != 2 || again.Runs != 1 || again.RunnerS != 41 || again.CostMicros != 2*6000 || math.Abs(again.Pct-4.6) > 0.05 {
		t.Errorf("jobs that ran again = %+v, want 2 jobs of 1 run, 41 s and 4.6%%", again)
	}
	machines, spent := tuning.Machines(flows, nil, p), 0.0
	for _, m := range machines {
		spent += m.RunnerS
		if m.Runs != 1 || m.Job == "rerun-check" && m.Legs != 1 || m.Job == "rerun-shard" && m.Legs != 2 {
			t.Errorf("%s ran on %d machines of %d runs", m.Job, m.Legs, m.Runs)
		}
	}
	if spent != 887 {
		t.Errorf("the machines worked %v s, want 887", spent)
	}
}

func TestAReadingBelongsToTheAttemptWhoseJobItSaw(t *testing.T) {
	t.Parallel()
	src := github.NewSource(github.NewClient("t", githubtest.Again(t).URL))
	run, err := src.GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, 2)
	if err != nil {
		t.Fatal(err)
	}
	run.Earlier = model.AttemptsBefore(t.Context(), src, run.RunRef)
	seen := tuning.Readings{}
	for i, a := range run.Attempts() {
		seen[a.RunRef] = map[int64]tuning.Reading{}
		for _, j := range a.Jobs {
			if j.Name == "rerun-check" {
				seen[a.RunRef][j.ID], _ = tuning.Read([]model.Sample{{JobID: j.ID, T: *j.StartedAt, Cores: 4, CPUPct: 50, MemTotal: 16 << 30, MemUsed: uint64(i+1) << 30}})
			}
		}
	}
	for _, m := range tuning.Machines(tuning.Flows([]model.Run{run}, func(string) string { return "main" }), seen, cost.DefaultPrices()) {
		switch {
		case m.Job != "rerun-check" && m.Usage != nil:
			t.Errorf("%s has a reading that is not its own: %+v", m.Job, m.Usage)
		case m.Job == "rerun-check" && (m.Usage == nil || m.Usage.Samples != 2 || m.Usage.Runs != 1 || m.Usage.MemPeak != 2<<30):
			t.Errorf("the readings of both attempts = %+v", m.Usage)
		}
	}
}
