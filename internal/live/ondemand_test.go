package live

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type fakeClock struct{ ns atomic.Int64 }

func newFakeClock() *fakeClock {
	c := &fakeClock{}
	c.ns.Store(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC).UnixNano())
	return c
}

func (c *fakeClock) Now() time.Time          { return time.Unix(0, c.ns.Load()).UTC() }
func (c *fakeClock) Advance(d time.Duration) { c.ns.Add(int64(d)) }

type countingGitHub struct {
	url   string
	mu    sync.Mutex
	paths map[string]int
}

func newCountingGitHub() *countingGitHub {
	q := &quotaServer{limit: 5000, remaining: 5000, lowest: 5000, reset: time.Now().Add(time.Hour)}
	c := &countingGitHub{paths: map[string]int{}}
	c.url = serveInMemory(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		c.paths[r.URL.Path]++
		c.mu.Unlock()
		q.serve(w, r)
	})
	return c
}

func (c *countingGitHub) total() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, v := range c.paths {
		n += v
	}
	return n
}

func (c *countingGitHub) lists(repo string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.paths["/repos/"+repo+"/actions/runs"]
}

func onDemandPoller(t *testing.T, gh *countingGitHub, clock *fakeClock, on bool, repos ...string) *Poller {
	t.Helper()
	opt := Options{Repos: repos, Source: github.NewSource(github.NewClient("tok", gh.url)), Fast: time.Millisecond, Slow: time.Millisecond}
	if on {
		opt.OnDemand = func(string) bool { return true }
	}
	p := New(opt)
	p.v = fakeViewer{}
	p.now = clock.Now
	startPoller(t, p)
	return p
}

var threeRepos = []string{"o/a", "o/b", "o/c"}

func TestOnDemandReadsNothingOverAnIdleHourButBackgroundDoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gh := newCountingGitHub()
		clock := newFakeClock()
		onDemandPoller(t, gh, clock, true, threeRepos...)
		for range 60 {
			clock.Advance(time.Minute)
			time.Sleep(5 * time.Millisecond)
		}
		if n := gh.total(); n != 0 {
			t.Fatalf("on-demand idle hour sent %d GitHub requests, want 0", n)
		}

		bg := newCountingGitHub()
		onDemandPoller(t, bg, newFakeClock(), false, threeRepos...)
		waitWithin(t, 2*time.Second, func() bool { return bg.total() > 0 })
		t.Logf("background sent %d requests in the same idle window, on-demand sent 0", bg.total())
	})
}

func TestRefreshSyncsOnlyTheAskedScopeOnceAndServesTheStoreWithinTheGap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gh := newCountingGitHub()
		clock := newFakeClock()
		p := onDemandPoller(t, gh, clock, true, threeRepos...)
		ctx := context.Background()

		st, ok := p.Refresh(ctx, "o/a")
		if !ok || st.SyncedAt == nil || st.Stored == 0 {
			t.Fatalf("refresh = %+v ok=%v", st, ok)
		}
		if got := gh.lists("o/a"); got != 1 {
			t.Fatalf("list calls after one refresh = %d, want 1", got)
		}
		if gh.lists("o/b") != 0 || gh.lists("o/c") != 0 {
			t.Fatal("refreshing one repository read another")
		}
		before := gh.total()
		clock.Advance(time.Second)
		p.Refresh(ctx, "o/a")
		if gh.total() != before {
			t.Fatalf("a refresh inside the gap sent %d requests", gh.total()-before)
		}
		clock.Advance(defaultMinGap)
		p.Refresh(ctx, "o/a")
		if got := gh.lists("o/a"); got != 2 {
			t.Fatalf("list calls after the gap = %d, want 2", got)
		}
	})
}

type slowSource struct {
	*fakeSource
	release chan struct{}
}

func (s slowSource) ListRuns(ctx context.Context, repo string, o model.ListOptions) ([]model.Run, error) {
	<-s.release
	return s.fakeSource.ListRuns(ctx, repo, o)
}

