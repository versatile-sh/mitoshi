package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// TokenPruner deletes the records of API tokens that ended, revoked or expired, before a time.
type TokenPruner interface {
	PruneTokens(ctx context.Context, before time.Time) (int, error)
}

var (
	_ TokenPruner = (*memory)(nil)
	_ TokenPruner = (*fileStore)(nil)
	_ TokenPruner = (*postgres)(nil)
)

func (b *tokenBook) prune(before time.Time) int {
	n := 0
	for id, t := range b.tokens {
		if t.ExpiresAt.Before(before) || (t.RevokedAt != nil && t.RevokedAt.Before(before)) {
			delete(b.tokens, id)
			delete(b.hashes, t.Hash)
			n++
		}
	}
	return n
}

func (m *memory) PruneTokens(ctx context.Context, before time.Time) (int, error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokenBook().prune(before), nil
}

func (f *fileStore) PruneTokens(ctx context.Context, before time.Time) (n int, err error) {
	if err := requireMaintenance(ctx); err != nil {
		return 0, err
	}
	err = f.mutateTokens(func(b *tokenBook) (bool, error) {
		n = b.prune(before)
		return n > 0, nil
	})
	return n, err
}

func (p *postgres) PruneTokens(ctx context.Context, before time.Time) (int, error) {
	n := 0
	err := p.withTenant(ctx, adminTenant, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM api_tokens WHERE expires_at < $1 OR revoked_at < $1", before)
		n = int(tag.RowsAffected())
		return err
	})
	return n, err
}
