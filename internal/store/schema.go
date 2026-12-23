package store

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

// SchemaVersions lists every migration version this binary knows, the embedded ones and the pgvector ones, in order.
func SchemaVersions() ([]string, error) {
	src, err := migrationSource()
	if err != nil {
		return nil, err
	}
	main, err := pg.Versions(src)
	if err != nil {
		return nil, err
	}
	vec, err := VectorVersions()
	if err != nil {
		return nil, err
	}
	all := append(main, vec...)
	slices.Sort(all)
	return all, nil
}

func openOwner(dsn, directDSN string) (*postgres, error) {
	if !isPostgres(dsn) {
		return nil, errors.New("store: this needs a postgres:// store")
	}
	owner, _, err := pg.SplitRole(dsn)
	if err != nil {
		return nil, err
	}
	return openPostgres(owner, Options{Migrate: pg.Off, DirectDSN: directDSN})
}

// VerifyAuditChains verifies every tenant's audit chain against its anchored head, over dsn without its mitoshi_role so the whole table is visible, and applies no migration.
func VerifyAuditChains(ctx context.Context, dsn, directDSN string) ([]ChainStatus, error) {
	st, err := openOwner(dsn, directDSN)
	if err != nil {
		return nil, err
	}
	defer func() { _ = st.Close() }()
	var tenants []string
	err = st.db.InTx(ctx, adminTenant, func(tx pgx.Tx) error {
		tenants = nil
		rows, err := tx.Query(ctx, "SELECT tenant FROM audit_head UNION SELECT tenant FROM audit ORDER BY 1")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err != nil {
				return err
			}
			tenants = append(tenants, t)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("store: list audit tenants: %w", err)
	}
	out := make([]ChainStatus, 0, len(tenants))
	for _, t := range tenants {
		cs, err := VerifyAudit(ctx, st, t)
		if err != nil {
			return nil, err
		}
		out = append(out, cs)
	}
	return out, nil
}
