package live

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type probeSource struct {
	*fakeSource
	workflows atomic.Int32
	pushes    atomic.Int32
	has       atomic.Bool
	pushedAt  atomic.Int64
}

func newProbeSource() *probeSource {
	s := &probeSource{fakeSource: newFakeSource()}
	s.has.Store(true)
	return s
}

func (s *probeSource) HasWorkflows(context.Context, string) (bool, error) {
	s.workflows.Add(1)
	return s.has.Load(), nil
}

func (s *probeSource) PushedAt(context.Context, string) (time.Time, error) {
	s.pushes.Add(1)
	return time.Unix(s.pushedAt.Load(), 0), nil
}

type clock struct{ t atomic.Int64 }

func (c *clock) now() time.Time          { return time.Unix(c.t.Load(), 0) }
func (c *clock) advance(d time.Duration) { c.t.Add(int64(d.Seconds())) }

func probePoller(src model.Source, c *clock, repos ...string) *Poller {
	p := New(Options{Repos: repos, Source: src})
	p.now = c.now
	return p
}

func stateOf(p *Poller, repo string) string {
	r := p.repo(repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	return p.stateLocked(r)
}

func cycleOnce(p *Poller, repo string) bool {
	r := p.repo(repo)
	active := p.cycle(context.Background(), r, modeFull)
	p.nextWait(r, active)
	return active
}

func completed(id int64) model.Run {
	return model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: 1}, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess}
}

func TestRepoWithoutWorkflowsIsNeverPolledForRuns(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	src := newProbeSource()
	src.has.Store(false)
	p := probePoller(src, c, repo)
	cycleOnce(p, repo)
	c.advance(7 * time.Hour)
	cycleOnce(p, repo)
	if got := stateOf(p, repo); got != StateNoActions {
		t.Fatalf("state = %s, want %s", got, StateNoActions)
	}
	if n := src.listN.Load(); n != 0 {
		t.Fatalf("listed runs %d times for a repo without workflows", n)
	}
}

func TestARepositoryWithoutAWorkflowSaysWhenItWasLookedAt(t *testing.T) {
	t.Parallel()
	for name, onDemand := range map[string]bool{"polling": false, "on demand": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				src := newProbeSource()
				src.has.Store(false)
				p := New(Options{Repos: []string{repo}, Source: src, OnDemand: func(string) bool { return onDemand }})
				startPoller(t, p)
				look := func(when string) {
					t.Helper()
					at := time.Now()
					if s, ok := p.Refresh(t.Context(), repo); !ok || s.Syncing || s.SyncedAt == nil || !s.SyncedAt.Equal(at) {
						t.Fatalf("%s: %+v, want one that was looked at now", when, s)
					}
					synctest.Wait()
				}
				look("the first time")
				time.Sleep(time.Hour)
				look("an hour later, when somebody presses refresh")
				src.has.Store(true)
				src.setList(completed(1))
				time.Sleep(time.Minute)
				look("after its first workflow came")
				if rows := p.Runs(repo); len(rows) != 1 {
					t.Errorf("%d runs", len(rows))
				}
			})
		})
	}
}

func TestIdleRepoWakesOnAdvancedPushAndSleepsAfterTheWindow(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	src := newProbeSource()
	src.setList(completed(1))
	p := probePoller(src, c, repo)
	p.NotePush(repo, c.now().Add(-time.Hour))
	cycleOnce(p, repo)
	if got := stateOf(p, repo); got != StateIdle {
		t.Fatalf("state = %s, want idle after a quiet first pass", got)
	}
	listed := src.listN.Load()
	cycleOnce(p, repo)
	cycleOnce(p, repo)
	if src.listN.Load() != listed {
		t.Fatalf("an idle repo listed runs without a push")
	}
	p.NotePush(repo, c.now().Add(-time.Hour))
	if r := p.repo(repo); r.wake {
		t.Fatal("an unchanged pushed_at must not wake the repo")
	}
	p.NotePush(repo, c.now())
	if got := stateOf(p, repo); got != StateActive {
		t.Fatalf("state = %s, want active after a push", got)
	}
	cycleOnce(p, repo)
	if src.listN.Load() != listed+1 {
		t.Fatalf("list calls = %d, want %d after one wake", src.listN.Load(), listed+1)
	}
	c.advance(activeWindow + time.Minute)
	cycleOnce(p, repo)
	if got := stateOf(p, repo); got != StateIdle {
		t.Fatalf("state = %s, want idle after the window", got)
	}
}

