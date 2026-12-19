package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const cacheDirName = "~cache"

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

type fileCacheRecord struct {
	Key string `json:"key"`
	model.CacheEntry
}

func (f *fileStore) cachePath(kind, key string) (string, error) {
	if !validCacheKind(kind) {
		return "", ErrInvalidRef
	}
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(f.dir, cacheDirName, kind, hex.EncodeToString(sum[:])+".json"), nil
}

// GetCache returns the entry stored under kind and key.
func (f *fileStore) GetCache(_ context.Context, kind, key string) (model.CacheEntry, bool, error) {
	path, err := f.cachePath(kind, key)
	if err != nil {
		return model.CacheEntry{}, false, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return model.CacheEntry{}, false, nil
	}
	if err != nil {
		return model.CacheEntry{}, false, err
	}
	var rec fileCacheRecord
	if json.Unmarshal(raw, &rec) != nil || rec.Key != key {
		return model.CacheEntry{}, false, nil
	}
	if info, err := os.Stat(path); err == nil {
		f.touch(path, info)
	}
	return rec.CacheEntry, true, nil
}

// PutCache stores e under kind and key with an atomic file replace.
func (f *fileStore) PutCache(_ context.Context, kind, key string, e model.CacheEntry) error {
	path, err := f.cachePath(kind, key)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(fileCacheRecord{Key: key, CacheEntry: e})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return writeAtomic(path, [][]byte{raw})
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
