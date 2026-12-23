package live

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
)

type settledRuns struct {
	mu    sync.Mutex
	views []model.RunView
}

func (s *settledRuns) add(v model.RunView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.views = append(s.views, v)
}

func (s *settledRuns) all() []model.RunView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]model.RunView(nil), s.views...)
}

func endedAgo(id int64, c model.Conclusion, jobs int, ago time.Duration) model.Run {
	run := mkRun(id, model.StatusCompleted, jobs)
	at := time.Now().Add(-ago)
	started := at.Add(-time.Minute)
	run.Conclusion, run.CreatedAt, run.StartedAt, run.UpdatedAt, run.CompletedAt = c, started, &started, at, &at
	for i := range run.Jobs {
		run.Jobs[i].Conclusion = c
	}
	return run
}

func stillRunning(run model.Run) model.Run {
	run.Status, run.Conclusion, run.CompletedAt = model.StatusInProgress, "", nil
	run.Jobs = nil
	return run
}

func withoutJobs(run model.Run) model.Run {
	run.Jobs = nil
	return run
}

func TestARunNobodyOpenedIsReportedWhenItCompletes(t *testing.T) {
	t.Parallel()
	t.Run("seen by polling", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			src, got := newFakeSource(), &settledRuns{}
			done := endedAgo(7, model.ConclusionFailure, 2, 0)
			src.setRun(done)
			start(t, src, 2*time.Millisecond, 4*time.Millisecond, func(p *Poller) { p.opt.OnCompleted = got.add })
			waitFor(t, func() bool { return src.listN.Load() > 0 })
			src.setList(withoutJobs(done))
			waitFor(t, func() bool { return len(got.all()) > 0 })
			time.Sleep(40 * time.Millisecond)
			views := got.all()
			if len(views) != 1 || views[0].Run.ID != 7 || len(views[0].Run.Jobs) != 2 {
				t.Fatalf("reported %d times, first %+v", len(views), views[0].Run)
			}
		})
	})
	t.Run("told by a webhook", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			src, got := newFakeSource(), &settledRuns{}
			done := endedAgo(8, model.ConclusionFailure, 2, 0)
			src.setRun(done)
			p := start(t, src, time.Hour, time.Hour, func(p *Poller) { p.opt.OnCompleted = got.add })
			waitFor(t, func() bool { return src.listN.Load() > 0 })
			p.ApplyHook(hookRun(stillRunning(done)))
			p.ApplyHook(hookRun(withoutJobs(done)))
			waitFor(t, func() bool { return len(got.all()) > 0 })
			p.ApplyHook(hookRun(withoutJobs(done)))
			time.Sleep(40 * time.Millisecond)
			views := got.all()
			if len(views) != 1 || views[0].Run.ID != 8 || len(views[0].Run.Jobs) != 2 {
				t.Fatalf("reported %d times, first %+v", len(views), views[0].Run)
			}
		})
	})
}

func TestARunIsReportedWhenItEndsAndNotWhileItWaitsForAnApproval(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src, got := newFakeSource(), &settledRuns{}
		waits := endedAgo(9, model.ConclusionActionRequired, 0, 0)
		src.setRun(waits)
		p := start(t, src, time.Hour, time.Hour, func(p *Poller) { p.opt.OnCompleted = got.add })
		waitFor(t, func() bool { return src.listN.Load() > 0 })
		p.ApplyHook(hookRun(waits))
		if n := waiting(p.settler); n != 0 {
			t.Fatalf("%d reports are under way for a run that waits", n)
		}
		done := endedAgo(9, model.ConclusionFailure, 2, 0)
		src.setRun(done)
		p.ApplyHook(hookRun(stillRunning(done)))
		p.ApplyHook(hookRun(withoutJobs(done)))
		waitFor(t, func() bool { return len(got.all()) > 0 })
		if views := got.all(); len(views) != 1 || views[0].Run.Conclusion != model.ConclusionFailure {
			t.Fatalf("reported %d times, first as %s", len(views), views[0].Run.Conclusion)
		}
	})
}

func runSettler(t *testing.T, s *Settler) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

type countingViewer struct {
	fakeViewer
	views atomic.Int32
}

func (c *countingViewer) View(ctx context.Context, run model.Run) (model.RunView, error) {
	c.views.Add(1)
	return c.fakeViewer.View(ctx, run)
}

func waiting(s *Settler) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue)
}

func ids(views []model.RunView) []int64 {
	out := make([]int64, 0, len(views))
	for _, v := range views {
		out = append(out, v.Run.ID)
	}
	slices.Sort(out)
	return out
}