func TestRunInProgressKeepsTheRepoActive(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	src := newProbeSource()
	run := completed(2)
	run.Status = model.StatusInProgress
	src.setList(run)
	p := probePoller(src, c, repo)
	p.NotePush(repo, c.now().Add(-24*time.Hour))
	if !cycleOnce(p, repo) {
		t.Fatal("a run in progress must report active")
	}
	c.advance(time.Hour)
	if got := stateOf(p, repo); got != StateActive {
		t.Fatalf("state = %s, want active while the run is in progress", got)
	}
}

func TestHookedRepoReportsWebhook(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	p := probePoller(newProbeSource(), c, repo)
	r := p.repo(repo)
	r.mu.Lock()
	r.lastHook = c.now()
	r.mu.Unlock()
	if got := stateOf(p, repo); got != StateWebhook {
		t.Fatalf("state = %s, want %s", got, StateWebhook)
	}
}

func TestSourceWithoutProbeKeepsPlainPolling(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	src := newFakeSource()
	p := probePoller(src, c, repo)
	cycleOnce(p, repo)
	cycleOnce(p, repo)
	if got := stateOf(p, repo); got != StateActive {
		t.Fatalf("state = %s, want active without a probe", got)
	}
	if src.listN.Load() < 2 {
		t.Fatal("a source without a probe must keep polling")
	}
}

func TestIdleFleetCostsOneListNotOnePerRepo(t *testing.T) {
	t.Parallel()
	const n = 100
	c := &clock{}
	c.t.Store(1_000_000)
	src := newProbeSource()
	src.setList(completed(1))
	repos := make([]string, n)
	for i := range repos {
		repos[i] = fmt.Sprintf("o/r%d", i)
	}
	p := probePoller(src, c, repos...)
	pushed := c.now().Add(-time.Hour)
	for _, r := range repos {
		p.NotePush(r, pushed)
		cycleOnce(p, r)
	}
	listed, checked := src.listN.Load(), src.workflows.Load()
	for range 12 {
		c.advance(5 * time.Minute)
		for _, r := range repos {
			p.NotePush(r, pushed)
			cycleOnce(p, r)
		}
	}
	if got := src.listN.Load() - listed; got != 0 {
		t.Fatalf("idle repos listed runs %d times in an hour", got)
	}
	if got := src.workflows.Load() - checked; got != 0 {
		t.Fatalf("idle repos checked workflows %d times in an hour", got)
	}
	if got := src.pushes.Load(); got != 0 {
		t.Fatalf("a fresh discovery feed must not be probed, got %d probes", got)
	}
}

func TestStaleFeedProbesPushOnce(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	src := newProbeSource()
	src.setList(completed(1))
	src.pushedAt.Store(c.now().Add(-time.Hour).Unix())
	p := probePoller(src, c, repo)
	cycleOnce(p, repo)
	c.advance(20 * time.Minute)
	cycleOnce(p, repo)
	if src.pushes.Load() != 1 {
		t.Fatalf("probes = %d, want 1", src.pushes.Load())
	}
	if src.listN.Load() != 1 {
		t.Fatalf("an unchanged push must not list runs again, listed %d", src.listN.Load())
	}
	src.pushedAt.Store(c.now().Unix())
	c.advance(20 * time.Minute)
	cycleOnce(p, repo)
	if src.listN.Load() != 2 {
		t.Fatalf("an advanced push must list runs, listed %d", src.listN.Load())
	}
}

func TestUnsupportedProbeFallsBackToPolling(t *testing.T) {
	t.Parallel()
	c := &clock{}
	c.t.Store(1_000_000)
	p := probePoller(unsupportedProbe{newFakeSource()}, c, repo)
	cycleOnce(p, repo)
	if r := p.repo(repo); !r.noProbe {
		t.Fatal("ErrUnsupported must mark the repo as not probeable")
	}
}

type unsupportedProbe struct{ *fakeSource }

func (unsupportedProbe) HasWorkflows(context.Context, string) (bool, error) {
	return false, errors.ErrUnsupported
}

func (unsupportedProbe) PushedAt(context.Context, string) (time.Time, error) {
	return time.Time{}, errors.ErrUnsupported
}
