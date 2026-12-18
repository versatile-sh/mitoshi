package queue

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const (
	readyKind = "job_ready"
	systemTx  = "_system"
)

type pgBackend struct {
	pool *pg.Pool
	bus  bus.Bus
}

// Postgres is the durable queue: SKIP LOCKED dequeue, leases, retries and dead letters in the jobs table.
type Postgres struct {
	*engine
	be *pgBackend
}

// NewPostgres returns a queue over pool; a non-nil b wakes idle workers on every pod when a job is enqueued, and the poll covers a lost notification.
func NewPostgres(pool *pg.Pool, cfg Config, b bus.Bus) *Postgres {
	be := &pgBackend{pool: pool, bus: b}
	return &Postgres{engine: newEngine(cfg, be), be: be}
}

// EnqueueTx stores the job inside tx, so it exists only if tx commits; it reports false for a duplicate dedupe key.
func (p *Postgres) EnqueueTx(ctx context.Context, tx pgx.Tx, s Spec) (bool, error) {
	s, err := s.normalized(p.cfg)
	if err != nil {
		return false, err
	}
	var prev *string
	if err := tx.QueryRow(ctx, "SELECT current_setting('app.tenant', true)").Scan(&prev); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", systemTx); err != nil {
		return false, err
	}
	ok, err := p.be.insertTx(ctx, tx, s)
	restore := ""
	if prev != nil {
		restore = *prev
	}
	if _, rerr := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", restore); err == nil {
		err = rerr
	}
	return ok, err
}

