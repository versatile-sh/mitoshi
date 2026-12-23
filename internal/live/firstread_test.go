package live

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type slowRuns struct {
	*fakeSource
	free    chan struct{}
	reading atomic.Int32
	most    atomic.Int32
	mu      sync.Mutex
	asked   []int64
	fail    func(id int64) error
}

func (s *slowRuns) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	n := s.reading.Add(1)
	defer s.reading.Add(-1)
	for m := s.most.Load(); n > m && !s.most.CompareAndSwap(m, n); m = s.most.Load() {
	}
	s.mu.Lock()
	s.asked = append(s.asked, id)
	s.mu.Unlock()
	if s.fail != nil {
		if err := s.fail(id); err != nil {
			return model.Run{}, err
		}
	}
	select {
	case <-s.free:
	case <-ctx.Done():
		return model.Run{}, ctx.Err()
	}
	return s.fakeSource.GetRun(ctx, repo, id, attempt)
}

func finishedRuns(n int) []model.Run {
	runs := make([]model.Run, n)
	for i := range runs {
		runs[i] = mkRun(int64(i+1), model.StatusCompleted, 2)
	}
	return runs
}

func listedOnly(runs []model.Run) []model.Run {
	out := slices.Clone(runs)
	for i := range out {
		out[i].Jobs = nil
	}
	return out
}

func newSlowRuns(runs int) *slowRuns {
	src := &slowRuns{fakeSource: newFakeSource(), free: make(chan struct{})}
	for _, r := range finishedRuns(runs) {
		src.setRun(r)
	}
	src.setList(listedOnly(finishedRuns(runs))...)
	return src
}

func TestEveryRepositoryIsListedBeforeTheJobsOfTheFirstOnesAreRead(t *testing.T) {
	t.Parallel()
	src := newSlowRuns(3)
	repos := make([]string, 3*coldStarts)
	for i := range repos {
		repos[i] = fmt.Sprintf("o/r%d", i)
	}
	p := New(Options{Repos: repos, Source: src, OnDemand: func(string) bool { return true }})
	p.v = fakeViewer{}
	startPoller(t, p)
	for _, name := range repos {
		p.Runs(name)
	}
	waitCond(t, func() bool {
		for _, name := range repos {
			if s, _ := p.Sync(name); s.SyncedAt == nil || s.Stored != 3 {
				return false
			}
		}
		return true
	})
	waitCond(t, func() bool { return src.most.Load() >= countReads })
	close(src.free)
	waitCond(t, func() bool {
		for _, name := range repos {
			if s, _ := p.Sync(name); s.Syncing {
				return false
			}
		}
		return true
	})
	if most := src.most.Load(); most != countReads {
		t.Fatalf("read the jobs of %d runs at once over all repositories, want %d", most, countReads)
	}
}

func TestTheJobsOfOneRepositoryAreReadAFewRunsAtATime(t *testing.T) {
	t.Parallel()
	src := newSlowRuns(enrichPerCycle + 4)
	p := New(Options{Repos: []string{repo}, Source: src})
	p.v = fakeViewer{}
	done := make(chan struct{})
	go func() {
		p.cycle(context.Background(), p.repo(repo), modeFull)
		close(done)
	}()
	waitCond(t, func() bool { return src.reading.Load() == countReads })
	close(src.free)
	<-done
	if n := src.getN.Load(); n != enrichPerCycle {
		t.Fatalf("read %d runs in one cycle, want %d", n, enrichPerCycle)
	}
	for i, row := range p.Runs(repo) {
		if i < enrichPerCycle && row.JobsTotal != 2 {
			t.Fatalf("row %d shows %d jobs, want 2", i, row.JobsTotal)
		}
	}
}

func TestARateLimitStopsReadingTheOtherRunsWithoutBlamingThem(t *testing.T) {
	t.Parallel()
	src := newSlowRuns(enrichPerCycle)
	reset := time.Now().Add(time.Hour)
	src.fail = func(id int64) error {
		if id == 1 {
			return limitErr{reset: reset}
		}
		return nil
	}
	p := New(Options{Repos: []string{repo}, Source: src})
	p.v = fakeViewer{}
	r := p.repo(repo)
	p.cycle(context.Background(), r, modeFull)
	src.mu.Lock()
	asked := len(src.asked)
	src.mu.Unlock()
	if asked > countReads {
		t.Fatalf("asked for %d runs after the rate limit, want at most the %d already under way", asked, countReads)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.until.Equal(reset) || r.lastErr != "" {
		t.Fatalf("until = %v lastErr = %q, want the reset of the limit and no failure", r.until, r.lastErr)
	}
	if len(r.counts) != 1 {
		t.Fatalf("%d runs were put aside, want only the refused one", len(r.counts))
	}
}

type pacerFunc func() github.Pace

func (f pacerFunc) Pace() github.Pace { return f() }

func TestAPausedBudgetStopsReadingTheJobsOfTheOtherRuns(t *testing.T) {
	t.Parallel()
	src := newSlowRuns(enrichPerCycle)
	close(src.free)
	var paused atomic.Bool
	src.fail = func(int64) error {
		paused.Store(true)
		return nil
	}
	p := New(Options{Repos: []string{repo}, Source: src, Budget: pacerFunc(func() github.Pace { return github.Pace{Stretch: 1, Paused: paused.Load()} })})
	p.v = fakeViewer{}
	p.cycle(context.Background(), p.repo(repo), modeFull)
	if n := src.getN.Load(); n < 1 || n > countReads {
		t.Fatalf("read the jobs of %d runs with a paused budget, want at most the %d already under way", n, countReads)
	}
}

func TestSyncNamesWhyTheLastListingFailedUntilOneWorks(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	p := New(Options{Repos: []string{repo}, Source: src})
	r := p.repo(repo)
	const page = "https://github.com/orgs/acme/sso"
	for _, tc := range []struct {
		name string
		err  error
		want model.RepoSync
	}{
		{"a repository GitHub does not show", &github.APIError{Status: http.StatusNotFound}, model.RepoSync{Problem: "http_404"}},
		{"a rate limit, which the budget tells of", limitErr{reset: time.Now().Add(-time.Second)}, model.RepoSync{Problem: "http_404"}},
		{"a single sign-on", &github.APIError{Status: http.StatusForbidden, SSO: true, AllowPage: page}, model.RepoSync{Problem: "sso_required", AllowURL: page}},
		{"an organization that allows only some addresses", &github.APIError{Status: http.StatusForbidden, Message: "not from here"}, model.RepoSync{Problem: "http_403", Words: "not from here"}},
		{"a listing that worked", nil, model.RepoSync{}},
		{"a network that does not answer", errors.New("dial tcp: no route"), model.RepoSync{Problem: "unreachable"}},
	} {
		src.setListErr(tc.err)
		p.refreshList(context.Background(), r, func() {})
		got, _ := p.Sync(repo)
		if said := (model.RepoSync{Problem: got.Problem, AllowURL: got.AllowURL, Words: got.Words}); said != tc.want {
			t.Fatalf("after %s it says %+v, want %+v", tc.name, said, tc.want)
		}
	}
}
