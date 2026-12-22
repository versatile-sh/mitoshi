package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const chunkDaysBehind = 2

func utcDay(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

func (p *postgres) ensureChunkPartitions(ctx context.Context, now time.Time) error {
	day := utcDay(now)
	return p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT sample_chunks_ensure_partition(d::date), log_chunks_ensure_partition(d::date)
			FROM generate_series($1::date, $2::date, interval '1 day') AS g(d)`,
			day.AddDate(0, 0, -chunkDaysBehind), day.AddDate(0, 0, p.ahead))
		return err
	})
}

func (p *postgres) ensureChunkDay(ctx context.Context, t time.Time) error {
	day := utcDay(t)
	if _, done := p.chunkDays.Load(day); done {
		return nil
	}
	err := p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT sample_chunks_ensure_partition($1::date)", day)
		return err
	})
	if err == nil {
		p.chunkDays.Store(day, struct{}{})
	}
	return err
}

func (p *postgres) ensureLogDay(ctx context.Context, t time.Time) error {
	day := utcDay(t)
	if _, done := p.logDays.Load(day); done {
		return nil
	}
	err := p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT log_chunks_ensure_partition($1::date)", day)
		return err
	})
	if err == nil {
		p.logDays.Store(day, struct{}{})
	}
	return err
}

func (p *postgres) dropChunksBefore(ctx context.Context, cutoff time.Time) (int, error) {
	rows := 0
	err := p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		var dropped int
		if err := tx.QueryRow(ctx, "SELECT sample_chunks_drop_partitions_before($1)", cutoff.UTC()).Scan(&dropped); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM sample_chunks WHERE t_from < $1 AND tableoid = 'sample_chunks_default'::regclass", cutoff.UTC())
		rows = dropped + int(tag.RowsAffected())
		return err
	})
	return rows, err
}

// MaintainLogs creates the log and sample-chunk partitions around now, then drops the log partitions that end at or before cutoff along with the job log records older than it; a zero cutoff drops nothing. It returns the chunk rows dropped.
func (p *postgres) MaintainLogs(ctx context.Context, now, cutoff time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	if err := p.ensureChunkPartitions(ctx, now); err != nil {
		return 0, err
	}
	if cutoff.IsZero() {
		return 0, nil
	}
	rows := 0
	err := p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		var dropped int
		if err := tx.QueryRow(ctx, "SELECT log_chunks_drop_partitions_before($1)", cutoff.UTC()).Scan(&dropped); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM log_chunks WHERE t < $1 AND tableoid = 'log_chunks_default'::regclass", cutoff.UTC())
		if err != nil {
			return err
		}
		rows = dropped + int(tag.RowsAffected())
		_, err = tx.Exec(ctx, "DELETE FROM job_logs WHERE stored_at < $1", cutoff.UTC())
		return err
	})
	return rows, err
}
