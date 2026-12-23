package memo

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func TestACacheHoldsNoExpiredEntry(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	c := NewCache[int](time.Minute, func() time.Time { return now })
	for i := range 3 {
		c.Put(strconv.Itoa(i), i)
		now = now.Add(30 * time.Second)
	}
	if _, ok := c.Get("0"); ok || c.Size() != 2 {
		t.Errorf("%d entries, the first one expired", c.Size())
	}
	if v, ok := c.Get("2"); !ok || v != 2 {
		t.Errorf("newest = %d, %v", v, ok)
	}
}

func TestACacheKeepsAtMostItsNumberOfEntries(t *testing.T) {
	t.Parallel()
	c := NewCache[int](time.Hour, time.Now)
	for i := range apiCacheEntries + 10 {
		c.Put(strconv.Itoa(i), i)
	}
	if _, ok := c.Get(strconv.Itoa(apiCacheEntries + 9)); !ok || c.Size() != apiCacheEntries {
		t.Errorf("%d entries, the newest kept: %v", c.Size(), ok)
	}
}

func TestWhatWasMadeWhileItsTimeRanOutIsNotKept(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		reads := 0
		some := func(ctx context.Context) (int, error) {
			reads++
			select {
			case <-ctx.Done():
				return 1, nil
			case <-time.After(time.Minute):
				return 7, nil
			}
		}
		ctx, done := context.WithTimeout(t.Context(), 28*time.Second)
		defer done()
		c := NewCache[int](time.Hour, time.Now)
		if v, err := c.Of(ctx, "k", some); v != 1 || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("a value that was cut off = %d, %v", v, err)
		}
		if v, err := c.Of(t.Context(), "k", some); v != 7 || err != nil || reads != 2 {
			t.Errorf("the next one got %d, %v after %d reads, want 7 after 2", v, err, reads)
		}
		reads = 0
		a := NewAnswer[int](time.Hour, 28*time.Second, time.Now)
		if _, err := a.Get(t.Context(), "k", some); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("an answer that was cut off came without an error: %v", err)
		}
		if _, err := a.Get(t.Context(), "k", some); err == nil || reads != 2 {
			t.Errorf("%d reads, %v: an answer that was cut off was kept", reads, err)
		}
	})
}

type madeOf struct {
	reads int
	piece string
	at    time.Time
	err   error
}

func (m *madeOf) read(ctx context.Context) (int, error) {
	m.reads++
	trail.Used(ctx, m.piece, m.at)
	return m.reads, m.err
}

func TestAKeptValueTellsEveryReaderWhatItWasMadeFrom(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	c, board := NewCache[int](time.Minute, clock), trail.New(clock)
	src := &madeOf{piece: "pulls", at: now.Add(-time.Hour)}
	first, open := board.Open(t.Context(), "", "prs?page=1")
	if v, err := c.Of(first, "k", src.read); err != nil || v != 1 {
		t.Fatalf("first read = %d, %v", v, err)
	}
	open.Close()
	second, open := board.Open(t.Context(), "", "prs?page=2")
	if v, err := c.Of(second, "k", src.read); err != nil || v != 1 || src.reads != 1 {
		t.Fatalf("second read = %d, %v after %d reads", v, err, src.reads)
	}
	if at, _ := trail.Age(second); !at.Equal(src.at) {
		t.Errorf("the kept value is told to be from %v, want %v", at, src.at)
	}
	open.Close()
	sub := board.Subscribe("")
	defer sub.Close()
	board.Checked(t.Context(), "o/r", "pulls", trail.Changed)
	if got := sub.Take(); len(got) != 2 || !got[0].Changed || !got[1].Changed {
		t.Errorf("told %+v, want both answers to be read again", got)
	}
	third, open := board.Open(t.Context(), "", "prs?page=1")
	defer open.Close()
	if v, err := c.Of(third, "k", src.read); err != nil || v != 2 {
		t.Errorf("after the change = %d, %v, want a new read", v, err)
	}
}

func TestAPersonWhoAsksGetsNoKeptValue(t *testing.T) {
	t.Parallel()
	c, src := NewCache[int](time.Minute, time.Now), &madeOf{piece: "pulls", at: time.Now()}
	for want, ctx := range []context.Context{t.Context(), t.Context(), github.WithAsk(t.Context()), github.WithStale(t.Context())} {
		v, err := c.Of(ctx, "k", src.read)
		if wanted := []int{1, 1, 2, 2}[want]; err != nil || v != wanted {
			t.Errorf("read %d = %d, %v, want %d", want, v, err, wanted)
		}
	}
}

func TestAFailedReadIsNotKept(t *testing.T) {
	t.Parallel()
	c, src := NewCache[int](time.Minute, time.Now), &madeOf{err: errors.New("no answer")}
	for range 2 {
		if _, err := c.Of(t.Context(), "k", src.read); !errors.Is(err, src.err) {
			t.Fatalf("err = %v", err)
		}
	}
	if src.reads != 2 || c.Size() != 0 {
		t.Errorf("%d reads and %d entries, want every try to ask", src.reads, c.Size())
	}
}

func TestForgettingThePullRequestsOfARepositoryIsPassedOn(t *testing.T) {
	t.Parallel()
	s := NewSet(time.Now)
	s.DropPR("o/r")
	var told []string
	s.Outdated = func(repo string) { told = append(told, repo) }
	s.PRCounts.Put("o/r", model.PRCounts{Open: 1})
	s.DropPR("O/R")
	if len(told) != 1 || told[0] != "O/R" || s.PRCounts.Size() != 0 {
		t.Errorf("told %q, %d counts kept", told, s.PRCounts.Size())
	}
}

func TestACacheWithinALimitDropsTheOldestFirst(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	c := NewCache[string](time.Hour, func() time.Time { return now }).Within(10, func(s string) int { return len(s) })
	put := func(key, value string) {
		c.Put(key, value)
		now = now.Add(time.Second)
	}
	held := func(keys ...string) {
		t.Helper()
		for _, k := range keys {
			if _, ok := c.Get(k); !ok {
				t.Errorf("%s was dropped", k)
			}
		}
		if c.Size() != len(keys) {
			t.Errorf("%d entries, want %v", c.Size(), keys)
		}
	}
	put("a", "1234")
	put("b", "1234")
	put("c", "12")
	held("a", "b", "c")
	put("a", "123")
	held("a", "b", "c")
	put("d", "12345")
	held("a", "c", "d")
	put("e", "12345678901")
	held("a", "c", "d")
	put("c", "12345678901")
	held("a", "d")
}
