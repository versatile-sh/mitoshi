package live

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type tardySource struct {
	*probeSource
	takes time.Duration
	runs  map[string]int
}

func (s *tardySource) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	select {
	case <-time.After(s.takes):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if _, err := s.probeSource.ListRuns(ctx, repo, opt); err != nil {
		return nil, err
	}
	s.mu.Lock()
	n := s.runs[repo]
	s.mu.Unlock()
	rows := make([]model.Run, n)
	for i := range rows {
		rows[i] = completed(int64(i + 1))
		rows[i].Repo = repo
	}
	return rows, nil
}

func (s *tardySource) HasWorkflows(ctx context.Context, repo string) (bool, error) {
	time.Sleep(s.takes)
	_, _ = s.probeSource.HasWorkflows(ctx, repo)
	return !strings.HasSuffix(repo, "/none"), nil
}

type firstVisit struct {
	*Poller
	src *tardySource
}

func visitFirst(t *testing.T, takes time.Duration, change func(*Options), repos ...string) firstVisit {
	t.Helper()
	src := &tardySource{probeSource: newProbeSource(), takes: takes, runs: map[string]int{}}
	for _, r := range repos {
		if !strings.HasSuffix(r, "/none") && !strings.HasSuffix(r, "/empty") {
			src.runs[r] = 3
		}
	}
	opt := Options{Repos: repos, Source: src, OnDemand: func(string) bool { return true }}
	if change != nil {
		change(&opt)
	}
	p := New(opt)
	startPoller(t, p)
	synctest.Wait()
	return firstVisit{p, src}
}

func (v firstVisit) awaits(ctx context.Context, repos ...string) time.Duration {
	from := time.Now()
	v.AwaitRuns(ctx, repos)
	return time.Since(from)
}

func TestTheFirstListOfARepositoryIsWaitedForOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		v := visitFirst(t, 700*time.Millisecond, nil, "o/a")
		if why, again := v.Unread("o/a"); why != model.UnreadPending || again.Sub(time.Now()) != time.Second {
			t.Fatalf("before anybody asked: %q, again in %s", why, time.Until(again))
		}
		if took := v.awaits(github.WithStale(t.Context()), "o/a"); took != 700*time.Millisecond || len(v.Runs("o/a")) != 3 {
			t.Fatalf("answered after %s with %d runs", took, len(v.Runs("o/a")))
		}
		if why, _ := v.Unread("o/a"); why != "" {
			t.Fatalf("a list that was read is %s", why)
		}
		if took := v.awaits(github.WithAsk(t.Context()), "o/a"); took != 0 {
			t.Fatalf("the second answer waits %s", took)
		}
		if v.src.listN.Load() != 1 || v.src.workflows.Load() != 0 {
			t.Fatalf("%d lists and %d questions about workflows for a list that shows them", v.src.listN.Load(), v.src.workflows.Load())
		}
	})
}

func TestAFirstListIsWaitedForNoLongerThanTheAnswerMay(t *testing.T) {
	t.Parallel()
	held := github.WithHeld(t.Context())
	early, end := ahead.Bind(github.WithHeld(t.Context()))
	defer end()
	for name, one := range map[string]struct {
		ctx  func(ctx context.Context) context.Context
		want time.Duration
	}{
		"a page":              {github.WithStale, firstPatience},
		"no mode":             {func(ctx context.Context) context.Context { return ctx }, firstPatience},
		"fresh":               {github.WithAsk, 4 * time.Second},
		"what is held":        {func(context.Context) context.Context { return held }, 0},
		"a read ahead":        {func(context.Context) context.Context { return early }, 0},
		"a request that ends": {func(ctx context.Context) context.Context { return github.WithAsk(shortly(t, ctx, 2*time.Second)) }, 2 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				v := visitFirst(t, 4*time.Second, nil, "o/a")
				if took := v.awaits(one.ctx(t.Context()), "o/a"); took != one.want {
					t.Fatalf("answered after %s, want %s", took, one.want)
				}
				if why, _ := v.Unread("o/a"); (why == "") != (one.want == 4*time.Second) {
					t.Fatalf("after %s the list is %q", one.want, why)
				}
			})
		})
	}
}

