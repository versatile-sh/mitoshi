package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// EnsureSamplePartitions creates the daily sample partitions from today (UTC) through the configured days ahead and returns how many were new.
func (p *postgres) EnsureSamplePartitions(ctx context.Context, now time.Time) (int, error) {
	day := now.UTC().Truncate(24 * time.Hour)
	n := 0
	err := p.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE samples_ensure_partition(d::date))
			FROM generate_series($1::date, $2::date, interval '1 day') AS g(d)`,
			day, day.AddDate(0, 0, p.ahead)).Scan(&n)
	})
	return n, err
}

// MaintainSamples creates the partitions ahead of now and drops those that end at or before cutoff, with the sealed chunks and the older rows of the default partitions; rows of a partly expired day stay until its partition ends.
func (p *postgres) MaintainSamples(ctx context.Context, now, cutoff time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	if _, err := p.EnsureSamplePartitions(ctx, now); err != nil {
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
		if err := tx.QueryRow(ctx, "SELECT samples_drop_partitions_before($1)", cutoff.UTC()).Scan(&rows); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM samples WHERE t < $1 AND tableoid = 'samples_default'::regclass", cutoff.UTC())
		rows += int(tag.RowsAffected())
		return err
	})
	if err != nil {
		return rows, err
	}
	chunks, err := p.dropChunksBefore(ctx, cutoff)
	return rows + chunks, err
}
