// Package store persists runs, samples, analyses and audit entries in memory, local files or Postgres.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/reach"
)

var (
	// ErrInvalidRef reports a repository, tenant or run reference the store refuses to use.
	ErrInvalidRef = errors.New("store: invalid repository or run reference")
	// ErrTenantMismatch reports a repository that belongs to a tenant other than the one in the context.
	ErrTenantMismatch = errors.New("store: repository belongs to another tenant")
)

const (
	defaultListLimit = 100
	maxListLimit     = 1000
	systemTenant     = "_system"
)

type tenantKey struct{}

// WithTenant binds the tenant (the repository owner) every store call of ctx must stay within, for a job of the server; a request is bound by package reach.
func WithTenant(ctx context.Context, tenant string) context.Context {
	return context.WithValue(ctx, tenantKey{}, strings.ToLower(strings.TrimSpace(tenant)))
}

// Reader reads back what the Store interface only writes; every implementation provides it.
type Reader interface {
	Analyses(ctx context.Context, ref model.RunRef) ([]model.Analysis, error)
	AuditEntries(ctx context.Context, tenant string) ([]model.AuditEntry, error)
}

// Pruner removes analyses and the run records older than a cutoff; Prune of model.Store handles samples.
type Pruner interface {
	PruneAnalyses(ctx context.Context, before time.Time) (int, error)
}

// SamplePartitioner keeps sample partitions ahead of now and drops the ones that end before cutoff; a zero cutoff drops nothing. It returns the rows dropped.
type SamplePartitioner interface {
	MaintainSamples(ctx context.Context, now, cutoff time.Time) (int, error)
}

// LogMaintainer keeps the log partitions ahead of now and drops the logs that end before cutoff; a zero cutoff drops nothing. It returns the rows dropped.
type LogMaintainer interface {
	MaintainLogs(ctx context.Context, now, cutoff time.Time) (int, error)
}

// Retention is how long each kind of row is kept; a zero duration keeps that kind forever. Runs go with their analyses and test results, and the audit window also holds for tokens that ended.
type Retention struct {
	Samples  time.Duration
	Analyses time.Duration
	Audit    time.Duration
	Logs     time.Duration
	E2E      time.Duration
}

// Swept counts the rows one sweep removed per kind; Runs includes the analyses and Logs the indexed log lines, E2E the browser test results
// with what they left about the interface.
type Swept struct {
	Samples int `json:"samples"`
	Runs    int `json:"runs"`
	Audit   int `json:"audit"`
	Logs    int `json:"logs"`
	E2E     int `json:"e2e"`
	Tokens  int `json:"tokens"`
}

// Total is the number of rows removed across kinds.
func (w Swept) Total() int { return w.Samples + w.Runs + w.Audit + w.Logs + w.E2E + w.Tokens }

// Sweep prunes s as of now; a kind whose cutoff is not a strict past instant is left alone.
func (r Retention) Sweep(ctx context.Context, s model.Store, now time.Time) (Swept, error) {
	var out Swept
	var err error
	switch sp, partitioned := s.(SamplePartitioner); {
	case partitioned:
		var cutoff time.Time
		if r.Samples > 0 {
			cutoff = now.Add(-r.Samples)
		}
		if out.Samples, err = sp.MaintainSamples(ctx, now, cutoff); err != nil {
			return out, err
		}
	case r.Samples > 0:
		if out.Samples, err = s.Prune(ctx, now.Add(-r.Samples)); err != nil {
			return out, err
		}
	}
	if lm, ok := s.(LogMaintainer); ok {
		var cutoff time.Time
		if r.Logs > 0 {
			cutoff = now.Add(-r.Logs)
		}
		if out.Logs, err = lm.MaintainLogs(ctx, now, cutoff); err != nil {
			return out, err
		}
	}
	if r.Analyses > 0 {
		p, ok := s.(Pruner)
		if !ok {
			return out, errors.New("store: backend cannot prune analyses")
		}
		if out.Runs, err = p.PruneAnalyses(ctx, now.Add(-r.Analyses)); err != nil {
			return out, err
		}
	}
	if es, ok := s.(model.E2EStore); ok && r.E2E > 0 {
		if out.E2E, err = es.PruneE2E(ctx, now.Add(-r.E2E)); err != nil {
			return out, err
		}
	}
	if tp, ok := s.(TokenPruner); ok && r.Audit > 0 {
		if out.Tokens, err = tp.PruneTokens(ctx, now.Add(-r.Audit)); err != nil {
			return out, err
		}
	}
	if us, ok := s.(model.UIStore); ok && r.E2E > 0 {
		n, err := us.PruneUI(ctx, now.Add(-r.E2E))
		if out.E2E += n; err != nil {
			return out, err
		}
	}
	if r.Audit > 0 {
		p, ok := s.(AuditPruner)
		if !ok {
			return out, errors.New("store: backend cannot prune audit")
		}
		if out.Audit, err = p.PruneAudit(ctx, now.Add(-r.Audit)); err != nil {
			return out, err
		}
	}
	return out, nil
}

// Apply prunes s as of now and returns how many rows were removed.
func (r Retention) Apply(ctx context.Context, s model.Store, now time.Time) (int, error) {
	w, err := r.Sweep(ctx, s, now)
	return w.Total(), err
}

// Options tune the Postgres store; the zero value migrates at start-up and keeps seven days of sample partitions ahead.
type Options struct {
	Migrate         pg.Mode
	DirectDSN       string
	Pool            pg.PoolConfig
	PartitionsAhead int
	Vector          bool
}

const defaultPartitionsAhead = 7