func TestALateReaderDoesNotWaitForAListThatTakesLong(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		v := visitFirst(t, 4*time.Second, nil, "o/a", "o/b")
		v.Runs("o/a")
		for _, one := range []struct {
			later, waits time.Duration
			ctx          context.Context
			repos        []string
		}{
			{time.Second, firstPatience - time.Second, t.Context(), []string{"o/a"}},
			{0, 0, t.Context(), []string{"o/a"}},
			{500 * time.Millisecond, firstPatience, t.Context(), []string{"o/a", "o/b"}},
			{0, 500 * time.Millisecond, github.WithAsk(t.Context()), []string{"o/a"}},
		} {
			time.Sleep(one.later)
			if took := v.awaits(one.ctx, one.repos...); took != one.waits {
				t.Fatalf("%q answered after %s, want %s", one.repos, took, one.waits)
			}
		}
	})
}

func shortly(t *testing.T, ctx context.Context, d time.Duration) context.Context {
	ctx, cancel := context.WithTimeout(ctx, d)
	t.Cleanup(cancel)
	return ctx
}

func TestManyFirstListsAreWaitedForBesideEachOther(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var repos []string
		for i := range coldStarts + 1 {
			repos = append(repos, fmt.Sprintf("o/r%d", i))
		}
		v := visitFirst(t, 500*time.Millisecond, nil, repos...)
		if took := v.awaits(t.Context(), repos[:coldStarts]...); took != 500*time.Millisecond {
			t.Fatalf("%d lists of half a second took %s with as many places", coldStarts, took)
		}
		if took := v.awaits(t.Context(), repos...); took != 500*time.Millisecond {
			t.Fatalf("the one without a place came %s after the others", took)
		}
		for _, r := range repos {
			if len(v.Runs(r)) != 3 {
				t.Fatalf("%s has %d runs", r, len(v.Runs(r)))
			}
		}
	})
}

func TestARepositoryWithoutRunsIsWaitedForOnlyOnce(t *testing.T) {
	t.Parallel()
	for _, r := range []string{"o/empty", "o/none"} {
		t.Run(r, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				cache := &memCache{m: map[string]model.CacheEntry{}}
				keeps := func(o *Options) { o.Cache = cache }
				v := visitFirst(t, 300*time.Millisecond, keeps, r)
				if took := v.awaits(t.Context(), r); took != 300*time.Millisecond {
					t.Fatalf("the first answer took %s", took)
				}
				time.Sleep(time.Minute)
				again := visitFirst(t, 300*time.Millisecond, keeps, r)
				for name, p := range map[string]firstVisit{"the same process": v, "after a restart": again} {
					if why, _ := p.Unread(r); why != "" || p.awaits(t.Context(), r) != 0 {
						t.Errorf("%s: %q, and it is waited for again", name, why)
					}
				}
			})
		})
	}
}

func TestARepositoryWithoutWorkflowsIsAskedForThemAgainAfterSixHours(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		v := visitFirst(t, 100*time.Millisecond, nil, "o/none")
		v.List(t.Context(), "o/none")
		time.Sleep(time.Minute)
		for range 20 {
			v.List(t.Context(), "o/none")
			time.Sleep(time.Minute)
		}
		if v.src.listN.Load() != 1 || v.src.workflows.Load() != 1 {
			t.Fatalf("%d lists and %d questions about workflows in 20 minutes", v.src.listN.Load(), v.src.workflows.Load())
		}
		time.Sleep(actionsRecheck)
		v.List(t.Context(), "o/none")
		time.Sleep(time.Minute)
		if v.src.listN.Load() != 1 || v.src.workflows.Load() != 2 {
			t.Fatalf("%d lists and %d questions about workflows after six hours", v.src.listN.Load(), v.src.workflows.Load())
		}
	})
}

func TestAFirstListThatFailsSaysWhenToAskAgain(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		err   error
		why   string
		again bool
	}{
		"refused":           {&github.APIError{Status: http.StatusNotFound, Message: "Not Found"}, model.UnreadRefused, false},
		"broken":            {&github.APIError{Status: http.StatusBadGateway, Message: "Bad Gateway"}, model.UnreadRefused, true},
		"no answer":         {context.DeadlineExceeded, model.UnreadRefused, true},
		"over GitHub's end": {&github.RateLimitError{}, model.UnreadPaused, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				v := visitFirst(t, 200*time.Millisecond, nil, "o/a")
				v.src.listErr = one.err
				if took := v.awaits(github.WithAsk(t.Context()), "o/a"); took != 200*time.Millisecond {
					t.Fatalf("answered after %s, not when the listing ended", took)
				}
				why, again := v.Unread("o/a")
				if why != one.why || again.After(time.Now()) != one.again {
					t.Fatalf("the list is %q, again in %s", why, time.Until(again))
				}
				if took := v.awaits(t.Context(), "o/a"); took != 0 {
					t.Fatalf("an answer right after the failure waits %s", took)
				}
				if s, _ := v.Sync("o/a"); s.Syncing || (one.why == model.UnreadPaused) != (s.Stale == "rate_limit" && s.PausedUntil != nil) {
					t.Fatalf("sync = %+v", s)
				}
				v.src.mu.Lock()
				v.src.listErr = nil
				v.src.mu.Unlock()
				time.Sleep(cmp.Or(max(time.Until(again), 0), v.opt.MinGap))
				if took := v.awaits(t.Context(), "o/a"); took != 200*time.Millisecond || len(v.Runs("o/a")) != 3 {
					t.Fatalf("the next try took %s and gave %d runs", took, len(v.Runs("o/a")))
				}
			})
		})
	}
}

