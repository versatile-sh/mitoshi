package ahead

import (
	"context"
	"errors"
	"testing"
)

func TestAReadAheadEndsAtItsFirstMiss(t *testing.T) {
	t.Parallel()
	ctx, end := Bind(t.Context())
	defer end()
	behind := context.WithoutCancel(ctx)
	if !Is(ctx) || !Is(behind) || Missed(ctx) || ctx.Err() != nil {
		t.Fatalf("before a miss: marked %v, detached %v, missed %v, %v", Is(ctx), Is(behind), Missed(ctx), ctx.Err())
	}
	if !Miss(behind) || !Missed(ctx) || !Missed(behind) || !errors.Is(context.Cause(ctx), ErrNotHeld) {
		t.Errorf("after a miss of its background part: missed %v and %v, cause %v", Missed(ctx), Missed(behind), context.Cause(ctx))
	}
}

func TestEveryOtherReadPasses(t *testing.T) {
	t.Parallel()
	if ctx := t.Context(); Is(ctx) || Miss(ctx) || Missed(ctx) || ctx.Err() != nil {
		t.Errorf("a plain read is taken for a read ahead: %v", ctx.Err())
	}
}

func TestAReadAheadThatFoundEverythingIsOver(t *testing.T) {
	t.Parallel()
	ctx, end := Bind(t.Context())
	end()
	if Missed(ctx) || !errors.Is(context.Cause(ctx), context.Canceled) {
		t.Errorf("missed %v, cause %v", Missed(ctx), context.Cause(ctx))
	}
}
