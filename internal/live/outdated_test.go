package live

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func flagging(n int) *engine.Engine {
	e := engine.New(nil, nil)
	e.Detectors = []model.Detector{ratioDetector{}}
	e.Config.ShardRatio, e.Config.Digest = float64(n), "of "+string(rune('0'+n))
	return e
}

func reflag(e *engine.Engine, n int) {
	next := flagging(n)
	e.Reconfigure(next.Detectors, next.Config)
}

func TestAnotherConfigurationMakesAViewAgainWithoutARead(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	run := mkRun(7, model.StatusCompleted, 1)
	src.setList(run)
	cache := &memCache{m: map[string]model.CacheEntry{}}
	eng := flagging(1)
	opt := Options{Repos: []string{repo}, Source: src, Engine: eng, Cache: cache, OnDemand: func(string) bool { return true }}
	found := func(p *Poller) int {
		t.Helper()
		v, err := p.View(context.Background(), repo, 7, 1)
		if err != nil {
			t.Fatal(err)
		}
		return len(v.Analysis.Findings)
	}
	p := New(opt)
	startPoller(t, p)
	if got := found(p); got != 1 {
		t.Fatalf("findings = %d", got)
	}
	reads := src.getN.Load()
	reflag(eng, 3)
	if got := found(p); got != 3 {
		t.Fatalf("after the change: %d findings", got)
	}

	eng2 := flagging(3)
	opt.Engine = eng2
	if got := found(New(opt)); got != 3 {
		t.Fatalf("the stored view has %d findings", got)
	}
	reflag(eng2, 2)
	if got := found(New(opt)); got != 2 {
		t.Fatalf("a view that another configuration made was served: %d findings", got)
	}
	if got := src.getN.Load(); got != reads {
		t.Errorf("%d reads of the run, want none after the first", got-reads)
	}
}

func TestAnotherConfigurationIsSeenWhileGitHubIsAskedForTheRun(t *testing.T) {
	t.Parallel()
	clock, eng := newFakeClock(), flagging(1)
	src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
	b := newBehindPollerWith(t, eng, src, clock, &memCache{})
	found := func() int {
		t.Helper()
		v, err := b.View(github.WithStale(context.Background()), repo, 7, 1)
		if err != nil {
			t.Fatal(err)
		}
		return len(v.Analysis.Findings)
	}
	if got := found(); got != 1 {
		t.Fatalf("%d findings", got)
	}
	clock.Advance(time.Hour)
	src.hold()
	if got := found(); got != 1 {
		t.Fatalf("while GitHub is asked: %d findings", got)
	}
	for n := 2; n < 5; n++ {
		reflag(eng, n)
		if got := found(); got != n {
			t.Errorf("after change %d, while GitHub is asked: %d findings, want what the configuration of now finds", n, got)
		}
	}
	src.release()
	b.next(t)
	if got := found(); got != 4 {
		t.Errorf("after GitHub answered: %d findings", got)
	}
}

func TestAPageThatIsOpenSeesAnotherConfigurationOnDemand(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	run := mkRun(7, model.StatusCompleted, 1)
	src.setList(run)
	eng := flagging(1)
	p := New(Options{Repos: []string{repo}, Source: src, Engine: eng, OnDemand: func(string) bool { return true }})
	startPoller(t, p)
	if _, err := p.View(context.Background(), repo, 7, 1); err != nil {
		t.Fatal(err)
	}
	p.Runs(repo)
	waitCond(t, func() bool { s, _ := p.Sync(repo); return !s.Syncing })
	events, stop := p.Subscribe(repo, 7)
	defer stop()
	reflag(eng, 3)
	for deadline := time.After(3 * time.Second); ; {
		select {
		case e := <-events:
			if v, ok := e.Data.(model.RunView); ok && e.Type == model.EventRunView && len(v.Analysis.Findings) == 3 {
				if row := p.Runs(repo)[0]; row.Findings != 3 {
					t.Errorf("the list still says %d findings", row.Findings)
				}
				return
			}
		case <-deadline:
			t.Fatal("the open page was not told")
		}
	}
}
