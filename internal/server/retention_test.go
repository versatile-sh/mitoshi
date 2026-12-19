package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestRetentionDefaultsAndLegacyFallback(t *testing.T) {
	t.Parallel()
	got := Retention{}.WithDefaults(0, 0)
	if got != (Retention{RunsDays: 365, SamplesDays: 30, LogsDays: 7, AuditDays: 365}) {
		t.Fatalf("defaults = %+v", got)
	}
	got = Retention{AuditDays: 90}.WithDefaults(20, 10)
	if got.SamplesDays != 10 || got.RunsDays != 20 || got.AuditDays != 90 {
		t.Fatalf("legacy fallback = %+v", got)
	}
}

func TestRetentionValidateBoundaries(t *testing.T) {
	t.Parallel()
	ok := Retention{RunsDays: 1, SamplesDays: 1, LogsDays: 1, AuditDays: 30}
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
	got := Retention{RunsDays: -1, SamplesDays: 2, AuditDays: 30}.Store()
	if got.Analyses != 0 || got.Samples != 48*time.Hour || got.Audit != 30*24*time.Hour {
		t.Fatalf("store retention = %+v", got)
	}
}

func TestParseConfigRetentionAndInlinePolicy(t *testing.T) {
	t.Parallel()
	body := strings.Replace(validConfig, `"session_key_env": "MITOSHI_SESSION_KEY"`,
		`"session_key_env": "MITOSHI_SESSION_KEY", "retention": {"audit_days": 90}, `+
			`"policy": {"version": 1, "rules": [{"id": "a", "effect": "allow", "subject": {"logins": ["x"]}, "actions": ["read_runs"]}]}`, 1)
	c, err := ParseConfig(strings.NewReader(body))
	if err != nil || c.Retention.AuditDays != 90 || c.Retention.SamplesDays != 30 {
		t.Fatalf("config = %+v err=%v", c.Retention, err)
	}
	p, err := c.LoadedPolicy()
	if err != nil || p == nil || len(p.Rules) != 1 {
		t.Fatalf("policy = %+v err=%v", p, err)
	}
	both := strings.Replace(body, `"policy":`, `"policy_file": "p.json", "policy":`, 1)
	if _, err := ParseConfig(strings.NewReader(both)); err == nil {
		t.Fatal("policy and policy_file together must be refused")
	}
	short := strings.Replace(body, `"audit_days": 90`, `"audit_days": 5`, 1)
	if _, err := ParseConfig(strings.NewReader(short)); err == nil {
		t.Fatal("audit_days under 30 must be refused")
	}
}

func TestSweeperRecordsOutcomeAndSkipsWhenNotEnforced(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	st := &pruneStore{}
	sw := retention.NewSweeper(st, Retention{RunsDays: 365, SamplesDays: 30, AuditDays: -1}, true, newLogger(core.Discard{}), func() time.Time { return now })
	status := sw.Sweep(context.Background())
	if status.Swept != (store.Swept{Samples: 3, Runs: 2}) || status.Error != "" || sw.View().LastSweep == nil {
		t.Fatalf("status = %+v", status)
	}
	idle := &pruneStore{}
	retention.NewSweeper(idle, Retention{RunsDays: 365, SamplesDays: 30}, false, newLogger(core.Discard{}), func() time.Time { return now }).Run(context.Background())
	if idle.calls != 0 {
		t.Fatalf("memory-style store was swept %d times", idle.calls)
	}
}
