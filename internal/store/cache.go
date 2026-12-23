package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func validCacheKind(kind string) bool { return validName(kind) }

func cacheSlot(kind, key string) string { return kind + "\x00" + key }

// GetCache returns the entry stored under kind and key.
func (m *memory) GetCache(_ context.Context, kind, key string) (model.CacheEntry, bool, error) {
	if !validCacheKind(kind) {
		return model.CacheEntry{}, false, ErrInvalidRef
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.cache[cacheSlot(kind, key)]
	return e, ok, nil
}

// PutCache stores e under kind and key, replacing any previous entry.
func (m *memory) PutCache(_ context.Context, kind, key string, e model.CacheEntry) error {
	if !validCacheKind(kind) {
		return ErrInvalidRef
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cache == nil {
		m.cache = map[string]model.CacheEntry{}
	}
	m.cache[cacheSlot(kind, key)] = e
	return nil
}

// GetCache returns the entry stored under kind and key.
func (p *postgres) GetCache(ctx context.Context, kind, key string) (model.CacheEntry, bool, error) {
	if !validCacheKind(kind) {
		return model.CacheEntry{}, false, ErrInvalidRef
	}
	var e model.CacheEntry
	found := false
	err := p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT etag, next, immutable, body, at FROM cache_entries
			WHERE tenant = $1 AND kind = $2 AND key = $3`, systemTenant, kind, key).
			Scan(&e.ETag, &e.Next, &e.Immutable, &e.Body, &e.At)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	return e, found, err
}

// PutCache upserts e under kind and key.
func (p *postgres) PutCache(ctx context.Context, kind, key string, e model.CacheEntry) error {
	if !validCacheKind(kind) {
		return ErrInvalidRef
	}
	return p.withTenant(ctx, systemTenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO cache_entries (tenant, kind, key, etag, next, immutable, body, at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (tenant, kind, key) DO UPDATE
			SET etag = EXCLUDED.etag, next = EXCLUDED.next, immutable = EXCLUDED.immutable, body = EXCLUDED.body, at = EXCLUDED.at`,
			systemTenant, kind, key, e.ETag, e.Next, e.Immutable, e.Body, e.At)
		return err
	})
}
