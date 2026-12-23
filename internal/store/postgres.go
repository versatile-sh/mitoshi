package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/reach"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

const (
	openTimeout    = 30 * time.Second
	migrateTimeout = 10 * time.Minute
	adminTenant    = "*"
)

type postgres struct {
	db    *pg.Pool
	pool  *pgxpool.Pool
	ahead int

	chunkDays sync.Map
	logDays   sync.Map
}

// PostgresPool returns the platform pool behind st, and false when st is not a Postgres store.
func PostgresPool(st model.Store) (*pg.Pool, bool) {
	p, ok := st.(*postgres)
	if !ok {
		return nil, false
	}
	return p.db, true
}

func migrationSource() (fs.FS, error) { return fs.Sub(migrationFS, "migrations") }

func migrationDSN(dsn string, opt Options) string {
	if opt.DirectDSN != "" {
		return opt.DirectDSN
	}
	return dsn
}

// Migrate applies the pending migrations to the postgres store at dsn, over directDSN when set, and returns the versions it applied.
func Migrate(ctx context.Context, dsn, directDSN string) ([]string, error) {
	if !isPostgres(dsn) {
		return nil, errors.New("store: migrate needs a postgres:// store")
	}
	src, err := migrationSource()
	if err != nil {
		return nil, err
	}
	return pg.Migrate(ctx, migrationDSN(dsn, Options{DirectDSN: directDSN}), src)
}

func openPostgres(dsn string, opt Options) (*postgres, error) {
	mode, err := pg.ParseMode(string(opt.Migrate))
	if err != nil {
		return nil, err
	}
	src, err := migrationSource()
	if err != nil {
		return nil, err
	}
	if mode == pg.Auto {
		ctx, cancel := context.WithTimeout(context.Background(), migrateTimeout)
		defer cancel()
		if _, err := pg.Migrate(ctx, migrationDSN(dsn, opt), src); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		if opt.Vector {
			if _, err := MigrateVector(ctx, dsn, opt.DirectDSN); err != nil {
				return nil, fmt.Errorf("store: %w", err)
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), openTimeout)
	defer cancel()
	db, err := pg.Open(ctx, dsn, pg.Options{DirectDSN: opt.DirectDSN, Pool: opt.Pool})
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	p := &postgres{db: db, pool: db.Raw(), ahead: opt.partitionsAhead()}
	if mode == pg.Verify {
		if err := db.Verify(ctx, src); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: %w", err)
		}
		if opt.Vector {
			vsrc, err := vectorSource()
			if err == nil {
				err = db.Verify(ctx, vsrc)
			}
			if err != nil {
				db.Close()
				return nil, fmt.Errorf("store: %w", err)
			}
		}
	}
	if mode != pg.Off {
		if _, err := p.EnsureSamplePartitions(ctx, time.Now()); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: sample partitions: %w", err)
		}
		if err := p.ensureChunkPartitions(ctx, time.Now()); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: chunk partitions: %w", err)
		}
	}
	return p, nil
}

