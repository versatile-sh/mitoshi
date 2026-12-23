// Package ahead marks what a page reads before anybody opened it: such a read is answered by what is held, or not at all.
package ahead

import (
	"context"
	"errors"
	"sync/atomic"
)

// ErrNotHeld ends a read ahead: its answer needs something that is not held.
var ErrNotHeld = errors.New("not held")

type key struct{}

type read struct {
	end    context.CancelCauseFunc
	missed atomic.Bool
}

// Bind marks what is read under ctx as one read ahead; it ends at the first Miss, or with the returned function.
func Bind(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, end := context.WithCancelCause(ctx)
	return context.WithValue(ctx, key{}, &read{end: end}), func() { end(nil) }
}

func of(ctx context.Context) *read {
	r, _ := ctx.Value(key{}).(*read)
	return r
}

// Is reports whether ctx belongs to a read ahead, also after it was detached from its request.
func Is(ctx context.Context) bool { return of(ctx) != nil }

// Miss stands before everything that asks, waits, writes or goes on behind an answer: it ends a read ahead, and lets every other read pass with false.
func Miss(ctx context.Context) bool {
	r := of(ctx)
	if r == nil {
		return false
	}
	r.missed.Store(true)
	r.end(ErrNotHeld)
	return true
}

// Missed reports whether ctx belongs to a read ahead that ended at a Miss.
func Missed(ctx context.Context) bool {
	r := of(ctx)
	return r != nil && r.missed.Load()
}
