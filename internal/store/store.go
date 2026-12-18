// Package store persists runs, samples, analyses and audit entries in memory, SQLite or Postgres.
package store

import (
	"errors"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// Open returns the store named by dsn: "memory", "sqlite:<path>" or a postgres:// URL.
func Open(dsn string) (model.Store, error) { return nil, errors.New("store: not built yet") }