func TestARunIsReportedOnceWhoeverSeesItFirst(t *testing.T) {
	t.Parallel()
	for name, tell := range map[string]func(p *Poller, src *fakeSource, done model.Run){
		"polling then webhook": func(p *Poller, src *fakeSource, done model.Run) {
			src.setList(withoutJobs(done))
			time.Sleep(10 * time.Millisecond)
			p.ApplyHook(hookRun(withoutJobs(done)))
		},
		"webhook then polling": func(p *Poller, src *fakeSource, done model.Run) {
			p.ApplyHook(hookRun(done))
			time.Sleep(10 * time.Millisecond)
			src.setList(withoutJobs(done))
		},
		"a page has it open": func(p *Poller, src *fakeSource, done model.Run) {
			src.setRun(stillRunning(done))
			if _, err := p.View(context.Background(), repo, done.ID, 0); err != nil {
				t.Error(err)
			}
			src.setRun(done)
			src.setList(withoutJobs(done))
			p.ApplyHook(hookRun(withoutJobs(done)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				src, got := newFakeSource(), &settledRuns{}
				done := endedAgo(9, model.ConclusionFailure, 2, 0)
				src.setRun(done)
				p := start(t, src, 2*time.Millisecond, 4*time.Millisecond, func(p *Poller) {
					p.opt.OnCompleted = got.add
					p.settler.opened = time.Millisecond
				})
				waitFor(t, func() bool { return src.listN.Load() > 0 })
				tell(p, src, done)
				waitFor(t, func() bool { return len(got.all()) > 0 })
				time.Sleep(80 * time.Millisecond)
				if n := len(got.all()); n != 1 {
					t.Fatalf("reported %d times, want once", n)
				}
			})
		})
	}
}

func TestAnOpenPageReportsItsRunAndTheSettlerTakesOverWhenItDoesNot(t *testing.T) {
	t.Parallel()
	src, got, clock, seen := newFakeSource(), &settledRuns{}, newFakeClock(), &countingViewer{}
	p := New(Options{Repos: []string{repo}, Source: src, OnCompleted: got.add})
	p.v, p.now = seen, clock.Now
	p.settler.started = clock.Now().Add(-time.Hour)
	r := p.repo(repo)
	run := endedAgo(3, model.ConclusionSuccess, 1, 0)
	at := clock.Now()
	run.CompletedAt, run.UpdatedAt = &at, at
	w := p.viewWatch(r, 3, 1)

	p.notice(r, unsettled{run: run})
	u, _ := p.settler.next()
	p.settler.settle(t.Context(), u)
	if len(got.all()) != 0 || waiting(p.settler) != 1 {
		t.Fatalf("reported %d, waiting %d: an open page must go first", len(got.all()), waiting(p.settler))
	}
	clock.Advance(settlePatience)
	u, _ = p.settler.next()
	p.settler.settle(t.Context(), u)
	if len(got.all()) != 1 {
		t.Fatal("a page that never finished its run kept it unreported")
	}

	other := run
	other.ID = 4
	w = p.viewWatch(r, 4, 1)
	w.completed = true
	p.notice(r, unsettled{run: other})
	u, _ = p.settler.next()
	p.settler.settle(t.Context(), u)
	if len(got.all()) != 1 || src.getN.Load() != 0 || seen.views.Load() != 0 {
		t.Fatalf("reported %d, reads %d, views %d after the page reported it", len(got.all()), src.getN.Load(), seen.views.Load())
	}
}

func TestAStartTakesOnlyTheNewestFewOfTheRunsThatEndedBefore(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		got, settler := &settledRuns{}, NewSettler(SettlerOptions{})
		const repos, each = 3, 28
		for i := range repos {
			src := newFakeSource()
			var list []model.Run
			for j := range each {
				n := j*repos + i + 1
				run := endedAgo(int64(n), model.ConclusionFailure, 1, time.Duration(n)*time.Minute)
				src.setRun(run)
				list = append(list, withoutJobs(run))
			}
			old := endedAgo(int64(1000+i), model.ConclusionFailure, 1, lateWindow+time.Minute)
			src.setRun(old)
			src.setList(append(list, withoutJobs(old))...)
			p := New(Options{Repos: []string{repo}, Source: src, Fast: time.Millisecond, Slow: time.Millisecond, Settler: settler, OnCompleted: got.add})
			p.v = fakeViewer{}
			startPoller(t, p)
			waitFor(t, func() bool { return src.getN.Load() > each })
		}
		waitFor(t, func() bool { return waiting(settler) == lateBacklog })
		runSettler(t, settler)
		waitFor(t, func() bool { return len(got.all()) >= latePerHour && waiting(settler) == 0 })
		time.Sleep(30 * time.Millisecond)
		want := make([]int64, latePerHour)
		for i := range want {
			want[i] = int64(i + 1)
		}
		if seen := ids(got.all()); !slices.Equal(seen, want) {
			t.Fatalf("reported %v, want the %d newest of the whole process", seen, latePerHour)
		}
	})
}

