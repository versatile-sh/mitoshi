package memo

import (
	"cmp"
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/flight"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

// Answer keeps what a slow question answers. A question asked by several callers at once runs once, and goes on when they stop waiting.
type Answer[T any] struct {
	kept  *Cache[T]
	calls flight.Group[cacheEntry[T]]
	limit time.Duration
}

// NewAnswer returns an Answer that keeps each value for ttl and gives a question at most limit.
func NewAnswer[T any](ttl, limit time.Duration, now func() time.Time) *Answer[T] {
	return &Answer[T]{kept: NewCache[T](ttl, now), limit: limit}
}

// Get returns the value kept under key, or else that of ask; it stops waiting when ctx ends, and errors are not kept.
// As in a Cache, a value made from something that changed since is asked for again, and so is every value by a person who refreshes; what a read ahead asks is not kept.
func (a *Answer[T]) Get(ctx context.Context, key string, ask func(context.Context) (T, error)) (T, error) {
	v, ok := a.kept.Held(ctx, key)
	if ok || ctx.Err() != nil {
		return v, ctx.Err()
	}
	if ahead.Is(ctx) {
		return ask(ctx)
	}
	type result struct {
		e   cacheEntry[T]
		err error
	}
	turn := key
	if github.Asked(ctx) {
		turn += "\x00asked"
	}
	got := make(chan result, 1)
	go func() {
		own, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.limit)
		defer cancel()
		e, err := a.calls.Do(own, turn, func() (cacheEntry[T], error) {
			if e, ok := a.kept.held(own, key); ok {
				return e, nil
			}
			inner, made := trail.Making(own)
			v, err := ask(inner)
			if err = cmp.Or(err, own.Err()); err != nil {
				return cacheEntry[T]{v: v}, err
			}
			return a.kept.put(key, v, made()), nil
		})
		got <- result{e, err}
	}()
	select {
	case r := <-got:
		r.e.made.Note(ctx)
		return r.e.v, r.err
	case <-ctx.Done():
		return v, ctx.Err()
	}
}
