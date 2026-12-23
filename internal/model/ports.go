package model

import (
	"context"
	"time"
)

// ListOptions filters a runs listing.
type ListOptions struct {
	Workflow string
	Branch   string
	Status   string
	Limit    int
}

// Source reads runs from one CI provider; every method is read-only and safe to poll.
type Source interface {
	Provider() string
	ListRuns(ctx context.Context, repo string, opt ListOptions) ([]Run, error)
	GetRun(ctx context.Context, repo string, id int64, attempt int) (Run, error)
	History(ctx context.Context, run Run, n int) ([]Run, error)
}

// RunCount is how many runs were created in a window and how many of them failed or timed out.
type RunCount struct {
	Total  int `json:"total"`
	Failed int `json:"failed"`
}

// RunCounter counts the runs of a repository created at or after since without listing them.
type RunCounter interface {
	CountRuns(ctx context.Context, repo string, since time.Time) (RunCount, error)
}

// SampleSource returns the runner samples of the jobs of a run, possibly empty.
type SampleSource interface {
	Samples(ctx context.Context, run Run) (map[int64][]Sample, error)
}

// Input is everything a detector or the view builder may read; Now is explicit so results are reproducible.
// Diagnosis is nil until logs were diagnosed; the FAIL and OPS detectors report nothing without it.
type Input struct {
	Run       Run
	History   []Run
	Samples   map[int64][]Sample
	Now       time.Time
	Config    Config
	Diagnosis *Diagnosis
	VTC       []VTCRun
}

// Detector turns an Input into findings without side effects.
type Detector interface {
	ID() string
	Needs() []string
	Detect(in Input) []Finding
}

// Config holds detector thresholds and prices; zero values mean the documented defaults. Digest names the configuration that they came from.
type Config struct {
	ShardRatio        float64            `json:"shard_ratio"`
	ShardMinGapS      float64            `json:"shard_min_gap_s"`
	TimeoutRatio      float64            `json:"timeout_ratio"`
	DominantStepRatio float64            `json:"dominant_step_ratio"`
	QueueMinS         float64            `json:"queue_min_s"`
	RegressionPct     float64            `json:"regression_pct"`
	RegressionMinS    float64            `json:"regression_min_s"`
	HistoryRuns       int                `json:"history_runs"`
	PricePerMinute    map[string]float64 `json:"price_per_minute"`
	BudgetUSD         float64            `json:"budget_usd"`

	Thresholds map[string]map[string]float64 `json:"thresholds,omitempty"`

	Digest string `json:"digest,omitempty"`
}

// Store keeps runs, samples and findings; implementations are in-memory, file-backed or Postgres.
type Store interface {
	PutRun(ctx context.Context, r Run) error
	GetRun(ctx context.Context, ref RunRef) (Run, bool, error)
	ListRuns(ctx context.Context, repo string, opt ListOptions) ([]Run, error)
	PutSamples(ctx context.Context, ref RunRef, s []Sample) error
	Samples(ctx context.Context, ref RunRef) (map[int64][]Sample, error)
	PutAnalysis(ctx context.Context, a Analysis) error
	Audit(ctx context.Context, e AuditEntry) error
	Prune(ctx context.Context, before time.Time) (int, error)
	Close() error
}

// LogStore persists the text of one job log per run; a Store may implement it, and only local runs write to it.
type LogStore interface {
	PutJobLog(ctx context.Context, ref RunRef, jobID int64, text string) error
	JobLog(ctx context.Context, ref RunRef, jobID int64) (string, bool, error)
}

// CacheEntry is one persisted GitHub response or hub snapshot; an Immutable entry is never revalidated.
type CacheEntry struct {
	ETag      string    `json:"etag,omitempty"`
	Next      string    `json:"next,omitempty"`
	Immutable bool      `json:"immutable,omitempty"`
	Body      []byte    `json:"body"`
	At        time.Time `json:"at"`
}

// Cache persists GitHub responses and hub snapshots by kind and key; a Store may implement it.
type Cache interface {
	GetCache(ctx context.Context, kind, key string) (CacheEntry, bool, error)
	PutCache(ctx context.Context, kind, key string, e CacheEntry) error
}

// CacheKindLog is the kind under which a Cache keeps whole job logs, most of what it holds.
const CacheKindLog = "log"

// CachePruner is a Cache that can trim the entries of one kind, or of all when kind is empty, to a byte budget, dropping the least recently used first.
type CachePruner interface {
	PruneCache(ctx context.Context, kind string, maxBytes int64) (int, error)
}

// AuditEntry records who did what in server mode.
type AuditEntry struct {
	T      time.Time `json:"t"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Detail string    `json:"detail,omitempty"`
}

// RunWrite is the outcome of a guarded run upsert: Rev is the persisted revision and Applied is false when the run on file was newer.
type RunWrite struct {
	Rev     int64
	Applied bool
}

// RevisionedRuns keeps a persisted revision per run so several processes agree on what changed.
// UpsertRun never moves a run backwards: an older GitHub update than the one on file is refused. GetRunRev reads the latest attempt when ref.Attempt is zero.
type RevisionedRuns interface {
	UpsertRun(ctx context.Context, r Run) (RunWrite, error)
	GetRunRev(ctx context.Context, ref RunRef) (Run, int64, bool, error)
	ListRuns(ctx context.Context, repo string, opt ListOptions) ([]Run, error)
}

// CompletionClaims decides which process announces the completion of a run: Claim is true for the first caller per run attempt and false for every later one.
type CompletionClaims interface {
	Claim(ctx context.Context, ref RunRef) (bool, error)
}
