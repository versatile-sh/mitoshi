package server

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestRetentionDefaultsAndLegacyFallback(t *testing.T) {
	t.Parallel()
	got := retention.Retention{}.WithDefaults(0, 0)
	if got != (Retention{RunsDays: 365, SamplesDays: 30, LogsDays: 7, AuditDays: 365}) {
		t.Fatalf("defaults = %+v", got)
	}
	got = retention.Retention{AuditDays: 90}.WithDefaults(20, 10)
	if got.SamplesDays != 10 || got.RunsDays != 20 || got.AuditDays != 90 {
		t.Fatalf("legacy fallback = %+v", got)
	}
}

func TestRetentionValidateBoundaries(t *testing.T) {
	t.Parallel()
	ok := retention.Retention{RunsDays: 1, SamplesDays: 1, LogsDays: 1, AuditDays: 30}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Retention{RunsDays: -1, SamplesDays: -1, LogsDays: -1, AuditDays: -1}).Validate(); err != nil {
		t.Fatalf("keep forever: %v", err)
	}
	for name, mutate := range map[string]func(*Retention){
		"audit under 30": func(r *Retention) { r.AuditDays = 29 },
		"runs below -1":  func(r *Retention) { r.RunsDays = -2 },
		"logs below -1":  func(r *Retention) { r.LogsDays = -5 },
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
	got := retention.Retention{RunsDays: -1, SamplesDays: 2, AuditDays: 30}.Store()
	if got.Analyses != 0 || got.Samples != 48*time.Hour || got.Audit != 30*24*time.Hour {
		t.Fatalf("store retention = %+v", got)
	}
}

func TestSweeperRecordsOutcomeAndSkipsWhenNotEnforced(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	st := &pruneStore{}
	sw := retention.NewSweeper(st, retention.Retention{RunsDays: 365, SamplesDays: 30, AuditDays: -1}, true, newLogger(core.Discard{}), func() time.Time { return now })
	status := sw.Sweep(context.Background())
	if status.Swept != (store.Swept{Samples: 3, Runs: 2}) || status.Error != "" || sw.View().LastSweep == nil {
		t.Fatalf("status = %+v", status)
	}
	idle := &pruneStore{}
	retention.NewSweeper(idle, retention.Retention{RunsDays: 365, SamplesDays: 30}, false, newLogger(core.Discard{}), func() time.Time { return now }).Run(context.Background())
	if idle.calls != 0 {
		t.Fatalf("memory-style store was swept %d times", idle.calls)
	}
}
