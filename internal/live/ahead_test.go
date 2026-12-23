package live

import (
	"context"
	"errors"
	"slices"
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

func (b behindPoller) untouched(t *testing.T, what string) {
	t.Helper()
	r := b.repo(repo)
	r.mu.Lock()
	watches, kicked, looking := len(r.watches), r.kickList, r.looking
	r.mu.Unlock()
	b.lookMu.Lock()
	looks := len(b.behind.waiting) + b.behind.working + len(b.soon.waiting) + b.soon.working
	b.lookMu.Unlock()
	if watches+looks > 0 || kicked || looking {
		t.Errorf("%s: %d runs are watched, %d looks wait, the list is asked for: %v %v", what, watches, looks, kicked, looking)
	}
	if asked := b.src.take(); len(asked) != 0 || len(b.told) != 0 {
		t.Errorf("%s: GitHub was asked for %v, %d were told", what, asked, len(b.told))
	}
}

func TestAReadAheadOfARunStartsNothing(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)), attemptOf(8, 2, model.StatusInProgress, clock.Now()))
	b := newBehindPoller(t, src, clock, cache)
	for _, key := range []watchKey{{7, 1}, {7, 0}, {8, 2}, {8, 0}} {
		ctx := readAhead(t)
		if v, err := b.View(ctx, repo, key.id, key.attempt); !errors.Is(err, ahead.ErrNotHeld) || !ahead.Missed(ctx) || v.Run.ID != 0 {
			t.Errorf("a run that nobody read, %v = %+v, %v", key, v.Run, err)
		}
	}
	b.untouched(t, "with nothing held")

	b.view(t, 7, 0)
	b.view(t, 8, 0)
	b.stop()
	clock.Advance(time.Hour)
	b = newBehindPoller(t, src, clock, cache)
	src.take()
	for key, attempt := range map[watchKey]int{{7, 1}: 1, {7, 0}: 1, {8, 2}: 2, {8, 0}: 2} {
		ctx := readAhead(t)
		if v, err := b.View(ctx, repo, key.id, key.attempt); err != nil || ahead.Missed(ctx) || v.Run.ID != key.id || v.Run.Attempt != attempt {
			t.Errorf("a run that is held, %v = %+v, %v", key, v.Run.RunRef, err)
		}
	}
	b.untouched(t, "with the run held")
	src.hold()
	if got := b.view(t, 8, 2); got.Status != model.StatusInProgress {
		t.Errorf("the click after it shows %+v", got.RunRef)
	}
	src.release()
	b.next(t)
	if asked := src.take(); !slices.Equal(asked, []string{"run 8/2"}) {
		t.Errorf("the click after it asked %v, want one look at the run", asked)
	}
}

func TestAReadAheadOfARunListStartsNothing(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	run := attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour))
	src := newAttemptSource(run)
	src.lists(run)
	b := newBehindPoller(t, src, clock, cache)
	ctx := readAhead(t)
	if rows := b.List(ctx, repo); len(rows) != 0 || !ahead.Missed(ctx) {
		t.Errorf("a list that nobody read = %d rows, missed %v", len(rows), ahead.Missed(ctx))
	}
	b.untouched(t, "with nothing held")
	b.Refresh(t.Context(), repo)
	b.stop()

	clock.Advance(time.Hour)
	b = newBehindPoller(t, src, clock, cache)
	src.take()
	ctx = readAhead(t)
	if rows := b.List(ctx, repo); len(rows) != 1 || rows[0].ID != 7 || ahead.Missed(ctx) {
		t.Errorf("a list that is held = %+v, missed %v", rows, ahead.Missed(ctx))
	}
	b.untouched(t, "with the list held")
	ctx = readAhead(t)
	if rows := b.List(ctx, "o/unknown"); rows != nil || ahead.Missed(ctx) {
		t.Errorf("a repository that nobody follows = %+v, missed %v", rows, ahead.Missed(ctx))
	}
}

func TestTheListOfARepositoryWithoutWorkflowsIsEmptyAndWhole(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	src := newProbeSource()
	src.has.Store(false)
	var polled atomic.Bool
	visit := func() *Poller {
		p := New(Options{Repos: []string{repo}, Source: src, OnDemand: func(string) bool { return !polled.Load() }})
		p.now = c.now
		return p
	}
	read := func(p *Poller) (missed, kicked bool) {
		ctx := readAhead(t)
		if rows := p.List(ctx, repo); len(rows) != 0 {
			t.Fatalf("rows = %+v", rows)
		}
		p.Runs(repo)
		r := p.repo(repo)
		r.mu.Lock()
		defer r.mu.Unlock()
		kicked, r.kickList = r.kickList, false
		return ahead.Missed(ctx), kicked
	}
	p := visit()
	if missed, kicked := read(p); !missed || !kicked {
		t.Errorf("before anybody asked whether it has workflows: missed %v, asked for %v", missed, kicked)
	}
	polled.Store(true)
	cycleOnce(p, repo)
	polled.Store(false)
	if missed, kicked := read(p); missed || kicked {
		t.Errorf("known to have none: missed %v, asked for %v", missed, kicked)
	}
	c.advance(actionsRecheck)
	if missed, kicked := read(p); !missed || !kicked {
		t.Errorf("after the answer became old: missed %v, asked for %v", missed, kicked)
	}
	p = visit()
	cycleOnce(p, repo)
	c.advance(2 * actionsRecheck)
	if missed, kicked := read(p); missed || kicked {
		t.Errorf("an empty list that is held: missed %v, asked for %v", missed, kicked)
	}
}
