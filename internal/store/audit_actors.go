package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

func (p *postgres) pruneActors(ctx context.Context, before time.Time) error {
	var tenants []string
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT DISTINCT tenant FROM audit_actors WHERE created_at < $1 ORDER BY tenant", before)
		if err != nil {
			return err
		}
		tenants, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	for _, tenant := range tenants {
		if err == nil {
			err = p.db.InTx(ctx, tenant, func(tx pgx.Tx) error { return dropUnusedActors(ctx, tx, tenant, before) })
		}
	}
	return err
}

func dropUnusedActors(ctx context.Context, tx pgx.Tx, tenant string, before time.Time) error {
	var last int64
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM audit WHERE tenant = $1", tenant).Scan(&last); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT s.ref FROM audit_actors s WHERE s.tenant = $1 AND s.created_at < $2
		AND NOT EXISTS (SELECT 1 FROM audit a WHERE a.tenant = $1 AND a.actor_ref = s.ref)`, tenant, before)
	if err != nil {
		return err
	}
	unused, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(unused) == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "audit:"+tenant); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM audit_actors s WHERE s.tenant = $1 AND s.ref = ANY($2)
		AND NOT EXISTS (SELECT 1 FROM audit a WHERE a.tenant = $1 AND a.id > $3 AND a.actor_ref = s.ref)`, tenant, unused, last)
	return err
}
