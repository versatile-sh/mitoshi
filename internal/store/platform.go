package store

import (
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

// PGPool returns the pool a Postgres store runs on so platform adapters share its connections; it reports false for the memory and file stores.
func PGPool(st model.Store) (*pg.Pool, bool) {
	p, ok := st.(*postgres)
	if !ok {
		return nil, false
	}
	return p.db, true
}
