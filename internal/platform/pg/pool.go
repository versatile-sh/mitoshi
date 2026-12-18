// Package pg is the Postgres platform layer: a pooled connection with per-transaction tenant scope, a dedicated session connection, and the schema migration runner.
package pg

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	roleParam   = "mitoshi_role"
	connectWait = 30 * time.Second
)

// PoolConfig bounds the pool; a zero field keeps the driver default.
type PoolConfig struct {
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
}

// Options configure Open.
type Options struct {
	DirectDSN string
	Pool      PoolConfig
}

// Pool is a pgx pool whose connections switch to the runtime role, plus the way to reach a dedicated session connection.
type Pool struct {
	pool   *pgxpool.Pool
	dsn    string
	direct string
	role   string
}

// SplitRole removes the mitoshi_role query parameter from dsn and returns it apart.
func SplitRole(dsn string) (clean, role string, err error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", "", errors.New("pg: invalid postgres dsn")
	}
	q := u.Query()
	role = q.Get(roleParam)
	q.Del(roleParam)
	u.RawQuery = q.Encode()
	return u.String(), role, nil
}

func afterConnect(role string) func(context.Context, *pgx.Conn) error {
	if role == "" {
		return nil
	}
	quoted := pgx.Identifier{role}.Sanitize()
	return func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET ROLE "+quoted)
		return err
	}
}

// Open connects to dsn and checks the connection; mitoshi_role in dsn selects the role every connection switches to.
func Open(ctx context.Context, dsn string, opt Options) (*Pool, error) {
	clean, role, err := SplitRole(dsn)
	if err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(clean)
	if err != nil {
		return nil, errors.New("pg: invalid postgres dsn")
	}
	if opt.Pool.MaxConns > 0 {
		cfg.MaxConns = opt.Pool.MaxConns
	}
	if opt.Pool.MinConns > 0 {
		cfg.MinConns = opt.Pool.MinConns
	}
	if opt.Pool.MaxConnLifetime > 0 {
		cfg.MaxConnLifetime = opt.Pool.MaxConnLifetime
	}
	cfg.AfterConnect = afterConnect(role)
	ctx, cancel := context.WithTimeout(ctx, connectWait)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("pg: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pg: connect: %w", err)
	}
	return &Pool{pool: pool, dsn: clean, direct: opt.DirectDSN, role: role}, nil
}

// Raw is the underlying pool, for callers that manage their own transactions.
func (p *Pool) Raw() *pgxpool.Pool { return p.pool }

// InTx runs fn in one transaction with app.tenant set locally to tenant, and commits when fn returns nil.
func (p *Pool) InTx(ctx context.Context, tenant string, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant', $1, true)", tenant); err != nil {
			return err
		}
		return fn(tx)
	})
}

// Direct opens one dedicated session-mode connection for LISTEN and advisory locks; it uses the direct DSN when set and the main DSN otherwise. The caller closes it.
func (p *Pool) Direct(ctx context.Context) (*pgx.Conn, error) {
	dsn, role := p.dsn, p.role
	if p.direct != "" {
		clean, r, err := SplitRole(p.direct)
		if err != nil {
			return nil, err
		}
		dsn = clean
		if r != "" {
			role = r
		}
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pg: direct connect: %w", err)
	}
	if after := afterConnect(role); after != nil {
		if err := after(ctx, conn); err != nil {
			_ = conn.Close(context.Background())
			return nil, fmt.Errorf("pg: direct role: %w", err)
		}
	}
	return conn, nil
}

// Close releases every pooled connection.
func (p *Pool) Close() { p.pool.Close() }