func TestTheFirstListOfAServerThatPollsIsWaitedForToo(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		v := visitFirst(t, 600*time.Millisecond, func(o *Options) { o.OnDemand, o.Slow = nil, time.Minute }, "o/a", "o/none")
		if took := v.awaits(t.Context(), "o/a", "o/none"); took != 1200*time.Millisecond || len(v.Runs("o/a")) != 3 {
			t.Fatalf("answered after %s with %d runs", took, len(v.Runs("o/a")))
		}
		if why, _ := v.Unread("o/none"); why != "" || v.src.listN.Load() != 1 {
			t.Fatalf("a repository without workflows is %q, %d lists", why, v.src.listN.Load())
		}
	})
}

func TestNobodyWaitsForAPollerThatStopped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		v := visitFirst(t, time.Hour, nil, "o/a", "o/b")
		idle := New(Options{Repos: []string{"o/a"}, Source: v.src, OnDemand: func(string) bool { return true }})
		if took := (firstVisit{idle, v.src}).awaits(github.WithAsk(t.Context()), "o/a"); took != 0 {
			t.Fatalf("a poller that does not run is waited for %s", took)
		}
		done := make(chan time.Duration, 1)
		go func() { done <- v.awaits(github.WithAsk(t.Context()), "o/a") }()
		time.Sleep(time.Second)
		v.Unfollow("o/a")
		if took := <-done; took != time.Second {
			t.Fatalf("the wait for a repository that nobody follows any more went on for %s", took)
		}
	})
}

func TestAFreshReadOfAKnownListWaitsUntilGitHubWasAsked(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*Options){
		"on demand": nil,
		"polling":   func(o *Options) { o.OnDemand, o.Slow, o.Fast = nil, time.Hour, time.Hour },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				v := visitFirst(t, 700*time.Millisecond, change, "o/a")
				v.awaits(github.WithAsk(t.Context()), "o/a")
				time.Sleep(time.Minute)
				v.src.mu.Lock()
				v.src.runs["o/a"] = 5
				v.src.mu.Unlock()
				if took := v.awaits(t.Context(), "o/a"); took != 0 || len(v.Runs("o/a")) != 3 {
					t.Fatalf("a plain read took %s and has %d runs", took, len(v.Runs("o/a")))
				}
				if took := v.awaits(github.WithAsk(t.Context()), "o/a"); took != 700*time.Millisecond || len(v.Runs("o/a")) != 5 {
					t.Fatalf("a fresh one took %s and has %d runs", took, len(v.Runs("o/a")))
				}
				if took := v.awaits(github.WithAsk(t.Context()), "o/a"); took != 0 || v.src.listN.Load() != 2 {
					t.Fatalf("the next one took %s, %d lists were asked for", took, v.src.listN.Load())
				}
			})
		})
	}
}

func TestAFreshReadDoesNotWaitForAGitHubThatMayNotBeAsked(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var held atomic.Pointer[github.Pace]
		pace := func() github.Pace { return *cmp.Or(held.Load(), &github.Pace{Stretch: 1}) }
		v := visitFirst(t, 700*time.Millisecond, func(o *Options) { o.Budget = pacerFunc(pace) }, "o/a", "o/b")
		v.awaits(t.Context(), "o/a")
		time.Sleep(time.Minute)
		until := time.Now().Add(20 * time.Minute)
		held.Store(&github.Pace{Paused: true, Exhausted: true, Until: until})
		if took := v.awaits(github.WithAsk(t.Context()), "o/a"); took != 0 || len(v.Runs("o/a")) != 3 {
			t.Fatalf("the known list took %s and has %d runs", took, len(v.Runs("o/a")))
		}
		if why, _ := v.Unread("o/a"); why != "" {
			t.Fatalf("the known list is %q", why)
		}
		v.awaits(t.Context(), "o/b")
		if why, again := v.Unread("o/b"); why != model.UnreadPaused || !again.Equal(until) {
			t.Fatalf("the other one is %q until %s, want %s", why, again, until)
		}
	})
}