func TestComingBackAfterHoursTakesAFewLateRunsAndEveryFreshOne(t *testing.T) {
	t.Parallel()
	src, got, clock := newFakeSource(), &settledRuns{}, newFakeClock()
	p := New(Options{Repos: []string{repo}, Source: src, OnCompleted: got.add})
	p.v, p.now = fakeViewer{}, clock.Now
	p.settler.started = clock.Now().Add(-24 * time.Hour)
	r := p.repo(repo)
	seen := func(id int64, ago time.Duration) {
		run := endedAgo(id, model.ConclusionFailure, 1, 0)
		at := clock.Now().Add(-ago)
		run.CompletedAt, run.UpdatedAt = &at, at
		p.notice(r, unsettled{run: run, read: true})
	}
	drain := func() {
		for {
			u, _ := p.settler.next()
			if u == nil {
				return
			}
			p.settler.settle(t.Context(), u)
		}
	}
	for i := range 40 {
		seen(int64(100+i), lateAfter+time.Duration(i+1)*time.Minute)
	}
	for i := range 30 {
		seen(int64(200+i), time.Duration(i)*time.Second)
	}
	drain()
	if n := len(got.all()); n != 30+latePerHour {
		t.Fatalf("reported %d runs, want 30 fresh and %d late", n, latePerHour)
	}
	seen(300, 2*time.Hour)
	drain()
	if n := len(got.all()); n != 30+latePerHour {
		t.Fatalf("the late allowance of the hour was passed: %d", n)
	}
	clock.Advance(time.Hour)
	seen(301, 2*time.Hour)
	seen(302, lateWindow+time.Second)
	drain()
	if n := len(got.all()); n != 31+latePerHour {
		t.Fatalf("reported %d, want one more an hour later and none past %s", n, lateWindow)
	}
}

func TestTheFullViewIsBuiltOnlyForTheRunsSomebodyNeeds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src, got, seen := newFakeSource(), &settledRuns{}, &countingViewer{}
		needs := func(run model.Run) bool { return run.Conclusion == model.ConclusionFailure }
		p := New(Options{Repos: []string{repo}, Source: src, OnSettled: got.add, Settler: NewSettler(SettlerOptions{Needs: needs})})
		p.v = seen
		runSettler(t, p.settler)
		p.ApplyHook(hookRun(endedAgo(1, model.ConclusionSuccess, 2, 0)))
		waitFor(t, func() bool { return len(got.all()) == 1 })
		if v := got.all()[0]; !v.Analysis.Unread() || len(v.Jobs) != 2 || seen.views.Load() != 0 || src.getN.Load() != 0 {
			t.Fatalf("a run nobody needs: unread %v, jobs %d, views %d, reads %d", v.Analysis.Unread(), len(v.Jobs), seen.views.Load(), src.getN.Load())
		}
		p.ApplyHook(hookRun(endedAgo(2, model.ConclusionFailure, 2, 0)))
		waitFor(t, func() bool { return len(got.all()) == 2 })
		if v := got.all()[1]; v.Analysis.Unread() || seen.views.Load() != 1 {
			t.Fatalf("a run somebody needs: unread %v, views %d", v.Analysis.Unread(), seen.views.Load())
		}
	})
}

func TestALowBudgetReportsWhatIsKnownAndReadsNothing(t *testing.T) {
	t.Parallel()
	for name, tweak := range map[string]func(*Poller){
		"the share is spent":       func(p *Poller) { p.opt.Budget = stretchPacer{github.Pace{Stretch: 20, Paused: true}} },
		"three quarters are spent": func(p *Poller) { p.opt.Budget = stretchPacer{github.Pace{Stretch: 2.5}} },
		"GitHub is near its limit": func(p *Poller) { p.opt.Remaining = func() int { return 40 } },
		"the repository backs off": func(p *Poller) { p.repo(repo).until = time.Now().Add(time.Hour) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				src, told, read, seen := newFakeSource(), &settledRuns{}, &settledRuns{}, &countingViewer{}
				needs := func(model.Run) bool { return true }
				p := New(Options{Repos: []string{repo}, Source: src, OnSettled: told.add, OnCompleted: read.add, Settler: NewSettler(SettlerOptions{Needs: needs})})
				p.v = seen
				tweak(p)
				runSettler(t, p.settler)
				p.ApplyHook(hookRun(withoutJobs(endedAgo(5, model.ConclusionFailure, 1, 0))))
				waitFor(t, func() bool { return len(told.all()) == 1 })
				time.Sleep(20 * time.Millisecond)
				if v := told.all()[0]; !v.Analysis.Unread() || v.Run.Conclusion != model.ConclusionFailure {
					t.Fatalf("reported %+v", v.Analysis)
				}
				if len(read.all()) != 0 || src.getN.Load() != 0 || seen.views.Load() != 0 || waiting(p.settler) != 0 {
					t.Fatalf("read %d, requests %d, views %d, still waiting %d", len(read.all()), src.getN.Load(), seen.views.Load(), waiting(p.settler))
				}
			})
		})
	}
}

