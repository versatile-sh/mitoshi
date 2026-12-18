package server

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const maxPartitionsAhead = 366

// PlatformConfig holds the team-platform settings; they are read from the server config only, never from a mitoshi.yaml found by name.
type PlatformConfig struct {
	Mode                  string         `json:"mode"`
	Settings              string         `json:"settings"`
	SessionKeyPreviousEnv string         `json:"session_key_previous_env"`
	Postgres              PostgresConfig `json:"postgres"`
}

// PostgresConfig tunes the Postgres connection, the migration mode and the sample partitions.
type PostgresConfig struct {
	DirectDSN  string           `json:"direct_dsn"`
	Migrate    string           `json:"migrate"`
	Pool       PoolSettings     `json:"pool"`
	Partitions PartitionSetting `json:"partitions"`
}

// PoolSettings bounds the connection pool; zero keeps the driver default.
type PoolSettings struct {
	MaxConns        int32 `json:"max_conns"`
	MinConns        int32 `json:"min_conns"`
	MaxConnLifetime int   `json:"max_conn_lifetime_s"`
}

// PartitionSetting sets how many daily sample partitions exist ahead of today; zero selects seven.
type PartitionSetting struct {
	AheadDays int `json:"ahead_days"`
}

func (p PlatformConfig) validate(storeDSN string) error {
	pc := p.Postgres
	if _, err := pg.ParseMode(pc.Migrate); err != nil {
		return fmt.Errorf("config: platform.postgres.migrate must be auto, verify or off, got %q", pc.Migrate)
	}
	postgres := strings.HasPrefix(storeDSN, "postgres://") || strings.HasPrefix(storeDSN, "postgresql://")
	if !postgres && (pc.DirectDSN != "" || pc.Migrate != "") {
		return errors.New("config: platform.postgres needs a postgres:// store")
	}
	if pc.DirectDSN != "" {
		u, err := url.Parse(pc.DirectDSN)
		if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
			return errors.New("config: platform.postgres.direct_dsn must be a postgres:// URL")
		}
		if _, hasPassword := u.User.Password(); hasPassword {
			return errors.New("config: platform.postgres.direct_dsn must not hold a password; set PGPASSWORD")
		}
	}
	if pc.Pool.MaxConns < 0 || pc.Pool.MinConns < 0 || pc.Pool.MaxConnLifetime < 0 {
		return errors.New("config: platform.postgres.pool values cannot be negative")
	}
	if pc.Pool.MaxConns > 0 && pc.Pool.MinConns > pc.Pool.MaxConns {
		return errors.New("config: platform.postgres.pool.min_conns cannot exceed max_conns")
	}
	if a := pc.Partitions.AheadDays; a < 0 || a > maxPartitionsAhead {
		return fmt.Errorf("config: platform.postgres.partitions.ahead_days must be between 0 and %d", maxPartitionsAhead)
	}
	return nil
}

func (p PostgresConfig) storeOptions() store.Options {
	mode, _ := pg.ParseMode(p.Migrate)
	return store.Options{
		Migrate:   mode,
		DirectDSN: p.DirectDSN,
		Pool: pg.PoolConfig{
			MaxConns: p.Pool.MaxConns, MinConns: p.Pool.MinConns,
			MaxConnLifetime: time.Duration(p.Pool.MaxConnLifetime) * time.Second,
		},
		PartitionsAhead: p.Partitions.AheadDays,
	}
}
