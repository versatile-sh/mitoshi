package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/versatile-sh/mitoshi/internal/model"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

const (
	migrationLockKey = 7277740112
	openTimeout      = 30 * time.Second
	adminTenant      = "*"
)

type postgres struct {
	pool *pgxpool.Pool
}

func splitRole(dsn string) (clean, role string, err error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", "", errors.New("store: invalid postgres dsn")
	}
	q := u.Query()
	role = q.Get("mitoshi_role")
	q.Del("mitoshi_role")
	u.RawQuery = q.Encode()
	return u.String(), role, nil
}

func openPostgres(dsn string) (*postgres, error) {
	clean, role, err := splitRole(dsn)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	if err := migrate(ctx, clean); err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(clean)
	if err != nil {
		return nil, errors.New("store: invalid postgres dsn")
	}
	if role != "" {
		quoted := pgx.Identifier{role}.Sanitize()
		cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
			_, err := c.Exec(ctx, "SET ROLE "+quoted)
			return err
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("store: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: connect: %w", err)
	}
	return &postgres{pool: pool}, nil
}

func migrate(ctx context.Context, dsn string) error {
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("store: connect: %w", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", int64(migrationLockKey)); err != nil {
		return err
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", int64(migrationLockKey))
	}()
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		version := strings.TrimSuffix(name, ".sql")
		var done bool
		if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", version).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version)
			return err
		})
		if err != nil {
			return fmt.Errorf("store: migration %s: %w", version, err)
		}
	}
	return nil
}

func (p *postgres) withTenant(ctx context.Context, tenant string, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", tenant); err != nil {
			return err
		}
		return fn(tx)
	})
}

func (p *postgres) PutRun(ctx context.Context, r model.Run) error {
	if err := validRef(r.RunRef); err != nil {
		return err
	}
	tenant, err := tenantForRepo(ctx, r.Repo)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO runs
			(tenant, provider, repo, run_id, attempt, workflow, workflow_path, branch, status, created_at, data)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			ON CONFLICT (provider, repo, run_id, attempt) DO UPDATE SET
			workflow = EXCLUDED.workflow, workflow_path = EXCLUDED.workflow_path, branch = EXCLUDED.branch,
			status = EXCLUDED.status, created_at = EXCLUDED.created_at, data = EXCLUDED.data`,
			tenant, r.Provider, r.Repo, r.ID, r.Attempt, r.Workflow, r.WorkflowPath, r.Branch, string(r.Status), r.CreatedAt, raw)
		return err
	})
}

func (p *postgres) GetRun(ctx context.Context, ref model.RunRef) (model.Run, bool, error) {
	if err := validRef(ref); err != nil {
		return model.Run{}, false, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return model.Run{}, false, err
	}
	var raw []byte
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT data FROM runs
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4`,
			ref.Provider, ref.Repo, ref.ID, ref.Attempt).Scan(&raw)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Run{}, false, nil
	}
	if err != nil {
		return model.Run{}, false, err
	}
	var r model.Run
	if err := json.Unmarshal(raw, &r); err != nil {
		return model.Run{}, false, err
	}
	return r, true, nil
}

func (p *postgres) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	var out []model.Run
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT data FROM runs
			WHERE repo = $1
			AND ($2 = '' OR workflow = $2 OR workflow_path = $2)
			AND ($3 = '' OR branch = $3)
			AND ($4 = '' OR status = $4)
			ORDER BY created_at DESC, run_id DESC, attempt DESC
			LIMIT $5`, repo, opt.Workflow, opt.Branch, opt.Status, normalizeLimit(opt.Limit))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var r model.Run
			if err := json.Unmarshal(raw, &r); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// CountRuns counts every stored run of repo created at or after since, however many there are.
func (p *postgres) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	var c model.RunCount
	tenant, err := tenantForRepo(ctx, repo)
	if err != nil {
		return c, err
	}
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*),
			count(*) FILTER (WHERE status = 'completed' AND data->>'conclusion' IN ('failure', 'timed_out'))
			FROM runs WHERE repo = $1 AND created_at >= $2`, repo, since).Scan(&c.Total, &c.Failed)
	})
	return c, err
}

func (p *postgres) PutSamples(ctx context.Context, ref model.RunRef, s []model.Sample) error {
	if err := validRef(ref); err != nil {
		return err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return err
	}
	if len(s) == 0 {
		return nil
	}
	jobs := make([]int64, len(s))
	ts := make([]time.Time, len(s))
	seqs := make([]int64, len(s))
	docs := make([]string, len(s))
	for i, x := range s {
		raw, err := json.Marshal(x)
		if err != nil {
			return err
		}
		jobs[i], ts[i], seqs[i], docs[i] = x.JobID, x.T, x.Seq, string(raw)
	}
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO samples (tenant, provider, repo, run_id, attempt, job_id, t, seq, data)
			SELECT $1, $2, $3, $4, $5, u.job_id, u.t, u.seq, u.data::jsonb
			FROM unnest($6::bigint[], $7::timestamptz[], $8::bigint[], $9::text[]) AS u(job_id, t, seq, data)
			ON CONFLICT DO NOTHING`,
			tenant, ref.Provider, ref.Repo, ref.ID, ref.Attempt, jobs, ts, seqs, docs)
		return err
	})
}

func (p *postgres) Samples(ctx context.Context, ref model.RunRef) (map[int64][]model.Sample, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return nil, err
	}
	var all []model.Sample
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT data FROM samples
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4
			ORDER BY job_id, t, seq`, ref.Provider, ref.Repo, ref.ID, ref.Attempt)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var smp model.Sample
			if err := json.Unmarshal(raw, &smp); err != nil {
				return err
			}
			all = append(all, smp)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return groupSamples(all), nil
}

