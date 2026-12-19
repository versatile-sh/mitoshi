package srvconfig

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform"
	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	maxPartitionsAhead = 366
	maxQueueWorkers    = 256
	minLeaseS          = 5
	maxLeaseS          = 3600
	maxPollS           = 300
	maxQueueAttempts   = 50
)

// PlatformConfig holds the team-platform settings; they are read from the server config only, never from a mitoshi.yaml found by name.
type PlatformConfig struct {
	Mode                  string         `json:"mode"`
	Settings              string         `json:"settings"`
	SessionKeyPreviousEnv string         `json:"session_key_previous_env"`
	Postgres              PostgresConfig `json:"postgres"`
	Queue                 QueueConfig    `json:"queue"`
	Leader                LeaderConfig   `json:"leader"`
	Bus                   BusConfig      `json:"bus"`
	Blobs                 BlobsConfig    `json:"blobs"`
	Logs                  LogsConfig     `json:"logs"`
}

// QueueConfig turns the job queue on (off by default) and tunes its workers; zero values select the defaults of the queue package.
type QueueConfig struct {
	Enabled     bool `json:"enabled"`
	Workers     int  `json:"workers"`
	LeaseS      int  `json:"lease_s"`
	PollS       int  `json:"poll_s"`
	MaxAttempts int  `json:"max_attempts"`
}

// LeaderConfig turns leader election on (off by default); RetryS is the pause between attempts to take a role.
type LeaderConfig struct {
	Enabled bool `json:"enabled"`
	RetryS  int  `json:"retry_s"`
}

// BusConfig turns the LISTEN/NOTIFY bus on (off by default).
type BusConfig struct {
	Enabled bool `json:"enabled"`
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
	if err := p.Blobs.validate(postgres); err != nil {
		return err
	}
	if err := p.Logs.validate(postgres, p.Blobs.Enabled()); err != nil {
		return err
	}
	return p.validateRuntime()
}

func (p PlatformConfig) validateRuntime() error {
	q := p.Queue
	if q.Workers < 0 || q.Workers > maxQueueWorkers {
		return fmt.Errorf("config: platform.queue.workers must be between 0 and %d", maxQueueWorkers)
	}
	if q.LeaseS != 0 && (q.LeaseS < minLeaseS || q.LeaseS > maxLeaseS) {
		return fmt.Errorf("config: platform.queue.lease_s must be 0 or between %d and %d", minLeaseS, maxLeaseS)
	}
	if q.PollS < 0 || q.PollS > maxPollS {
		return fmt.Errorf("config: platform.queue.poll_s must be between 0 and %d", maxPollS)
	}
	if q.MaxAttempts < 0 || q.MaxAttempts > maxQueueAttempts {
		return fmt.Errorf("config: platform.queue.max_attempts must be between 0 and %d", maxQueueAttempts)
	}
	if p.Leader.RetryS < 0 || p.Leader.RetryS > maxPollS {
		return fmt.Errorf("config: platform.leader.retry_s must be between 0 and %d", maxPollS)
	}
	return nil
}

// RuntimeConfig maps the platform settings to the runtime configuration.
func (p PlatformConfig) RuntimeConfig(onError func(leader.Role, error)) platform.Config {
	return platform.Config{
		Queue: p.Queue.Enabled,
		QueueConfig: queue.Config{
			Workers: p.Queue.Workers, Lease: time.Duration(p.Queue.LeaseS) * time.Second,
			Poll: time.Duration(p.Queue.PollS) * time.Second, MaxAttempts: p.Queue.MaxAttempts,
		},
		Leader: p.Leader.Enabled || p.SharedState(), LeaderRetry: time.Duration(p.Leader.RetryS) * time.Second,
		Bus: p.Bus.Enabled, OnError: onError,
	}
}

// StoreOptions maps the Postgres settings to store options.
func (p PostgresConfig) StoreOptions() store.Options {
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
