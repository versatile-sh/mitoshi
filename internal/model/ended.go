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

type stepsKey struct{}

// WithoutSteps marks the reads under ctx as not about what goes on inside a job or a run, so that their reader is told
// when a job ends and when a run begins or ends, and not at each step.
func WithoutSteps(ctx context.Context) context.Context {
	return context.WithValue(ctx, stepsKey{}, true)
}

// StepsAside is true under a context of WithoutSteps.
func StepsAside(ctx context.Context) bool { return ctx.Value(stepsKey{}) != nil }
