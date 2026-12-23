package memo

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
)

func TestAReadAheadTakesWhatIsKeptAndKeepsNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	c, a := NewCache[int](time.Hour, clock), NewAnswer[int](time.Hour, time.Minute, clock)
	for name, get := range map[string]func(ctx context.Context, read func(context.Context) (int, error)) (int, error){
		"cache": func(ctx context.Context, read func(context.Context) (int, error)) (int, error) {
			return c.Of(ctx, "k", read)
		},
		"answer": func(ctx context.Context, read func(context.Context) (int, error)) (int, error) {
			return a.Get(ctx, "k", read)
		},
	} {
		src := &madeOf{piece: "pulls", at: now.Add(-time.Hour)}
		aheadOfClick := func() (int, error) {
			ctx, end := ahead.Bind(github.WithHeld(t.Context()))
			defer end()
			return get(ctx, src.read)
		}
		for want := 1; want <= 2; want++ {
			if v, err := aheadOfClick(); v != want || err != nil {
				t.Errorf("%s: read %d ahead = %d, %v", name, want, v, err)
			}
		}
		if v, err := get(t.Context(), src.read); v != 3 || err != nil {
			t.Errorf("%s: the click after it got %d, %v, want its own read", name, v, err)
		}
		if v, err := aheadOfClick(); v != 3 || err != nil {
			t.Errorf("%s: read ahead of what a page keeps = %d, %v", name, v, err)
		}
		now = now.Add(2 * time.Hour)
		src.err = ahead.ErrNotHeld
		if _, err := aheadOfClick(); !errors.Is(err, ahead.ErrNotHeld) {
			t.Errorf("%s: a miss = %v", name, err)
		}
	}
}
