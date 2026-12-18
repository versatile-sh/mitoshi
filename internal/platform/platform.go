// Package platform composes the team-platform ports (queue, leader election, bus) from one configuration.
//
// Each port has a Postgres adapter and a local one. Without a Postgres pool every enabled port
// resolves to its local adapter, which is correct for one process only. Nothing here starts a
// duty: callers register queue handlers and run leader duties themselves.
package platform

import (
	"context"
	"io"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/bus"
	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
)

// Config selects which ports exist; a port that is not enabled is nil in the Runtime.
type Config struct {
	Queue       bool
	QueueConfig queue.Config
	Leader      bool
	LeaderRetry time.Duration
	Bus         bool
	OnError     func(role leader.Role, err error)
}

// Runtime holds the enabled ports; a nil port was not enabled.
type Runtime struct {
	Queue   queue.Queue
	Elector leader.Elector
	Bus     bus.Bus

	mu     sync.Mutex
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// Open builds the enabled ports over pool, or their local adapters when pool is nil; it returns nil when nothing is enabled.
func Open(pool *pg.Pool, cfg Config) *Runtime {
	if !cfg.Queue && !cfg.Leader && !cfg.Bus {
		return nil
	}
	r := &Runtime{}
	if cfg.Bus {
		if pool != nil {
			r.Bus = bus.NewPostgres(pool, 0)
		} else {
			r.Bus = bus.NewLocal()
		}
	}
	if cfg.Leader {
		if pool != nil {
			r.Elector = leader.NewPostgres(pool, cfg.LeaderRetry, cfg.OnError)
		} else {
			r.Elector = leader.NewAlways(cfg.LeaderRetry, cfg.OnError)
		}
	}
	if cfg.Queue {
		if pool != nil {
			r.Queue = queue.NewPostgres(pool, cfg.QueueConfig, r.Bus)
		} else {
			r.Queue = queue.NewLocal(cfg.QueueConfig)
		}
	}
	return r
}

// Start runs the bus listener and the queue workers until ctx ends or Close is called; it is a no-op on a nil Runtime.
func (r *Runtime) Start(ctx context.Context) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		return
	}
	ctx, r.cancel = context.WithCancel(ctx)
	if r.Bus != nil {
		r.wg.Go(func() { _ = r.Bus.Run(ctx) })
	}
	if r.Queue != nil {
		r.wg.Go(func() { _ = r.Queue.Run(ctx) })
	}
}

// Close stops what Start began and waits for it; it is a no-op on a nil Runtime.
func (r *Runtime) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	cancel := r.cancel
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	r.wg.Wait()
}

// WriteMetrics writes the Prometheus text of every enabled port; it is a no-op on a nil Runtime.
func (r *Runtime) WriteMetrics(w io.Writer) {
	if r == nil {
		return
	}
	if r.Queue != nil {
		r.Queue.WriteMetrics(w)
	}
	if r.Elector != nil {
		r.Elector.WriteMetrics(w)
	}
	if r.Bus != nil {
		r.Bus.WriteMetrics(w)
	}
}