func runAtArg(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (b *pgBackend) insertTx(ctx context.Context, tx pgx.Tx, s Spec) (bool, error) {
	var dedupe *string
	if s.DedupeKey != "" {
		dedupe = &s.DedupeKey
	}
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO jobs (queue, tenant, kind, payload, dedupe_key, priority, run_at, max_attempts)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, COALESCE($7, now()), $8)
		ON CONFLICT (queue, dedupe_key) WHERE dedupe_key IS NOT NULL AND state IN ('queued', 'running') DO NOTHING
		RETURNING id`,
		s.Queue, s.Tenant, s.Kind, []byte(s.Payload), dedupe, s.Priority, runAtArg(s.RunAt), s.MaxAttempts).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if b.bus != nil {
		if err := b.bus.Publish(ctx, tx, bus.Event{Kind: readyKind, Tenant: s.Tenant, ID: s.Queue}); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (b *pgBackend) insert(ctx context.Context, s Spec) (bool, error) {
	var ok bool
	err := b.pool.InTx(ctx, systemTx, func(tx pgx.Tx) error {
		var err error
		ok, err = b.insertTx(ctx, tx, s)
		return err
	})
	return ok, err
}

func seconds(d time.Duration) float64 { return d.Seconds() }

func (b *pgBackend) claim(ctx context.Context, kinds []string, n int, worker string, lease time.Duration) ([]Job, error) {
	var out []Job
	err := b.pool.InTx(ctx, systemTx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE jobs SET state = 'running', attempts = attempts + 1, locked_by = $1,
				lease_until = now() + make_interval(secs => $2)
			WHERE id IN (
				SELECT id FROM jobs WHERE state = 'queued' AND run_at <= now() AND kind = ANY($3)
				ORDER BY priority, run_at, id FOR UPDATE SKIP LOCKED LIMIT $4)
			RETURNING id, queue, tenant, kind, payload, attempts, max_attempts, last_error`,
			worker, seconds(lease), kinds, n)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var j Job
			var payload []byte
			if err := rows.Scan(&j.ID, &j.Queue, &j.Tenant, &j.Kind, &payload, &j.Attempt, &j.MaxAttempts, &j.LastError); err != nil {
				return err
			}
			j.Payload = json.RawMessage(payload)
			out = append(out, j)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (b *pgBackend) extend(ctx context.Context, j Job, worker string, lease time.Duration) (bool, error) {
	var n int64
	err := b.pool.InTx(ctx, systemTx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE jobs SET lease_until = now() + make_interval(secs => $4)
			WHERE id = $1 AND locked_by = $2 AND attempts = $3 AND state = 'running'`,
			j.ID, worker, j.Attempt, seconds(lease))
		n = tag.RowsAffected()
		return err
	})
	return n == 1, err
}

func (b *pgBackend) exec(ctx context.Context, sql string, args ...any) (int64, error) {
	var n int64
	err := b.pool.InTx(ctx, systemTx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, args...)
		n = tag.RowsAffected()
		return err
	})
	return n, err
}

func (b *pgBackend) complete(ctx context.Context, j Job, worker string) error {
	_, err := b.exec(ctx, `DELETE FROM jobs WHERE id = $1 AND locked_by = $2 AND attempts = $3 AND state = 'running'`,
		j.ID, worker, j.Attempt)
	return err
}

func (b *pgBackend) fail(ctx context.Context, j Job, worker, msg string, delay time.Duration, dead bool) error {
	_, err := b.exec(ctx, `UPDATE jobs SET state = CASE WHEN $4 THEN 'dead' ELSE 'queued' END,
			run_at = now() + make_interval(secs => $5), last_error = $6,
			lease_until = NULL, locked_by = NULL,
			finished_at = CASE WHEN $4 THEN now() ELSE NULL END
		WHERE id = $1 AND locked_by = $2 AND attempts = $3 AND state = 'running'`,
		j.ID, worker, j.Attempt, dead, seconds(delay), msg)
	return err
}

func (b *pgBackend) release(ctx context.Context, j Job, worker string) error {
	_, err := b.exec(ctx, `UPDATE jobs SET state = 'queued', attempts = attempts - 1, run_at = now(),
			lease_until = NULL, locked_by = NULL
		WHERE id = $1 AND locked_by = $2 AND attempts = $3 AND state = 'running'`,
		j.ID, worker, j.Attempt)
	return err
}

func (b *pgBackend) reap(ctx context.Context) error {
	return b.pool.InTx(ctx, systemTx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE jobs SET
				state = CASE WHEN attempts >= max_attempts THEN 'dead' ELSE 'queued' END,
				run_at = now(), last_error = 'lease expired', lease_until = NULL, locked_by = NULL,
				finished_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END
			WHERE state = 'running' AND lease_until < now()`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM jobs WHERE state = 'dead' AND finished_at < now() - make_interval(secs => $1)`,
			seconds(deadRetention))
		return err
	})
}

func (b *pgBackend) stats(ctx context.Context) ([]Depth, error) {
	var out []Depth
	err := b.pool.InTx(ctx, systemTx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT queue, state, count(*) FROM jobs GROUP BY queue, state ORDER BY queue, state`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d Depth
			var state string
			if err := rows.Scan(&d.Queue, &state, &d.Count); err != nil {
				return err
			}
			d.State = State(state)
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

func (b *pgBackend) dead(ctx context.Context, limit int) ([]Job, error) {
	var out []Job
	err := b.pool.InTx(ctx, systemTx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, queue, tenant, kind, payload, attempts, max_attempts, last_error
			FROM jobs WHERE state = 'dead' ORDER BY id DESC LIMIT $1`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var j Job
			var payload []byte
			if err := rows.Scan(&j.ID, &j.Queue, &j.Tenant, &j.Kind, &payload, &j.Attempt, &j.MaxAttempts, &j.LastError); err != nil {
				return err
			}
			j.Payload = json.RawMessage(payload)
			out = append(out, j)
		}
		return rows.Err()
	})
	return out, err
}

func (b *pgBackend) retry(ctx context.Context, id int64) (bool, error) {
	n, err := b.exec(ctx, `UPDATE jobs SET state = 'queued', attempts = 0, last_error = '', run_at = now(), finished_at = NULL
		WHERE id = $1 AND state = 'dead'`, id)
	return n == 1, err
}

func (b *pgBackend) wakeups(ctx context.Context) <-chan struct{} {
	if b.bus == nil {
		return nil
	}
	events := b.bus.Subscribe(ctx, readyKind)
	out := make(chan struct{}, 1)
	go func() {
		defer close(out)
		for range events {
			poke(out)
		}
	}()
	return out
}
