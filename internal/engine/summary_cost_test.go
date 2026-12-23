package engine

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestSummaryPricesJobs(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Second)
	run := model.Run{
		RunRef:    model.RunRef{Repo: "o/r", ID: 1, Attempt: 1},
		CreatedAt: start,
		Jobs: []model.Job{
			{ID: 1, Labels: []string{"ubuntu-latest"}, Status: model.StatusCompleted, StartedAt: &start, CompletedAt: &end},
			{ID: 2, Labels: []string{"self-hosted"}, Status: model.StatusCompleted, StartedAt: &start, CompletedAt: &end},
		},
	}
	e := &Engine{Now: func() time.Time { return end }, Prices: cost.New(map[string]float64{"ubuntu-latest": 0.01})}
	got := e.Summary(run).CostUSD
	if got == nil || *got != 0.02 {
		t.Fatalf("cost = %v, want 0.02", got)
	}
	e.SetPrices(cost.New(map[string]float64{"ubuntu-latest": 0.05}))
	if got := e.Summary(run).CostUSD; got == nil || *got != 0.1 {
		t.Fatalf("cost with the new prices = %v, want 0.1", got)
	}
	if e.Summary(model.Run{RunRef: run.RunRef}).CostUSD != nil || e.Analysed(run.RunRef) {
		t.Fatal("a run without jobs must have unknown cost")
	}
	if _, err := e.View(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	e.SetPrices(cost.New(map[string]float64{"ubuntu-latest": 0.2}))
	if got := e.Summary(model.Run{RunRef: run.RunRef}).CostUSD; got == nil || *got != 0.4 || !e.Analysed(run.RunRef) {
		t.Fatalf("the cost of an analysed run in a list = %v, want 0.4 with the prices of now", got)
	}
}