func TestConcurrentRefreshesShareOneSync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := slowSource{fakeSource: newFakeSource(), release: make(chan struct{})}
		src.setList(mkRun(1, model.StatusCompleted, 1))
		clock := newFakeClock()
		p := New(Options{Repos: []string{repo}, Source: src, OnDemand: func(string) bool { return true }})
		p.v = fakeViewer{}
		p.now = clock.Now
		startPoller(t, p)
		var wg sync.WaitGroup
		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				p.Refresh(context.Background(), repo)
			}()
		}
		waitCond(t, func() bool {
			r := p.repo(repo)
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.syncing
		})
		clock.Advance(time.Hour)
		time.Sleep(50 * time.Millisecond)
		close(src.release)
		wg.Wait()
		if n := src.listN.Load(); n != 1 {
			t.Fatalf("20 concurrent refreshes made %d list calls, want 1", n)
		}
	})
}

func TestAViewWithNoStoredDataSyncsOnceWithoutARefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gh := newCountingGitHub()
		clock := newFakeClock()
		p := onDemandPoller(t, gh, clock, true, threeRepos...)
		for range 10 {
			p.Runs("o/b")
		}
		waitCond(t, func() bool {
			st, _ := p.Sync("o/b")
			return st.SyncedAt != nil && !st.Syncing
		})
		time.Sleep(50 * time.Millisecond)
		if gh.lists("o/b") != 1 || gh.lists("o/a") != 0 {
			t.Fatalf("lists b=%d a=%d", gh.lists("o/b"), gh.lists("o/a"))
		}
	})
}

func TestOnDemandWarmStartKeepsTheStoredSyncTime(t *testing.T) {
	cache := &memCache{}
	src := newFakeSource()
	src.setList(mkRun(1, model.StatusCompleted, 1))
	clock := newFakeClock()
	mk := func() *Poller {
		p := New(Options{Repos: []string{repo}, Source: src, Cache: cache, OnDemand: func(string) bool { return true }})
		p.v = fakeViewer{}
		p.now = clock.Now
		return p
	}
	first := mk()
	startPoller(t, first)
	first.Refresh(context.Background(), repo)
	want, _ := first.Sync(repo)
	again := mk()
	got, _ := again.Sync(repo)
	if got.SyncedAt == nil || !got.SyncedAt.Equal(*want.SyncedAt) || got.Stored != 1 || got.Syncing {
		t.Fatalf("warm start sync = %+v, want synced_at %v", got, want.SyncedAt)
	}
	if n := src.listN.Load(); n != 1 {
		t.Fatalf("list calls = %d, want 1 (the warm start must not list)", n)
	}
}

func TestBackgroundIdleHourCycleCountPerRepository(t *testing.T) {
	t.Parallel()
	hour := func(plain bool) int {
		p := New(Options{Repos: threeRepos, Source: newFakeSource(), Fast: 3 * time.Second, Slow: 15 * time.Second, IdleMax: 5 * time.Minute})
		cycles := 0
		for _, name := range threeRepos {
			r := p.repo(name)
			r.noProbe = plain
			for elapsed := time.Duration(0); elapsed < time.Hour; elapsed += p.nextWait(r, false) {
				cycles++
			}
		}
		return cycles
	}
	dormant, plain := hour(false), hour(true)
	if dormant == 0 || plain <= dormant {
		t.Fatalf("background cycles per idle hour: dormant %d, plain %d", dormant, plain)
	}
	t.Logf("background, 3 repositories, one idle hour: %d list cycles when dormant, %d when not; on-demand: 0", dormant, plain)
}

func TestAFailedFirstSyncDoesNotLeaveTheRepositorySyncingForever(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.listErr = context.DeadlineExceeded
		p := New(Options{Repos: []string{repo}, Source: src, OnDemand: func(string) bool { return true }})
		startPoller(t, p)
		p.Runs(repo)
		waitCond(t, func() bool { return src.listN.Load() == 1 })
		waitCond(t, func() bool { s, _ := p.Sync(repo); return !s.Syncing })
		for range 5 {
			p.Runs(repo)
		}
		time.Sleep(50 * time.Millisecond)
		if s, _ := p.Sync(repo); s.Syncing || src.listN.Load() != 1 {
			t.Fatalf("syncing=%v lists=%d, want one failed attempt and no skeleton", s.Syncing, src.listN.Load())
		}
	})
}
