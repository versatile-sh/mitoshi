package model

import (
	"context"
	"time"
)

type endedKey struct{}

// WithEnded tells the reads under ctx when the job or the run attempt they are about ended, so that a source knows what cannot change any more.
func WithEnded(ctx context.Context, at *time.Time) context.Context {
	if at == nil {
		return ctx
	}
	return context.WithValue(ctx, endedKey{}, *at)
}

// EndedAt returns the time given to WithEnded, zero when what is read goes on or nobody said.
func EndedAt(ctx context.Context) time.Time {
	at, _ := ctx.Value(endedKey{}).(time.Time)
	return at
}
