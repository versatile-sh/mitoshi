// Package flight collapses concurrent calls for one key into a single execution.
package flight

import (
	"context"
	"errors"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/ahead"
)

var errPanicked = errors.New("flight: call panicked")

type call[V any] struct {
	done chan struct{}
	v    V
	err  error
}

// Group runs one function at a time per key; callers that arrive meanwhile share its result.
type Group[V any] struct {
	mu    sync.Mutex
	calls map[string]*call[V]
}

// Do runs fn for key unless a call for key is in flight, then waits for it; a waiter stops early when ctx ends.
// A read ahead waits for nobody and keeps nobody waiting: it runs fn by itself.
func (g *Group[V]) Do(ctx context.Context, key string, fn func() (V, error)) (V, error) {
	if ahead.Is(ctx) {
		return fn()
	}
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*call[V])
	}
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		select {
		case <-c.done:
			return c.v, c.err
		case <-ctx.Done():
			var zero V
			return zero, ctx.Err()
		}
	}
	c := &call[V]{done: make(chan struct{}), err: errPanicked}
	g.calls[key] = c
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(c.done)
	}()
	c.v, c.err = fn()
	return c.v, c.err
}