func (p *postgres) PutAnalysis(ctx context.Context, a model.Analysis) error {
	if err := validRef(a.Run); err != nil {
		return err
	}
	tenant, err := tenantForRepo(ctx, a.Run.Repo)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO analyses (tenant, provider, repo, run_id, attempt, at, data)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			tenant, a.Run.Provider, a.Run.Repo, a.Run.ID, a.Run.Attempt, a.At, raw)
		return err
	})
}

func (p *postgres) Analyses(ctx context.Context, ref model.RunRef) ([]model.Analysis, error) {
	if err := validRef(ref); err != nil {
		return nil, err
	}
	tenant, err := tenantForRepo(ctx, ref.Repo)
	if err != nil {
		return nil, err
	}
	var out []model.Analysis
	err = p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT data FROM analyses
			WHERE provider = $1 AND repo = $2 AND run_id = $3 AND attempt = $4
			ORDER BY at, id`, ref.Provider, ref.Repo, ref.ID, ref.Attempt)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var a model.Analysis
			if err := json.Unmarshal(raw, &a); err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) Audit(ctx context.Context, e model.AuditEntry) error {
	tenant, err := tenantForAudit(ctx, e)
	if err != nil {
		return err
	}
	e = normalizeAudit(e)
	return p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "audit:"+tenant); err != nil {
			return err
		}
		var prev string
		err := tx.QueryRow(ctx, "SELECT hash FROM audit WHERE tenant = $1 ORDER BY id DESC LIMIT 1", tenant).Scan(&prev)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit (tenant, t, actor, action, target, detail, prev_hash, hash)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			tenant, e.T, e.Actor, e.Action, e.Target, e.Detail, prev, ChainHash(prev, tenant, e))
		return err
	})
}

func (p *postgres) ScanAudit(ctx context.Context, tenant string, after int64, desc bool, limit int) ([]ChainedEntry, error) {
	if t, ok := scopedTenant(ctx); ok && t != tenant {
		return nil, ErrTenantMismatch
	}
	query := `SELECT id, t, actor, action, target, detail, prev_hash, hash FROM audit
		WHERE tenant = $1 AND id > $2 ORDER BY id LIMIT $3`
	if desc {
		query = `SELECT id, t, actor, action, target, detail, prev_hash, hash FROM audit
			WHERE tenant = $1 AND ($2 = 0 OR id < $2) ORDER BY id DESC LIMIT $3`
	}
	var out []ChainedEntry
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, tenant, after, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c := ChainedEntry{Tenant: tenant}
			if err := rows.Scan(&c.Seq, &c.T, &c.Actor, &c.Action, &c.Target, &c.Detail, &c.Prev, &c.Hash); err != nil {
				return err
			}
			c.T = c.T.UTC()
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) PruneAudit(ctx context.Context, before time.Time) (int, error) {
	var n int64
	if err := p.pool.QueryRow(ctx, "SELECT audit_prune($1)", before).Scan(&n); err != nil {
		return 0, err
	}
	return int(n), nil
}

func (p *postgres) AuditHead(ctx context.Context, tenant string) (AuditHead, bool, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return AuditHead{}, false, err
	}
	var h AuditHead
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT seq, hash, pruned_seq FROM audit_head WHERE tenant = $1", tenant).Scan(&h.Seq, &h.Hash, &h.PrunedSeq)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return AuditHead{}, false, nil
	}
	return h, err == nil, err
}

func (p *postgres) AuditEntries(ctx context.Context, tenant string) ([]model.AuditEntry, error) {
	if t, ok := scopedTenant(ctx); ok && t != tenant {
		return nil, ErrTenantMismatch
	}
	var out []model.AuditEntry
	err := p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t, actor, action, target, detail FROM audit
			WHERE tenant = $1 ORDER BY id`, tenant)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e model.AuditEntry
			if err := rows.Scan(&e.T, &e.Actor, &e.Action, &e.Target, &e.Detail); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

func (p *postgres) Prune(ctx context.Context, before time.Time) (int, error) {
	n := 0
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM samples WHERE t < $1", before)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}

func (p *postgres) PruneAnalyses(ctx context.Context, before time.Time) (int, error) {
	n := 0
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		for _, q := range []string{
			"DELETE FROM analyses WHERE at < $1",
			"DELETE FROM runs WHERE created_at < $1",
		} {
			tag, err := tx.Exec(ctx, q, before)
			if err != nil {
				return err
			}
			n += int(tag.RowsAffected())
		}
		return nil
	})
	return n, err
}

func (p *postgres) Close() error {
	p.pool.Close()
	return nil
}
