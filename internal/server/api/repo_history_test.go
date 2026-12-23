package api

import (
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
)

var noon = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type pastRun struct {
	workflow string
	end      model.Conclusion
	ago      time.Duration
	took     float64
	event    string
	branch   string
}

func past(runs ...pastRun) []model.RunSummary {
	out := make([]model.RunSummary, len(runs))
	for i, r := range runs {
		status := model.StatusCompleted
		if r.end == "" {
			status = model.StatusInProgress
		}
		branch := r.branch
		if branch == "" {
			branch = "main"
		}
		out[i] = model.RunSummary{
			RunRef: model.RunRef{Repo: "o/r", ID: int64(1000 - i)}, Workflow: r.workflow, Branch: branch, Event: r.event,
			Status: status, Conclusion: r.end, CreatedAt: noon.Add(-r.ago), DurationS: r.took,
		}
	}
	return out
}

const (
	ok   = model.ConclusionSuccess
	bad  = model.ConclusionFailure
	hour = time.Hour
)

func cardOf(runs []model.RunSummary) model.RepoCard {
	return BuildCard("o/r", "github", memo.RepoMeta{DefaultBranch: "main"}, runs, noon)
}

func TestHealthNamesTheRuleThatDecided(t *testing.T) {
	t.Parallel()
	old := 3 * day
	for name, c := range map[string]struct {
		runs   []model.RunSummary
		health string
		want   model.HealthReason
	}{
		"the newest run failed twice in a row": {
			past(pastRun{"ci", bad, hour, 60, "push", ""}, pastRun{"ci", bad, 5 * hour, 60, "push", ""}, pastRun{"ci", ok, 9 * hour, 60, "push", ""}),
			model.HealthFailing, model.HealthReason{Rule: "red", Branch: "main", Workflow: "ci", RunID: 1000, Runs: 2},
		},
		"another workflow passed after the red one": {
			past(pastRun{"lint", ok, hour, 9, "push", ""}, pastRun{"ci", bad, 2 * hour, 60, "push", ""}, pastRun{"ci", ok, old, 60, "push", ""}),
			model.HealthFailing, model.HealthReason{Rule: "red", Branch: "main", Workflow: "ci", RunID: 999, Runs: 1},
		},
		"two red workflows, the older one first": {
			past(pastRun{"ci", bad, hour, 60, "push", ""}, pastRun{"nightly", bad, old, 60, "schedule", ""}),
			model.HealthFailing, model.HealthReason{Rule: "red", Branch: "main", Workflow: "nightly", RunID: 999, Runs: 1, More: 1},
		},
		"a cancelled run does not turn it green": {
			past(pastRun{"ci", model.ConclusionCancelled, hour, 60, "push", ""}, pastRun{"ci", bad, 2 * hour, 60, "push", ""}),
			model.HealthFailing, model.HealthReason{Rule: "red", Branch: "main", Workflow: "ci", RunID: 999, Runs: 1},
		},
		"it failed today and passes now": {
			past(pastRun{"ci", ok, hour, 60, "push", ""}, pastRun{"ci", bad, 2 * hour, 60, "push", ""}),
			model.HealthWarn, model.HealthReason{Rule: "failed_24h", Branch: "main", Runs: 1},
		},
		"it fails too often": {
			past(pastRun{"ci", ok, 2 * day, 60, "push", ""}, pastRun{"ci", bad, 3 * day, 60, "push", ""}, pastRun{"ci", ok, 4 * day, 60, "push", ""}, pastRun{"ci", bad, 20 * day, 60, "push", ""}),
			model.HealthWarn, model.HealthReason{Rule: "success_rate", Branch: "main", Runs: 1, Of: 3},
		},
		"it passes": {
			past(pastRun{"ci", ok, 2 * day, 60, "push", ""}, pastRun{"ci", ok, 3 * day, 60, "push", ""}, pastRun{"ci", bad, 20 * day, 60, "push", ""}),
			model.HealthOK, model.HealthReason{Rule: "passing", Branch: "main", Runs: 2, Of: 3},
		},
		"a fork whose branch has the same name is not the default branch": {
			past(pastRun{"ci", bad, hour, 60, "pull_request", ""}, pastRun{"ci", ok, 2 * day, 60, "push", ""}),
			model.HealthOK, model.HealthReason{Rule: "passing", Branch: "main", Runs: 1, Of: 1},
		},
		"no run of the default branch: every branch counts": {
			past(pastRun{"ci", ok, 2 * day, 60, "push", "feat"}),
			model.HealthOK, model.HealthReason{Rule: "passing", Runs: 1, Of: 1},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			card := cardOf(c.runs)
			if card.Health != c.health || card.Reason == nil {
				t.Fatalf("health = %s, reason = %+v", card.Health, card.Reason)
			}
			got := *card.Reason
			got.Since = nil
			if got != c.want {
				t.Fatalf("reason = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestHealthIsUnknownWhileNothingPassedOrFailed(t *testing.T) {
	t.Parallel()
	for name, runs := range map[string][]model.RunSummary{
		"no run":         nil,
		"only running":   past(pastRun{"ci", "", hour, 0, "push", ""}),
		"only cancelled": past(pastRun{"ci", model.ConclusionCancelled, hour, 60, "push", ""}),
	} {
		if card := cardOf(runs); card.Health != model.HealthUnknown || card.Reason != nil {
			t.Fatalf("%s: health = %s, reason = %+v", name, card.Health, card.Reason)
		}
	}
}

func TestARedSpellStartsWhenItsFirstRunFailed(t *testing.T) {
	t.Parallel()
	card := cardOf(past(pastRun{"ci", bad, hour, 60, "push", ""}, pastRun{"ci", bad, 5 * hour, 600, "push", ""}, pastRun{"ci", ok, 9 * hour, 60, "push", ""}))
	if want := noon.Add(-5*hour + 10*time.Minute); card.Reason.Since == nil || !card.Reason.Since.Equal(want) {
		t.Fatalf("since = %v, want %v", card.Reason.Since, want)
	}
}

func TestSlottingStaysUnderItsLimitAndStartsOnRoundTimes(t *testing.T) {
	t.Parallel()
	for _, span := range []time.Duration{time.Minute, hour, 6 * hour, day, 7 * day, 14 * day, 30 * day, 90 * day, 366 * day} {
		w := slotting(noon.Add(-span), noon)
		size := time.Duration(w.SlotS) * time.Second
		if w.Slots < 1 || w.Slots > historySlots || !w.Since.Equal(w.Since.Truncate(size)) || w.Since.After(noon.Add(-span)) {
			t.Fatalf("%v: %+v", span, w)
		}
		if end := w.Since.Add(time.Duration(w.Slots) * size); !end.After(noon) {
			t.Fatalf("%v ends at %v, before the window does", span, end)
		}
	}
	if a, b := slotting(noon.Add(-7*day), noon), slotting(noon.Add(-7*day+time.Minute), noon.Add(time.Minute)); a != b {
		t.Fatalf("a minute later the slots moved: %+v, %+v", a, b)
	}
}

func TestHistoryCountsEachSlotAndFollowsTheMainWorkflow(t *testing.T) {
	t.Parallel()
	var runs []pastRun
	for i := range 6 {
		took := 600.0
		if i < 3 {
			took = 900
		}
		runs = append(runs, pastRun{"ci", ok, time.Duration(i)*day + hour, took, "push", ""})
	}
	runs = append(runs, pastRun{"lint", bad, 6*day - hour, 20, "push", ""}, pastRun{"ci", "", 6 * day, 0, "push", ""},
		pastRun{"ci", model.ConclusionCancelled, 6 * day, 2, "push", ""}, pastRun{"ci", model.ConclusionSkipped, 6 * day, 1, "push", ""})
	w := historyWindow(nil, noon.Add(-14*day), time.Time{}, noon)
	h := historyOf(past(runs...), len(runs), w)
	if h == nil || len(h.Finished) != w.Slots || len(h.Failed) != w.Slots || len(h.P50S) != w.Slots {
		t.Fatalf("history = %+v for %+v", h, w)
	}
	total := func(v []int) (n int) {
		for _, x := range v {
			n += x
		}
		return n
	}
	if total(h.Finished) != 7 || total(h.Failed) != 1 {
		t.Fatalf("finished = %v, failed = %v", h.Finished, h.Failed)
	}
	if h.Main.Workflow != "ci" || h.Main.Runs != 6 || h.Main.P50S != 600 || *h.Main.BeforeS != 600 || *h.Main.AfterS != 900 {
		t.Fatalf("main = %+v", h.Main)
	}
	last := h.P50S[w.Slots-1]
	if last == nil || *last != 900 || h.P50S[0] != nil {
		t.Fatalf("medians = %v", h.P50S)
	}
}

func TestHistoryTakesTheUsualTimeFromFirstAttempts(t *testing.T) {
	t.Parallel()
	runs := past(pastRun{"ci", ok, hour, 30, "push", ""}, pastRun{"ci", ok, 2 * hour, 600, "push", ""}, pastRun{"ci", bad, 3 * hour, 40, "push", ""})
	runs[0].Attempt, runs[1].Attempt, runs[2].Attempt = 2, 1, 3
	w := historyWindow(nil, noon.Add(-day), time.Time{}, noon)
	if h := historyOf(runs, len(runs), w); h.Main.Runs != 1 || h.Main.P50S != 600 {
		t.Errorf("main = %+v, want the one run of 600 s", h.Main)
	}
	if h := historyOf(runs[:1], 1, w); h.Main.Runs != 1 || h.Main.P50S != 30 {
		t.Errorf("main = %+v, want the only run there is", h.Main)
	}
}

func TestHistoryOfARangeWithNoStartBeginsWithTheOldestRun(t *testing.T) {
	t.Parallel()
	runs := past(pastRun{"ci", ok, hour, 60, "push", ""}, pastRun{"ci", ok, 9 * day, 60, "push", ""})
	w := historyWindow([][]model.RunSummary{runs}, time.Time{}, time.Time{}, noon)
	if w.Since.After(noon.Add(-9*day)) || w.Slots < 9 {
		t.Fatalf("window = %+v", w)
	}
	if h := historyOf(runs, len(runs), w); h.Finished[0] != 1 || h.Finished[w.Slots-1] != 1 {
		t.Fatalf("finished = %v", h.Finished)
	}
	if historyWindow(nil, noon.Add(day), time.Time{}, noon) != nil {
		t.Fatal("a range that starts tomorrow has no window")
	}
	if historyOf(nil, 0, w) != nil || historyOf(runs, len(runs), nil) != nil {
		t.Fatal("no run or no window is no history")
	}
}

func TestTheChangeOfTheMainWorkflowNeedsRunsOnBothSides(t *testing.T) {
	t.Parallel()
	five := past(slices.Repeat([]pastRun{{"ci", ok, hour, 60, "push", ""}}, 5)...)
	h := historyOf(five, len(five), historyWindow(nil, noon.Add(-day), time.Time{}, noon))
	if h.Main.BeforeS != nil || h.Main.AfterS != nil {
		t.Fatalf("five runs cannot tell a change: %+v", h.Main)
	}
}

func TestHistorySaysFromWhereItHoldsEveryRun(t *testing.T) {
	t.Parallel()
	runs := past(pastRun{"ci", ok, hour, 60, "push", ""}, pastRun{"ci", ok, 2 * day, 60, "push", ""})
	w := historyWindow(nil, noon.Add(-7*day), time.Time{}, noon)
	if h := historyOf(runs, len(runs), w); h.From != 0 {
		t.Fatalf("every run is held, yet the history starts at slot %d", h.From)
	}
	h := historyOf(runs, 900, w)
	if h.From == 0 || h.Finished[h.From] != 1 {
		t.Fatalf("from = %d of %v", h.From, h.Finished)
	}
}
