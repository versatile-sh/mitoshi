// Package leader runs a duty on exactly one pod at a time.
//
// The Postgres adapter holds a session-level advisory lock per role on a dedicated connection,
// so a crashed pod frees the role when Postgres drops the session. Loss is noticed late (on the
// next health check of the connection), so a deposed leader can still act for a moment: every
// leader duty must be idempotent and guarded by a revision, never assume it is alone.
// Advisory locks need a direct or session-pooled connection: PgBouncer transaction pooling breaks them.
package leader

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"time"
)

// Role names a duty that runs on one pod.
type Role string

// The roles a pod can lead.
const (
	Poller      Role = "poller"
	Sweeper     Role = "sweeper"
	Partitions  Role = "partitions"
	Reconciler  Role = "reconciler"
	AuditStream Role = "audit-stream"
)

const defaultRetry = 5 * time.Second

// ErrInvalidRun reports a Run call without a role or a duty.
var ErrInvalidRun = errors.New("leader: Run needs a role and a function")

// Elector runs duties on the pod that holds their role.
type Elector interface {
	// Run contends for role until ctx ends. While this pod leads, fn runs with a context that ends when leadership is lost; when fn returns, leadership is released and contended again after the retry interval.
	Run(ctx context.Context, role Role, fn func(ctx context.Context) error) error
	// Leading reports whether this pod holds role now.
	Leading(role Role) bool
	// WriteMetrics writes the Prometheus text of the leadership gauges.
	WriteMetrics(w io.Writer)
}

type lease interface {
	lost() <-chan struct{}
	release()
}

type acquirer func(ctx context.Context, role Role) (lease, bool, error)

type core struct {
	retry   time.Duration
	acquire acquirer
	onError func(Role, error)
	mu      sync.Mutex
	leading map[Role]bool
}

func newCore(retry time.Duration, acquire acquirer, onError func(Role, error)) *core {
	if retry <= 0 {
		retry = defaultRetry
	}
	if onError == nil {
		onError = func(Role, error) {}
	}
	return &core{retry: retry, acquire: acquire, onError: onError, leading: map[Role]bool{}}
}

func (c *core) set(role Role, v bool) {
	c.mu.Lock()
	c.leading[role] = v
	c.mu.Unlock()
}

func (c *core) Run(ctx context.Context, role Role, fn func(ctx context.Context) error) error {
	if role == "" || fn == nil {
		return ErrInvalidRun
	}
	c.set(role, false)
	for ctx.Err() == nil {
		l, ok, err := c.acquire(ctx, role)
		switch {
		case err != nil:
			if ctx.Err() == nil {
				c.onError(role, err)
			}
		case ok:
			c.set(role, true)
			if err := lead(ctx, l, fn); err != nil && ctx.Err() == nil {
				c.onError(role, err)
			}
			c.set(role, false)
		}
		t := time.NewTimer(c.retry)
		select {
		case <-ctx.Done():
			t.Stop()
		case <-t.C:
		}
	}
	return nil
}

func lead(ctx context.Context, l lease, fn func(ctx context.Context) error) error {
	lctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-l.lost():
			cancel()
		case <-lctx.Done():
		}
	}()
	err := fn(lctx)
	cancel()
	l.release()
	return err
}

func (c *core) Leading(role Role) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.leading[role]
}

func (c *core) WriteMetrics(w io.Writer) {
	c.mu.Lock()
	roles := make([]string, 0, len(c.leading))
	state := map[string]bool{}
	for r, v := range c.leading {
		roles = append(roles, string(r))
		state[string(r)] = v
	}
	c.mu.Unlock()
	sort.Strings(roles)
	fmt.Fprintln(w, "# HELP mitoshi_leader 1 while this pod holds the role, 0 otherwise.")
	fmt.Fprintln(w, "# TYPE mitoshi_leader gauge")
	for _, r := range roles {
		v := 0
		if state[r] {
			v = 1
		}
		fmt.Fprintf(w, "mitoshi_leader{role=%q} %d\n", r, v)
	}
}
