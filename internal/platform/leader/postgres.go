package leader

import (
	"context"
	"fmt"
	"hash/fnv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const (
	keyPrefix    = "mitoshi.leader."
	pingTimeout  = 5 * time.Second
	closeTimeout = 3 * time.Second
)

// Postgres elects through session advisory locks, one dedicated connection per role this pod contends for.
type Postgres struct{ *core }

// NewPostgres returns an elector over pool; retry is the pause between attempts and the health-check period of a held lock, five seconds when zero.
func NewPostgres(pool *pg.Pool, retry time.Duration, onError func(Role, error)) *Postgres {
	p := &Postgres{}
	p.core = newCore(retry, func(ctx context.Context, role Role) (lease, bool, error) {
		return acquire(ctx, pool, role, p.core.retry)
	}, onError)
	return p
}

// Key is the advisory lock key of role.
func Key(role Role) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(keyPrefix + string(role)))
	return int64(h.Sum64())
}

type pgLease struct {
	conn  *pgx.Conn
	key   int64
	lostC chan struct{}
	stop  chan struct{}
	done  chan struct{}
	once  sync.Once
}

func acquire(ctx context.Context, pool *pg.Pool, role Role, every time.Duration) (lease, bool, error) {
	conn, err := pool.Direct(ctx)
	if err != nil {
		return nil, false, err
	}
	key := Key(role)
	var got bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&got); err != nil {
		_ = conn.Close(context.Background())
		return nil, false, fmt.Errorf("leader: lock %s: %w", role, err)
	}
	if !got {
		_ = conn.Close(context.Background())
		return nil, false, nil
	}
	l := &pgLease{conn: conn, key: key, lostC: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	go l.watch(every)
	return l, true, nil
}

func (l *pgLease) watch(every time.Duration) {
	defer close(l.done)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
			err := l.conn.Ping(ctx)
			cancel()
			if err != nil {
				close(l.lostC)
				return
			}
		}
	}
}

func (l *pgLease) lost() <-chan struct{} { return l.lostC }

func (l *pgLease) release() {
	l.once.Do(func() {
		close(l.stop)
		<-l.done
		ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		_, _ = l.conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", l.key)
		_ = l.conn.Close(ctx)
	})
}
