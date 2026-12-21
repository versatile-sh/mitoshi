package retention

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestRetentionDefaultsAndLegacyFallback(t *testing.T) {
	t.Parallel()
	got := Retention{}.WithDefaults(0, 0)
	if got != (Retention{RunsDays: 365, SamplesDays: 30, LogsDays: 7, AuditDays: 365, E2EDays: 90}) {
		t.Fatalf("defaults = %+v", got)
	}
	got = Retention{AuditDays: 90}.WithDefaults(20, 10)
	if got.SamplesDays != 10 || got.RunsDays != 20 || got.AuditDays != 90 {
		t.Fatalf("legacy fallback = %+v", got)
	}
}

func TestRetentionValidateBoundaries(t *testing.T) {
	t.Parallel()
	ok := Retention{RunsDays: 1, SamplesDays: 1, LogsDays: 1, AuditDays: 30, E2EDays: 1}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Retention{RunsDays: -1, SamplesDays: -1, LogsDays: -1, AuditDays: -1, E2EDays: -1}).Validate(); err != nil {
		t.Fatalf("keep forever: %v", err)
	}
	for name, mutate := range map[string]func(*Retention){
		"audit under 30": func(r *Retention) { r.AuditDays = 29 },
		"runs below -1":  func(r *Retention) { r.RunsDays = -2 },
		"logs below -1":  func(r *Retention) { r.LogsDays = -5 },
		"e2e below -1":   func(r *Retention) { r.E2EDays = -2 },
	} {
		r := ok
		mutate(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestRetentionStoreMapsKeepForeverToZero(t *testing.T) {
	t.Parallel()
	got := Retention{RunsDays: -1, SamplesDays: 2, AuditDays: 30}.Store()
	if got.Analyses != 0 || got.Samples != 48*time.Hour || got.Audit != 30*24*time.Hour {
		t.Fatalf("store retention = %+v", got)
	}
}

func TestSweeperRecordsOutcomeAndSkipsWhenNotEnforced(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	st := &pruneStore{}
	sw := NewSweeper(st, Retention{RunsDays: 365, SamplesDays: 30, AuditDays: -1}, true, slog.New(slog.NewJSONHandler(io.Discard, nil)), func() time.Time { return now })
	status := sw.Sweep(context.Background())
	if status.Swept != (store.Swept{Samples: 3, Runs: 2}) || status.Error != "" || sw.View().LastSweep == nil {
		t.Fatalf("status = %+v", status)
	}
	idle := &pruneStore{}
	NewSweeper(idle, Retention{RunsDays: 365, SamplesDays: 30}, false, slog.New(slog.NewJSONHandler(io.Discard, nil)), func() time.Time { return now }).Run(context.Background())
	if idle.calls != 0 {
		t.Fatalf("memory-style store was swept %d times", idle.calls)
	}
}

type pruneStore struct {
	model.Store
	samplesBefore  time.Time
	analysesBefore time.Time
	calls          int
}

func (p *pruneStore) Prune(ctx context.Context, before time.Time) (int, error) {
	p.samplesBefore = before
	p.calls++
	return 3, nil
}

func (p *pruneStore) PruneAnalyses(ctx context.Context, before time.Time) (int, error) {
	p.analysesBefore = before
	p.calls++
	return 2, nil
}

func TestRetainAppliesSampleAndAnalysisRetention(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	st := &pruneStore{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	NewSweeper(st, Retention{RunsDays: 365, SamplesDays: 30}, true, slog.New(slog.NewJSONHandler(io.Discard, nil)), func() time.Time { return now }).Run(ctx)
	if st.calls != 2 {
		t.Fatalf("prune calls = %d, want samples and analyses", st.calls)
	}
	if !st.samplesBefore.Equal(now.Add(-30*24*time.Hour)) || !st.analysesBefore.Equal(now.Add(-365*24*time.Hour)) {
		t.Fatalf("cutoffs = %v and %v", st.samplesBefore, st.analysesBefore)
	}
	var _ store.Pruner = st
}
