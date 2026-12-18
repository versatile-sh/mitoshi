package server

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestSummarizeSumsCostOfCompletedPricedRuns(t *testing.T) {
	t.Parallel()
	usd := func(v float64) *float64 { return &v }
	done := func(c *float64) model.RunSummary { return model.RunSummary{Status: model.StatusCompleted, CostUSD: c} }
	sum := summarize([][]model.RunSummary{
		{done(usd(0.25)), done(nil), {Status: model.StatusInProgress, CostUSD: usd(9)}},
		{done(usd(0.5))},
	})
	if sum.CostUSD == nil || *sum.CostUSD != 0.75 || sum.CostRuns != 2 {
		t.Fatalf("summary = %+v", sum)
	}
	if none := summarize([][]model.RunSummary{{done(nil)}}); none.CostUSD != nil || none.CostRuns != 0 {
		t.Fatalf("unpriced summary = %+v", none)
	}
}