func (p *postgres) withTenant(ctx context.Context, tenant string, fn func(tx pgx.Tx) error) error {
	var err error
	switch tenant {
	case systemTenant:
	case adminTenant:
		err = reach.All(ctx)
	default:
		err = reach.Part(ctx, tenant)
	}
	if err != nil {
		return err
	}
	return p.db.InTx(ctx, tenant, fn)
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
			(tenant, provider, repo, run_id, attempt, workflow, workflow_path, branch, status, created_at, data, github_updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (provider, repo, run_id, attempt) DO UPDATE SET
			workflow = EXCLUDED.workflow, workflow_path = EXCLUDED.workflow_path, branch = EXCLUDED.branch,
			status = EXCLUDED.status, created_at = EXCLUDED.created_at, data = EXCLUDED.data,
			github_updated_at = $12, rev = runs.rev + 1`,
			tenant, r.Provider, r.Repo, r.ID, r.Attempt, r.Workflow, r.WorkflowPath, r.Branch, string(r.Status), r.CreatedAt, raw, r.UpdatedAt)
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
	r, err := runOf(raw)
	return r, err == nil, err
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
			r, err := runOf(raw)
			if err != nil {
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
	var hot, sealed []model.Sample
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
			hot = append(hot, smp)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
		sealed, err = chunkSamples(ctx, tx, ref, -1)
		return err
	})
	if err != nil {
		return nil, err
	}
	return groupSamples(mergeSamples(sealed, hot)), nil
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
	return p.db.InTx(ctx, tenant, func(tx pgx.Tx) error { return appendAudit(ctx, tx, tenant, e) })
}

func appendAudit(ctx context.Context, tx pgx.Tx, tenant string, e model.AuditEntry) error {
	e = normalizeAudit(e)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "audit:"+tenant); err != nil {
		return err
	}
	var prev string
	err := tx.QueryRow(ctx, "SELECT hash FROM audit WHERE tenant = $1 ORDER BY id DESC LIMIT 1", tenant).Scan(&prev)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	ref, err := ensureActorRef(ctx, tx, tenant, e.Actor)
	if err != nil {
		return err
	}
	hashed := e
	hashed.Actor = "ref:" + ref
	_, err = tx.Exec(ctx, `INSERT INTO audit (tenant, t, actor, action, target, detail, prev_hash, hash, actor_ref)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		tenant, e.T, e.Actor, e.Action, e.Target, e.Detail, prev, ChainHash(prev, tenant, hashed), ref)
	return err
}

func ensureActorRef(ctx context.Context, tx pgx.Tx, tenant, actor string) (string, error) {
	var ref string
	err := tx.QueryRow(ctx, "SELECT ref FROM audit_actors WHERE tenant = $1 AND actor = $2", tenant, actor).Scan(&ref)
	if err == nil {
		return ref, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	salt := newSalt()
	ref = ActorRef(salt, actor)
	if _, err := tx.Exec(ctx, "INSERT INTO audit_actors (tenant, actor, salt, ref) VALUES ($1,$2,$3,$4) ON CONFLICT (tenant, actor) DO NOTHING", tenant, actor, salt, ref); err != nil {
		return "", err
	}
	err = tx.QueryRow(ctx, "SELECT ref FROM audit_actors WHERE tenant = $1 AND actor = $2", tenant, actor).Scan(&ref)
	return ref, err
}

func (p *postgres) ScanAudit(ctx context.Context, tenant string, after int64, desc bool, limit int) ([]ChainedEntry, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return nil, err
	}
	const cols = `a.id, a.t, a.actor, a.action, a.target, a.detail, a.prev_hash, a.hash, a.actor_ref, a.redacted, s.salt
		FROM audit a LEFT JOIN audit_actors s ON s.tenant = a.tenant AND s.ref = a.actor_ref AND a.actor_ref <> ''`
	query := `SELECT ` + cols + ` WHERE a.tenant = $1 AND a.id > $2 ORDER BY a.id LIMIT $3`
	if desc {
		query = `SELECT ` + cols + ` WHERE a.tenant = $1 AND ($2 = 0 OR a.id < $2) ORDER BY a.id DESC LIMIT $3`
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
			if err := rows.Scan(&c.Seq, &c.T, &c.Actor, &c.Action, &c.Target, &c.Detail, &c.Prev, &c.Hash, &c.ActorRef, &c.Redacted, &c.ActorSalt); err != nil {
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
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	var n int64
	if err := p.pool.QueryRow(ctx, "SELECT audit_prune($1)", before).Scan(&n); err != nil {
		return 0, err
	}
	return int(n), p.pruneActors(ctx, before)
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
	if err := guardTenant(ctx, tenant); err != nil {
		return nil, err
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
			"DELETE FROM test_results WHERE finished_at < $1",
			"DELETE FROM run_completions WHERE claimed_at < $1",
			"DELETE FROM ai_usage WHERE day < ($1::timestamptz AT TIME ZONE 'UTC')::date",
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

// Ping reports whether the database answers.
func (p *postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

func (p *postgres) Close() error {
	p.db.Close()
	return nil
}
