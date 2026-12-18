package bus

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const (
	channel          = "mitoshi_bus"
	defaultReconnect = time.Second
)

// Postgres is the LISTEN/NOTIFY bus; every pod hears every notification, including its own.
type Postgres struct {
	pool      *pg.Pool
	h         *hub
	reconnect time.Duration
}

// NewPostgres returns a bus over pool; reconnect is the pause before the listener reconnects, one second when zero.
func NewPostgres(pool *pg.Pool, reconnect time.Duration) *Postgres {
	if reconnect <= 0 {
		reconnect = defaultReconnect
	}
	return &Postgres{pool: pool, h: newHub(), reconnect: reconnect}
}

// Publish notifies inside tx, so listeners hear it only if tx commits; a nil tx notifies at once.
func (b *Postgres) Publish(ctx context.Context, tx Tx, ev Event) error {
	raw, err := encode(ev)
	if err != nil {
		return err
	}
	if tx == nil {
		_, err = b.pool.Raw().Exec(ctx, "SELECT pg_notify($1, $2)", channel, string(raw))
		return err
	}
	_, err = tx.Exec(ctx, "SELECT pg_notify($1, $2)", channel, string(raw))
	return err
}

// Subscribe returns the events of kinds until ctx ends.
func (b *Postgres) Subscribe(ctx context.Context, kinds ...string) <-chan Event {
	return b.h.subscribe(ctx, kinds)
}

// Run listens until ctx ends, reconnecting after a failure and sending a Resync to every subscriber once it listens again.
func (b *Postgres) Run(ctx context.Context) error {
	needResync := false
	for ctx.Err() == nil {
		conn, err := b.pool.Direct(ctx)
		if err == nil {
			if _, err = conn.Exec(ctx, "LISTEN "+channel); err == nil {
				if needResync {
					b.h.resync()
				}
				for err == nil {
					var n *pgconn.Notification
					n, err = conn.WaitForNotification(ctx)
					if err == nil {
						var ev Event
						if json.Unmarshal([]byte(n.Payload), &ev) == nil && ev.Kind != "" {
							b.h.dispatch(ev)
						}
					}
				}
			}
			_ = conn.Close(context.Background())
		}
		needResync = true
		select {
		case <-ctx.Done():
		case <-time.After(b.reconnect):
		}
	}
	return nil
}

// WriteMetrics writes the bus counters.
func (b *Postgres) WriteMetrics(w io.Writer) { b.h.writeMetrics(w) }
