package memo

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/flight"
)

// Answer keeps what a slow question answers. A question asked by several callers at once runs once, and goes on when they stop waiting.
type Answer[T any] struct {
	kept  *Cache[T]
	calls flight.Group[T]
	limit time.Duration
}

// NewAnswer returns an Answer that keeps each value for ttl and gives a question at most limit.
func NewAnswer[T any](ttl, limit time.Duration, now func() time.Time) *Answer[T] {
	return &Answer[T]{kept: NewCache[T](ttl, now), limit: limit}
}

// Get returns the value kept under key, or else that of ask; it stops waiting when ctx ends, and errors are not kept.
func (a *Answer[T]) Get(ctx context.Context, key string, ask func(context.Context) (T, error)) (T, error) {
	v, ok := a.kept.Get(key)
	if ok || ctx.Err() != nil {
		return v, ctx.Err()
	}
	type result struct {
		v   T
		err error
	}
	got := make(chan result, 1)
	go func() {
		own, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.limit)
		defer cancel()
		v, err := a.calls.Do(own, key, func() (T, error) {
			if v, ok := a.kept.Get(key); ok {
				return v, nil
			}
			v, err := ask(own)
			if err == nil {
				a.kept.Put(key, v)
			}
			return v, err
		})
		got <- result{v, err}
	}()
	select {
	case r := <-got:
		return r.v, r.err
	case <-ctx.Done():
		return v, ctx.Err()
	}
}
