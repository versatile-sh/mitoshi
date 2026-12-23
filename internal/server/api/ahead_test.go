package api

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func readAhead(t *testing.T) context.Context {
	t.Helper()
	ctx, end := ahead.Bind(github.WithHeld(t.Context()))
	t.Cleanup(end)
	return ctx
}

type runShelf struct {
	unread int64
	missed chan struct{}
	calls  atomic.Int64
}

func (s *runShelf) read(ctx context.Context, ref scanRef) (int64, error) {
	s.calls.Add(1)
	if ref.rs.ID == s.unread && ahead.Miss(ctx) {
		close(s.missed)
		return 0, ahead.ErrNotHeld
	}
	if s.missed != nil && ref.rs.ID > s.unread {
		<-s.missed
	}
	return ref.rs.ID, nil
}

func forever(int64) time.Duration { return 0 }

func TestManyRunsReadAheadAreAllThereOrMissed(t *testing.T) {
	t.Parallel()
	shelf := &runShelf{unread: 9, missed: make(chan struct{})}
	l := newLoader(time.Now, shelf.read, forever)
	ctx := readAhead(t)
	for i, o := range l.each(ctx, lightRefs(8), 0) {
		if o.val != int64(i+1) || o.pending || o.err != nil {
			t.Errorf("run %d = %+v", i+1, o)
		}
	}
	if ahead.Missed(ctx) || len(l.done)+len(l.inflight) != 0 {
		t.Errorf("missed %v, %d runs kept: the click after it would not look whether they are current", ahead.Missed(ctx), len(l.done)+len(l.inflight))
	}
	ctx = readAhead(t)
	l.each(ctx, lightRefs(20), 0)
	if n := shelf.calls.Load(); !ahead.Missed(ctx) || n > 8+9+aheadWorkers {
		t.Errorf("with run 9 not held: missed %v after %d reads", ahead.Missed(ctx), n-8)
	}
	if vals, failed, pending := l.gather(t.Context(), lightRefs(9), 10*time.Second); len(vals) != 9 || failed+pending != 0 {
		t.Errorf("the page after it has %d runs, %d failed, %d pending", len(vals), failed, pending)
	}
	n := shelf.calls.Load()
	ctx = readAhead(t)
	if got := l.each(ctx, lightRefs(9), 0); ahead.Missed(ctx) || got[8].val != 9 || shelf.calls.Load() != n {
		t.Errorf("run 9 read by a page before = %+v, missed %v, %d more reads", got[8], ahead.Missed(ctx), shelf.calls.Load()-n)
	}
}

func TestAReadAheadDoesNotWaitForTheRunsOfAnotherPage(t *testing.T) {
	t.Parallel()
	gate, began := make(chan struct{}), make(chan struct{}, 1)
	l := newLoader(time.Now, func(ctx context.Context, ref scanRef) (int64, error) {
		if ahead.Miss(ctx) {
			return 0, ahead.ErrNotHeld
		}
		began <- struct{}{}
		<-gate
		return ref.rs.ID, nil
	}, forever)
	if _, _, pending := l.gather(t.Context(), lightRefs(1), 0); pending != 1 {
		t.Fatalf("%d pending", pending)
	}
	<-began
	ctx := readAhead(t)
	if l.each(ctx, lightRefs(1), time.Hour); !ahead.Missed(ctx) {
		t.Error("a run that another page waits for is not held")
	}
	close(gate)
	if vals, _, _ := l.gather(t.Context(), lightRefs(1), 10*time.Second); len(vals) != 1 || vals[0] != 1 {
		t.Errorf("the other page got %v", vals)
	}
}

func TestWhatIsMadeFromHeldRunsAloneIsKept(t *testing.T) {
	t.Parallel()
	shelf := &runShelf{}
	l := newLoader(time.Now, shelf.read, forever).ofHeld()
	for range 2 {
		l.each(readAhead(t), lightRefs(3), 0)
	}
	if n := shelf.calls.Load(); n != 3 || len(l.done) != 3 {
		t.Errorf("%d reads, %d kept, want each made once", n, len(l.done))
	}
}

func TestAWindowReadAheadIsAllThereOrMissed(t *testing.T) {
	t.Parallel()
	var clock clockOf
	var calls atomic.Int64
	r := newReads(clock.now, time.Hour, func(ctx context.Context, repo string, since time.Time, _ *readOf[int]) (int, time.Time, error) {
		calls.Add(1)
		if repo == "o/unread" && ahead.Miss(ctx) {
			return 0, since, ahead.ErrNotHeld
		}
		return len(repo), since, nil
	})
	week := readsAt.Add(-7 * 24 * time.Hour)
	ctx := readAhead(t)
	got := r.gather(ctx, []string{"o/a", "o/bb"}, week)
	if ahead.Missed(ctx) || len(got) != 2 || got["o/bb"].val != 4 {
		t.Errorf("two repositories that are held = %+v, missed %v", got, ahead.Missed(ctx))
	}
	if ctx = readAhead(t); len(r.gather(ctx, []string{"o/a", "o/unread"}, week)) != 2 || !ahead.Missed(ctx) {
		t.Error("a repository that nobody read is not held")
	}
	r.early(readAhead(t), "o/a", week)
	if len(r.kept)+len(r.busy) != 0 {
		t.Errorf("%d windows kept, %d being read", len(r.kept), len(r.busy))
	}
	r.gather(t.Context(), []string{"o/unread"}, week)
	n := calls.Load()
	ctx = readAhead(t)
	if got := r.gather(ctx, []string{"o/unread"}, week); ahead.Missed(ctx) || got["o/unread"].val != 8 || calls.Load() != n {
		t.Errorf("a window that a page read = %+v, missed %v, %d more reads", got, ahead.Missed(ctx), calls.Load()-n)
	}
}

func TestAReadAheadStoresNothing(t *testing.T) {
	t.Parallel()
	var stored, facts atomic.Int64
	s := New(Config{
		Hub: &loaderHub{}, Now: time.Now, Facts: &countedFacts{puts: &facts},
		StoreLater: func(model.Run, model.Job, model.JobLog) { stored.Add(1) },
	})
	ref := model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}
	store := func(ctx context.Context) {
		s.storeLater(ctx, model.Run{RunRef: ref}, model.Job{ID: 11}, model.JobLog{})
		s.keepCaches(ctx, ref, map[int64]jobLogRead{11: {}})
	}
	if store(readAhead(t)); stored.Load()+facts.Load() != 0 {
		t.Errorf("a read ahead stored %d logs and %d facts", stored.Load(), facts.Load())
	}
	if store(t.Context()); stored.Load() != 1 || facts.Load() != 1 {
		t.Errorf("a page stored %d logs and %d facts", stored.Load(), facts.Load())
	}
}

type countedFacts struct{ puts *atomic.Int64 }

func (c *countedFacts) GetCache(context.Context, string, string) (model.CacheEntry, bool, error) {
	return model.CacheEntry{}, false, nil
}

func (c *countedFacts) PutCache(context.Context, string, string, model.CacheEntry) error {
	c.puts.Add(1)
	return nil
}
