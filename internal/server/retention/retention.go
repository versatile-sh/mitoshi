package retention

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	keepForever         = -1
	defaultRunsDays     = 365
	defaultSamplesDays  = 30
	defaultLogsDays     = 7
	defaultE2EDays      = 90
	defaultAuditDays    = 365
	minAuditDays        = 30
	retentionSweepEvery = 24 * time.Hour
)

// Retention sets how many days each kind of data is kept; 0 selects the default and -1 keeps it forever.
type Retention struct {
	RunsDays    int `json:"runs_days"`
	SamplesDays int `json:"samples_days"`
	LogsDays    int `json:"logs_days"`
	AuditDays   int `json:"audit_days"`
	E2EDays     int `json:"e2e_days"`
}

func orDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// WithDefaults fills every unset kind with its default; legacy runs and samples days take precedence over the defaults.
func (r Retention) WithDefaults(legacyRuns, legacySamples int) Retention {
	r.RunsDays = orDefault(r.RunsDays, orDefault(legacyRuns, defaultRunsDays))
	r.SamplesDays = orDefault(r.SamplesDays, orDefault(legacySamples, defaultSamplesDays))
	r.LogsDays = orDefault(r.LogsDays, defaultLogsDays)
	r.AuditDays = orDefault(r.AuditDays, defaultAuditDays)
	r.E2EDays = orDefault(r.E2EDays, defaultE2EDays)
	return r
}

// Validate reports a kind below one day, or an audit window shorter than 30 days, unless it is -1.
func (r Retention) Validate() error {
	for name, v := range map[string]int{"runs_days": r.RunsDays, "samples_days": r.SamplesDays, "logs_days": r.LogsDays, "audit_days": r.AuditDays, "e2e_days": r.E2EDays} {
		if v != keepForever && v < 1 {
			return errors.New("config: retention." + name + " must be at least 1, or -1 to keep forever")
		}
	}
	if r.AuditDays != keepForever && r.AuditDays < minAuditDays {
		return errors.New("config: retention.audit_days must be at least 30, or -1 to keep forever")
	}
	return nil
}

// Days converts a retention in days to a duration; -1 (keep forever) is zero.
func Days(n int) time.Duration {
	if n == keepForever {
		return 0
	}
	return time.Duration(n) * 24 * time.Hour
}

// Store converts the settings to the durations the store sweeps with; a kept-forever kind is zero.
func (r Retention) Store() store.Retention {
	return store.Retention{Samples: Days(r.SamplesDays), Analyses: Days(r.RunsDays), Audit: Days(r.AuditDays), Logs: Days(r.LogsDays), E2E: Days(r.E2EDays)}
}

// SweepStatus is the outcome of the latest retention sweep.
type SweepStatus struct {
	At    time.Time   `json:"at"`
	Swept store.Swept `json:"swept"`
	Error string      `json:"error,omitempty"`
}

// Sweeper applies retention to a store once a day and remembers the last outcome.
type Sweeper struct {
	st            model.Store
	settings      Retention
	enforced      bool
	log           *slog.Logger
	now           func() time.Time
	logsPersisted bool
	audit         func(ctx context.Context, actor, action, target, detail string)
	mu            sync.Mutex
	last          *SweepStatus
}

// NewSweeper builds a Sweeper for st; enforced false makes Sweep and Run no-ops.
func NewSweeper(st model.Store, settings Retention, enforced bool, log *slog.Logger, now func() time.Time) *Sweeper {
	return &Sweeper{st: st, settings: settings, enforced: enforced, log: log, now: now}
}

// Sweep prunes the store as of now and records the outcome; it does nothing when retention is not enforced.
func (w *Sweeper) Sweep(ctx context.Context) SweepStatus {
	at := w.now()
	if !w.enforced {
		return SweepStatus{At: at}
	}
	swept, err := w.settings.Store().Sweep(ctx, w.st, at)
	status := SweepStatus{At: at.UTC(), Swept: swept}
	if err != nil {
		status.Error = "sweep failed"
		w.log.Warn("retention failed", "err", err.Error())
	} else {
		w.log.Info("retention applied", "rows", swept.Total())
	}
	if w.audit != nil {
		w.audit(ctx, "system", "retention.sweep", "retention", fmt.Sprintf("rows=%d outcome=%s", swept.Total(), sweepOutcome(err)))
	}
	w.mu.Lock()
	w.last = &status
	w.mu.Unlock()
	return status
}

// Run sweeps now and then every day until ctx ends.
func (w *Sweeper) Run(ctx context.Context) {
	if !w.enforced {
		return
	}
	w.Sweep(ctx)
	t := time.NewTicker(retentionSweepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.Sweep(ctx)
		}
	}
}

// View is the retention settings together with the sweeper state.
type View struct {
	Retention
	Enforced      bool         `json:"enforced"`
	LogsPersisted bool         `json:"logs_persisted"`
	LastSweep     *SweepStatus `json:"last_sweep"`
}

// View snapshots the settings, whether they are enforced and the last sweep.
func (w *Sweeper) View() View {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := View{Retention: w.settings, Enforced: w.enforced, LogsPersisted: w.logsPersisted}
	if w.last != nil {
		last := *w.last
		v.LastSweep = &last
	}
	return v
}

func sweepOutcome(err error) string {
	if err != nil {
		return "failed"
	}
	return "ok"
}

// SetAudit sets the hook that records each sweep.
func (w *Sweeper) SetAudit(f func(ctx context.Context, actor, action, target, detail string)) {
	w.audit = f
}

// SetLogsPersisted records whether log blobs are persisted, for the view.
func (w *Sweeper) SetLogsPersisted(v bool) { w.logsPersisted = v }
