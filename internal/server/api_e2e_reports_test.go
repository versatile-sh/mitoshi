package server

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type longHistory struct {
	model.Store
	model.E2EStore
	runs int
}

func (l longHistory) E2ERuns(_ context.Context, repo string, w model.E2EWindow) ([]model.E2ERunSummary, bool, error) {
	list := make([]model.E2ERunSummary, min(l.runs, w.Runs))
	for i := range list {
		list[i] = model.E2ERunSummary{Repo: repo, RunID: int64(l.runs - i), RunAttempt: 1, At: diagNow.Add(-time.Duration(i) * time.Hour), Framework: model.E2EPlaywright, Totals: model.E2ETotals{Tests: 5, Passed: 5}, Specs: 2}
	}
	return list, len(list) < l.runs, nil
}

func TestTheRunsOfAWholeMonthAreCounted(t *testing.T) {
	t.Parallel()
	base, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	h := browserServer(t, newBrowserFake(t), func(s *Server) {
		s.deps.Store = longHistory{Store: base, E2EStore: base.(model.E2EStore), runs: 720}
	})
	f := browserJSON[model.E2EFleet](t, h, "/api/e2e?repo=o/r")
	if f.RunCount != 720 || f.Coverage.Truncated || len(f.Trend) != 31 || *f.Trend[0].Tests != 5 {
		t.Errorf("%d runs over %d days, truncated %v", f.RunCount, len(f.Trend), f.Coverage.Truncated)
	}
}
