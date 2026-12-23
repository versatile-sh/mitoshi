package api

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type readsFixture struct {
	r     *reads[string, int]
	board *trail.Board
	calls atomic.Int64
	gate  chan struct{}
}

func newReadsFixture() *readsFixture {
	f := &readsFixture{gate: make(chan struct{}, 8)}
	now := func() time.Time { return readsAt }
	f.board = trail.New(now)
	f.r = newReads(now, time.Hour, func(ctx context.Context, key string, since time.Time, _ *readOf[int]) (int, time.Time, error) {
		<-f.gate
		trail.Used(ctx, "history of "+key, readsAt)
		return int(f.calls.Add(1)), since, nil
	})
	f.r.wait = 5 * time.Second
	return f
}

func (f *readsFixture) page(ctx context.Context, path string) int {
	ctx, open := f.board.Open(ctx, "", path)
	defer open.Close()
	return f.r.gather(ctx, []string{"o/r"}, time.Time{})["o/r"].val
}

func TestAReadIsMadeAgainOnceWhatItWasMadeFromChanged(t *testing.T) {
	t.Parallel()
	f := newReadsFixture()
	for range 3 {
		f.gate <- struct{}{}
	}
	if first, again := f.page(t.Context(), "trends"), f.page(t.Context(), "trends"); first != 1 || again != 1 {
		t.Fatalf("reads = %d, %d", first, again)
	}
	sub := f.board.Subscribe("")
	defer sub.Close()
	f.board.Checked(t.Context(), "o/r", "history of o/r", trail.Changed)
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want the page to read again", got)
	}
	if v := f.page(github.WithHeld(t.Context()), "trends"); v != 2 {
		t.Errorf("after the change = %d, want a new read", v)
	}
}

func TestAPersonWhoRefreshesReadsAgainWhatCanChange(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]int{"a history": 2, "the log of a finished job": 1} {
		f := newReadsFixture()
		if want == 1 {
			f.r.unchanging()
		}
		f.gate <- struct{}{}
		f.gate <- struct{}{}
		f.page(t.Context(), "trends")
		if v := f.page(github.WithAsk(t.Context()), "trends"); v != want {
			t.Errorf("%s was read %d times, want %d", name, v, want)
		}
	}
}

func TestEveryPageThatWaitedForAReadHearsOfItsChanges(t *testing.T) {
	t.Parallel()
	f := newReadsFixture()
	done := make(chan int)
	for _, path := range []string{"trends", "cost/window"} {
		go func() { done <- f.page(t.Context(), path) }()
	}
	f.gate <- struct{}{}
	f.gate <- struct{}{}
	<-done
	<-done
	sub := f.board.Subscribe("")
	defer sub.Close()
	f.board.Checked(t.Context(), "o/r", "history of o/r", trail.Changed)
	if got := sub.Take(); f.calls.Load() != 1 || len(got) != 2 {
		t.Errorf("%d reads, told %+v", f.calls.Load(), got)
	}
}