func TestJobsThatNeverSettleDelayAReportButDoNotLoseIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src, got := newFakeSource(), &settledRuns{}
		done := endedAgo(6, model.ConclusionSuccess, 2, 0)
		stuck := done
		stuck.Jobs = slices.Clone(done.Jobs)
		stuck.Jobs[1].Status = model.StatusInProgress
		src.setRun(stuck)
		p := New(Options{Repos: []string{repo}, Source: src, OnCompleted: got.add})
		p.v = fakeViewer{}
		p.settler.retry, p.settler.grace = time.Millisecond, time.Millisecond
		runSettler(t, p.settler)
		p.ApplyHook(hookRun(stuck))
		waitFor(t, func() bool { return len(got.all()) == 1 })
		time.Sleep(20 * time.Millisecond)
		if n := src.getN.Load(); n != settleTries || len(got.all()) != 1 {
			t.Fatalf("%d reads and %d reports, want %d and 1", n, len(got.all()), settleTries)
		}
	})
}

func TestTheLastJobEventSavesTheRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src, got := newFakeSource(), &settledRuns{}
		done := endedAgo(6, model.ConclusionSuccess, 2, 0)
		p := New(Options{Repos: []string{repo}, Source: src, OnCompleted: got.add})
		p.v = fakeViewer{}
		runSettler(t, p.settler)
		early := done
		early.Jobs = slices.Clone(done.Jobs)
		early.Jobs[1].Status = model.StatusInProgress
		p.ApplyHook(hookRun(early))
		time.Sleep(20 * time.Millisecond)
		if len(got.all()) != 0 {
			t.Fatal("reported before the last job")
		}
		p.ApplyHook(hookJob(done.RunRef, done.Jobs[1]))
		waitFor(t, func() bool { return len(got.all()) == 1 })
		if n := src.getN.Load(); n != 0 || !jobsSettled(got.all()[0].Run) {
			t.Fatalf("%d reads although the webhooks carried every job", n)
		}
	})
}

func TestNobodyAskedForTheseRuns(t *testing.T) {
	t.Parallel()
	src, got := newFakeSource(), &settledRuns{}
	done := endedAgo(6, model.ConclusionFailure, 1, 0)
	onDemand := New(Options{Repos: []string{repo}, Source: src, OnCompleted: got.add, OnDemand: func(string) bool { return true }})
	onDemand.v = fakeViewer{}
	onDemand.ApplyHook(hookRun(done))
	ownRuns := New(Options{Repos: []string{repo}, Source: src, OnCompleted: got.add})
	ownRuns.v = fakeViewer{}
	local := done
	local.Provider = localProvider
	ownRuns.ApplyHook(hookRun(local))
	silent := New(Options{Repos: []string{repo}, Source: src})
	silent.v = fakeViewer{}
	silent.ApplyHook(hookRun(done))
	for name, p := range map[string]*Poller{"on demand": onDemand, "local": ownRuns, "nothing listens": silent} {
		if n := waiting(p.settler); n != 0 {
			t.Errorf("%s: %d runs waiting to be read", name, n)
		}
	}
}

func TestAWebhookOnAFollowerIsReportedOnceByTheLeader(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		runs, local := newMemRuns(), bus.NewLocal()
		a, b := newPod(t, runs, local, true), newPod(t, runs, local, false)
		first, second := &settledRuns{}, &settledRuns{}
		a.p.opt.OnCompleted, b.p.opt.OnCompleted = first.add, second.add
		runSettler(t, a.p.settler)
		runSettler(t, b.p.settler)
		done := endedAgo(12, model.ConclusionFailure, 1, 0)
		b.p.ApplyHook(hookRun(done))
		b.p.ApplyHook(hookRun(done))
		waitFor(t, func() bool { return len(first.all()) == 1 })
		time.Sleep(30 * time.Millisecond)
		if len(first.all()) != 1 || len(second.all()) != 0 {
			t.Fatalf("the leader reported %d and the follower %d", len(first.all()), len(second.all()))
		}
	})
}