func (o Options) partitionsAhead() int {
	if o.PartitionsAhead <= 0 {
		return defaultPartitionsAhead
	}
	return o.PartitionsAhead
}

func isPostgres(dsn string) bool {
	return strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
}

// Open returns the store named by dsn: "memory", "file:<dir>" or a postgres:// URL.
func Open(dsn string) (model.Store, error) { return OpenWith(dsn, Options{}) }

// OpenWith is Open with Postgres options; the other stores ignore them.
func OpenWith(dsn string, opt Options) (model.Store, error) {
	switch {
	case dsn == "memory":
		return newMemory(), nil
	case strings.HasPrefix(dsn, "file:"):
		return openFile(strings.TrimPrefix(dsn, "file:"))
	case isPostgres(dsn):
		return openPostgres(dsn, opt)
	}
	return nil, fmt.Errorf("store: unsupported dsn scheme (use memory, file:<dir> or postgres://)")
}

func validName(s string) bool {
	if s == "" || len(s) > 100 || s == "." || s == ".." {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.':
		default:
			return false
		}
	}
	return true
}

func splitRepo(repo string) (owner, name string, err error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || !validName(owner) || !validName(name) {
		return "", "", ErrInvalidRef
	}
	return strings.ToLower(owner), name, nil
}

func runOf(raw []byte) (model.Run, error) {
	var r model.Run
	err := json.Unmarshal(raw, &r)
	r.MarkJobs()
	return r, err
}

func validRef(ref model.RunRef) error {
	if !validName(ref.Provider) || ref.ID <= 0 || ref.Attempt < 0 {
		return ErrInvalidRef
	}
	_, _, err := splitRepo(ref.Repo)
	return err
}

func scopedTenant(ctx context.Context) (string, bool) {
	t, ok := ctx.Value(tenantKey{}).(string)
	return t, ok
}

func boundTo(ctx context.Context, tenant string) error {
	if t, ok := scopedTenant(ctx); ok && t != tenant {
		return ErrTenantMismatch
	}
	return nil
}

func guardTenant(ctx context.Context, tenant string) error {
	if err := boundTo(ctx, tenant); err != nil {
		return err
	}
	return reach.Tenant(ctx, tenant)
}

func guardPart(ctx context.Context, tenant string) error {
	if err := boundTo(ctx, tenant); err != nil {
		return err
	}
	return reach.Part(ctx, tenant)
}

func guardRepos(ctx context.Context, tenant string, repos []string) error {
	if err := boundTo(ctx, tenant); err != nil {
		return err
	}
	for _, repo := range repos {
		if err := reach.Repo(ctx, repo); err != nil {
			return err
		}
	}
	return nil
}

func requireMaintenance(ctx context.Context) error {
	if _, ok := scopedTenant(ctx); ok {
		return ErrNeedsMaintenanceScope
	}
	return reach.All(ctx)
}

func tenantForRepo(ctx context.Context, repo string) (string, error) {
	owner, _, err := splitRepo(repo)
	if err != nil {
		return "", err
	}
	if t, ok := scopedTenant(ctx); ok {
		if !validName(t) {
			return "", ErrInvalidRef
		}
		if t != owner {
			return "", ErrTenantMismatch
		}
	}
	return owner, reach.Repo(ctx, repo)
}

func tenantForAudit(ctx context.Context, e model.AuditEntry) (string, error) {
	if t, ok := scopedTenant(ctx); ok {
		if !validName(t) {
			return "", ErrInvalidRef
		}
		return t, nil
	}
	if owner, _, err := splitRepo(strings.SplitN(e.Target, "#", 2)[0]); err == nil {
		return owner, nil
	}
	return systemTenant, nil
}

func normalizeLimit(n int) int {
	if n <= 0 {
		return defaultListLimit
	}
	return min(n, maxListLimit)
}

func matchesRun(opt model.ListOptions, r model.Run) bool {
	if opt.Workflow != "" && opt.Workflow != r.Workflow && opt.Workflow != r.WorkflowPath {
		return false
	}
	if opt.Branch != "" && opt.Branch != r.Branch {
		return false
	}
	return opt.Status == "" || opt.Status == string(r.Status)
}

func sortRuns(rs []model.Run) {
	sort.Slice(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.After(b.CreatedAt)
		}
		if a.ID != b.ID {
			return a.ID > b.ID
		}
		return a.Attempt > b.Attempt
	})
}

func limitRuns(rs []model.Run, n int) []model.Run {
	sortRuns(rs)
	if n = normalizeLimit(n); len(rs) > n {
		rs = rs[:n]
	}
	return rs
}

type sampleKey struct {
	job int64
	t   int64
	seq int64
}

func keyOf(s model.Sample) sampleKey {
	return sampleKey{job: s.JobID, t: s.T.UnixNano(), seq: s.Seq}
}

func groupSamples(in []model.Sample) map[int64][]model.Sample {
	out := map[int64][]model.Sample{}
	for _, s := range in {
		out[s.JobID] = append(out[s.JobID], s)
	}
	for _, ss := range out {
		sort.SliceStable(ss, func(i, j int) bool {
			if !ss[i].T.Equal(ss[j].T) {
				return ss[i].T.Before(ss[j].T)
			}
			return ss[i].Seq < ss[j].Seq
		})
	}
	return out
}

func failedRun(r model.Run) bool {
	return r.Status == model.StatusCompleted && (r.Conclusion == model.ConclusionFailure || r.Conclusion == model.ConclusionTimedOut)
}

func countRun(c model.RunCount, r model.Run, since time.Time) model.RunCount {
	if r.CreatedAt.Before(since) {
		return c
	}
	c.Total++
	if failedRun(r) {
		c.Failed++
	}
	return c
}
