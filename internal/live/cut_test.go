package live

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const answerTime = 28 * time.Second

func (b behindPoller) cut(t *testing.T, id int64) error {
	t.Helper()
	ctx, done := context.WithTimeout(github.WithStale(t.Context()), answerTime)
	defer done()
	_, err := b.View(ctx, repo, id, 1)
	return err
}

func TestAReadGoesOnWhenTheTimeOfItsAnswerIsOver(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		fails error
		told  trail.Outcome
		asked []string
	}{
		{"and is there for the next one", nil, trail.Changed, nil},
		{"and is made again when it failed", errors.New("down"), trail.Failed, []string{"run 7/1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				clock := newFakeClock()
				src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)))
				b := newBehindPoller(t, src, clock, nil)
				src.take()
				src.fail(tc.fails)
				src.hold()
				for range 3 {
					if err := b.cut(t, 7); !errors.Is(err, context.DeadlineExceeded) {
						t.Fatalf("a view whose read is not done = %v", err)
					}
				}
				if asked := src.take(); !slices.Equal(asked, []string{"run 7/1"}) {
					t.Fatalf("three openings asked %v, want one read that goes on", asked)
				}
				src.release()
				if got, want := b.next(t), (finding{"view|o/r#7#1", tc.told}); got != want {
					t.Fatalf("told %+v, want %+v", got, want)
				}
				src.fail(nil)
				if got := b.view(t, 7, 1); got.Status != model.StatusCompleted {
					t.Fatalf("the view after the read = %+v", got)
				}
				if asked := src.take(); !slices.Equal(asked, tc.asked) {
					t.Errorf("the next opening asked %v, want %v", asked, tc.asked)
				}
				synctest.Wait()
				if n := len(b.told); n != 0 {
					t.Errorf("told %d times more, for an answer that had its view", n)
				}
			})
		})
	}
}

func TestAPersonWhoRefreshesDoesNotGetTheReadOfAnotherPage(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		clock := newFakeClock()
		src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
		b := newBehindPoller(t, src, clock, nil)
		src.take()
		src.hold()
		var pages sync.WaitGroup
		for _, open := range []func(context.Context) error{
			func(ctx context.Context) error { _, err := b.View(ctx, repo, 7, 1); return err },
			func(ctx context.Context) error {
				_, err := b.RefreshRun(github.WithAsk(ctx), repo, 7, 1)
				return err
			},
			func(ctx context.Context) error {
				_, err := b.RefreshRun(github.WithAsk(ctx), repo, 7, 1)
				return err
			},
		} {
			pages.Go(func() {
				if err := open(t.Context()); err != nil {
					t.Error(err)
				}
			})
			synctest.Wait()
		}
		src.release()
		pages.Wait()
		if asked, want := src.take(), []string{"run 7/1", "run 7/1 for a person"}; !slices.Equal(asked, want) {
			t.Errorf("asked %v, want %v", asked, want)
		}
	})
}

func TestOnlySoManyReadsGoOnWithoutTheirAnswer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		clock, src := newFakeClock(), newAttemptSource()
		for id := range int64(readsAtOnce + 5) {
			src.set(attemptOf(id+1, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)))
		}
		b := newBehindPoller(t, src, clock, nil)
		src.hold()
		var pages sync.WaitGroup
		for id := range int64(readsAtOnce + 5) {
			pages.Go(func() {
				if err := b.cut(t, id+1); err == nil {
					t.Errorf("run %d was read", id+1)
				}
			})
		}
		pages.Wait()
		synctest.Wait()
		src.mu.Lock()
		busy := src.busy
		src.mu.Unlock()
		if busy != readsAtOnce {
			t.Errorf("%d reads go on, want %d", busy, readsAtOnce)
		}
		src.release()
		synctest.Wait()
		if n := b.reads.Load(); n != 0 {
			t.Errorf("%d reads are still counted", n)
		}
	})
}

type lateViewer struct {
	fakeViewer
	mu    sync.Mutex
	made  []string
	whole bool
	never bool
	gate  chan struct{}
}

func (l *lateViewer) View(ctx context.Context, run model.Run) (model.RunView, error) {
	patient := model.Patient(ctx)
	if patient && l.gate != nil {
		<-l.gate
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if patient && l.never {
		l.made = append(l.made, "failed")
		return model.RunView{}, errors.New("down")
	}
	l.whole = l.whole || patient
	v, err := l.fakeViewer.View(ctx, run)
	v.Late, v.HasSample = !l.whole, l.whole
	l.made = append(l.made, map[bool]string{true: "whole", false: "late"}[l.whole])
	return v, err
}

func (l *lateViewer) take() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.made)
}

func TestWhatAViewHadNoTimeForIsReadBehindItsAnswer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		status model.Status
		never  bool
		made   []string
		whole  bool
	}{
		{"of a finished run", model.StatusCompleted, false, []string{"late", "whole", "whole"}, true},
		{"of a finished run whose parts nobody gives", model.StatusCompleted, true, []string{"late", "failed"}, false},
		{"of a run that is looked at again anyway", model.StatusInProgress, false, []string{"late"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				clock, cache, viewer := newFakeClock(), &memCache{}, &lateViewer{never: tc.never, gate: make(chan struct{})}
				src := newAttemptSource(attemptOf(7, 1, tc.status, clock.Now().Add(-time.Hour)))
				b := newBehindPollerWith(t, viewer, src, clock, cache)
				first, err := b.View(github.WithStale(t.Context()), repo, 7, 1)
				if err != nil || first.HasSample {
					t.Fatalf("the first view = %+v, %v; want the one without its late part", first, err)
				}
				close(viewer.gate)
				synctest.Wait()
				if made := viewer.take(); !slices.Equal(made, tc.made) {
					t.Errorf("made %v, want %v", made, tc.made)
				}
				if held, over := b.Held(repo, 7, 1); over != (tc.status == model.StatusCompleted) || held.HasSample != tc.whole {
					t.Errorf("the page has %+v, %v; want whole %v", held, over, tc.whole)
				}
				cache.mu.Lock()
				defer cache.mu.Unlock()
				for key, e := range cache.m {
					var v model.RunView
					if strings.Contains(key, "7#1") && json.Unmarshal(e.Body, &v) == nil && v.Run.ID == 7 && !v.HasSample {
						t.Error("the store keeps a view without its late part")
					}
				}
			})
		})
	}
}

func TestAnOpenPageGetsTheLatePartOfItsView(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		clock, viewer := newFakeClock(), &lateViewer{gate: make(chan struct{})}
		src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)))
		b := newBehindPollerWith(t, viewer, src, clock, nil)
		b.view(t, 7, 1)
		events, leave := b.Subscribe(repo, 7)
		defer leave()
		synctest.Wait()
		seen := func() (views, whole int) {
			for len(events) > 0 {
				if v, ok := (<-events).Data.(model.RunView); ok {
					views++
					if v.HasSample {
						whole++
					}
				}
			}
			return views, whole
		}
		if views, whole := seen(); views == 0 || whole != 0 {
			t.Fatalf("the page began with %d views, %d of them whole", views, whole)
		}
		close(viewer.gate)
		synctest.Wait()
		if _, whole := seen(); whole == 0 {
			t.Error("the page did not hear of the whole view")
		}
	})
}
