package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
)

// ErrNeedsMaintenanceScope reports a cross-tenant operation called with a context bound to one tenant.
var ErrNeedsMaintenanceScope = errors.New("store: this operation spans tenants and cannot run in a tenant scope")

// BlobRefs returns the blob reference table of st; only the Postgres store has one.
func BlobRefs(st model.Store) (*BlobRefTable, bool) {
	p, ok := st.(*postgres)
	if !ok {
		return nil, false
	}
	return &BlobRefTable{p: p}, true
}

// BlobRefTable is the blob_refs table: the truth about which objects exist and when they expire.
type BlobRefTable struct{ p *postgres }

var _ blob.Refs = (*BlobRefTable)(nil)

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}

func putBlobRefTx(ctx context.Context, tx pgx.Tx, r blob.Ref) error {
	_, err := tx.Exec(ctx, `INSERT INTO blob_refs (tenant, key, sha256, size, kind, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant, key) DO UPDATE SET state = 'active',
		expires_at = CASE WHEN blob_refs.expires_at IS NULL OR EXCLUDED.expires_at IS NULL THEN NULL
			ELSE GREATEST(blob_refs.expires_at, EXCLUDED.expires_at) END`,
		r.Tenant, r.Key, r.SHA256, r.Size, r.Kind, nullTime(r.ExpiresAt))
	return err
}

// Put records ref after its object was written; a second call for the same key extends the expiry and never shortens it.
func (t *BlobRefTable) Put(ctx context.Context, r blob.Ref) error {
	if err := guardTenant(ctx, r.Tenant); err != nil {
		return err
	}
	return t.p.withTenant(ctx, r.Tenant, func(tx pgx.Tx) error { return putBlobRefTx(ctx, tx, r) })
}

// Get returns the reference of key, if any.
func (t *BlobRefTable) Get(ctx context.Context, tenant, key string) (blob.Ref, bool, error) {
	if err := guardTenant(ctx, tenant); err != nil {
		return blob.Ref{}, false, err
	}
	r := blob.Ref{Tenant: tenant, Key: key}
	var exp *time.Time
	err := t.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT sha256, size, kind, expires_at FROM blob_refs
			WHERE tenant = $1 AND key = $2 AND state = 'active'`, tenant, key).Scan(&r.SHA256, &r.Size, &r.Kind, &exp)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return blob.Ref{}, false, nil
	}
	if err != nil {
		return blob.Ref{}, false, err
	}
	if exp != nil {
		r.ExpiresAt = *exp
	}
	return r, true, nil
}

func requireMaintenance(ctx context.Context) error {
	if _, ok := scopedTenant(ctx); ok {
		return ErrNeedsMaintenanceScope
	}
	return nil
}

// Referenced reports which of keys have a reference row, across tenants.
func (t *BlobRefTable) Referenced(ctx context.Context, keys []string) (map[string]bool, error) {
	if err := requireMaintenance(ctx); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	err := t.p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT key FROM blob_refs WHERE key = ANY($1)", keys)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				return err
			}
			out[k] = true
		}
		return rows.Err()
	})
	return out, err
}

// ClaimExpired marks up to limit references that expired at or before now as deleting and returns them; a reference renewed meanwhile is skipped.
func (t *BlobRefTable) ClaimExpired(ctx context.Context, now time.Time, limit int) ([]blob.Ref, error) {
	if err := requireMaintenance(ctx); err != nil {
		return nil, err
	}
	var found []blob.Ref
	err := t.p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant, key, sha256, size, kind, expires_at FROM blob_refs
			WHERE expires_at <= $1 ORDER BY expires_at LIMIT $2`, now.UTC(), limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r blob.Ref
			var exp time.Time
			if err := rows.Scan(&r.Tenant, &r.Key, &r.SHA256, &r.Size, &r.Kind, &exp); err != nil {
				return err
			}
			r.ExpiresAt = exp
			found = append(found, r)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	claimed := found[:0]
	for _, r := range found {
		n := int64(0)
		err := t.p.withTenant(ctx, r.Tenant, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE blob_refs SET state = 'deleting'
				WHERE tenant = $1 AND key = $2 AND expires_at <= $3`, r.Tenant, r.Key, now.UTC())
			n = tag.RowsAffected()
			return err
		})
		if err != nil {
			return nil, err
		}
		if n > 0 {
			claimed = append(claimed, r)
		}
	}
	return claimed, nil
}

// DeleteRef removes a reference that is still marked deleting; a reference renewed after the claim stays.
func (t *BlobRefTable) DeleteRef(ctx context.Context, tenant, key string) error {
	return t.p.withTenant(ctx, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "DELETE FROM blob_refs WHERE tenant = $1 AND key = $2 AND state = 'deleting'", tenant, key)
		return err
	})
}
