package fleet

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

func TestBudgetIntervals(t *testing.T) {
	t.Parallel()
	fast, slow := 3*time.Second, 15*time.Second
	cases := []struct {
		name       string
		n, hour    int
		fast, slow time.Duration
	}{
		{"none discovered", 0, 3000, fast, slow},
		{"no budget", 100, 0, fast, slow},
		{"within budget", 10, 3000, fast, slow},
		{"hundred repos", 100, 3000, 12 * time.Second, 2 * time.Minute},
		{"two hundred repos", 200, 3000, 24 * time.Second, 4 * time.Minute},
	}
	for _, c := range cases {
		gf, gs := BudgetIntervals(c.n, c.hour, fast, slow)
		if gf != c.fast || gs != c.slow {
			t.Errorf("%s: got %v/%v, want %v/%v", c.name, gf, gs, c.fast, c.slow)
		}
	}
}

type intervalPoller struct {
	*fakeHub
	mu         sync.Mutex
	fast, slow time.Duration
}

func (p *intervalPoller) Run(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

func (p *intervalPoller) SetIntervals(fast, slow time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fast, p.slow = fast, slow
}

func (p *intervalPoller) got() (time.Duration, time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fast, p.slow
}

func TestFleetBudgetStretchesOnlyGitHubRepos(t *testing.T) {
	t.Parallel()
	made := map[string]*intervalPoller{}
	f := New(newFakeHub(), nil, func(repo string) PollerHub {
		p := &intervalPoller{fakeHub: newFakeHub()}
		made[repo] = p
		return p
	})
	f.SetIntervals(3*time.Second, 15*time.Second)
	f.SetBudget(3000)
	f.Add("local/a")
	for i := range 100 {
		f.Add("o/r" + strings.Repeat("x", i%3) + string(rune('a'+i%26)) + string(rune('a'+i/26)))
	}
	if fast, slow := made["local/a"].got(); fast != 3*time.Second || slow != 15*time.Second {
		t.Fatalf("local repo intervals = %v/%v, want the base", fast, slow)
	}
	remote := 0
	for repo, p := range made {
		if sources.IsLocalRepo(repo) {
			continue
		}
		remote++
		if fast, slow := p.got(); fast != 12*time.Second || slow != 2*time.Minute {
			t.Fatalf("%s intervals = %v/%v", repo, fast, slow)
		}
	}
	if remote != 100 {
		t.Fatalf("followed %d remote repos, want 100", remote)
	}
}

func newTestDiscovery(visible *[]discover.Repo, pins []string, max int, fl *Fleet) (*LocalDiscovery, *allowSet) {
	al := &allowSet{set: map[string]bool{}}
	d := &LocalDiscovery{
		Finder: discover.New(discover.Options{Max: max, TTL: time.Nanosecond}),
		List: func(context.Context, int) ([]discover.Repo, bool, error) {
			return append([]discover.Repo(nil), *visible...), false, nil
		},
		Key: "k", Pins: func() []string { return pins },
		Add: fl.Add, Remove: fl.Remove, Admit: al.add, Revoke: al.remove,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Max: max,
	}
	return d, al
}

type allowSet struct {
	mu  sync.Mutex
	set map[string]bool
}

func (a *allowSet) add(r string)    { a.mu.Lock(); a.set[r] = true; a.mu.Unlock() }
func (a *allowSet) remove(r string) { a.mu.Lock(); delete(a.set, r); a.mu.Unlock() }

func TestDiscoveryFollowsVisibleReposAndDropsLostOnes(t *testing.T) {
	t.Parallel()
	fl := New(newFakeHub(), []string{"acme/pinned"}, func(string) PollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	visible := []discover.Repo{{Name: "acme/pinned"}, {Name: "acme/a"}, {Name: "acme/b"}, {Name: "acme/gone", Archived: true}}
	d, allowed := newTestDiscovery(&visible, []string{"acme/pinned"}, 10, fl)
	d.pass(context.Background())
	got := fl.Repos()
	sort.Strings(got)
	if want := []string{"acme/a", "acme/b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("followed %v, want %v (pins stay with the base poller, archived are skipped)", got, want)
	}
	if !allowed.set["acme/a"] || !allowed.set["acme/b"] {
		t.Fatalf("discovered repos must be readable: %v", allowed.set)
	}
	visible = []discover.Repo{{Name: "acme/b"}}
	time.Sleep(time.Millisecond)
	d.pass(context.Background())
	if got := fl.Repos(); !reflect.DeepEqual(got, []string{"acme/b"}) {
		t.Fatalf("after losing access followed %v, want only acme/b", got)
	}
	if allowed.set["acme/a"] {
		t.Fatal("a repo the viewer lost must stop being readable")
	}
}

func TestDiscoveryCapKeepsPinsAndMostRecent(t *testing.T) {
	t.Parallel()
	fl := New(newFakeHub(), []string{"z/pin"}, func(string) PollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	visible := []discover.Repo{{Name: "o/1"}, {Name: "o/2"}, {Name: "o/3"}}
	d, _ := newTestDiscovery(&visible, []string{"z/pin"}, 2, fl)
	d.pass(context.Background())
	got := fl.Repos()
	sort.Strings(got)
	if want := []string{"o/1", "o/2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("followed %v, want the two most recent", got)
	}
	if !d.capped {
		t.Fatal("the cap must be reported")
	}
}

func TestDiscoveryKeepsFollowedReposWhenListingFails(t *testing.T) {
	t.Parallel()
	fl := New(newFakeHub(), nil, func(string) PollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	visible := []discover.Repo{{Name: "o/1"}}
	d, _ := newTestDiscovery(&visible, nil, 5, fl)
	d.pass(context.Background())
	d.Finder = discover.New(discover.Options{Max: 5})
	d.List = func(context.Context, int) ([]discover.Repo, bool, error) { return nil, false, context.DeadlineExceeded }
	d.pass(context.Background())
	if got := fl.Repos(); !reflect.DeepEqual(got, []string{"o/1"}) {
		t.Fatalf("a failed listing must not unfollow: %v", got)
	}
}

func TestRescopeDropsTheOtherOwnersAndKickRunsAPass(t *testing.T) {
	t.Parallel()
	fl := New(newFakeHub(), nil, func(string) PollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	visible := []discover.Repo{{Name: "acme/a"}, {Name: "ana/dots"}}
	d, allowed := newTestDiscovery(&visible, nil, 10, fl)
	d.pass(context.Background())
	if !allowed.set["acme/a"] || !allowed.set["ana/dots"] {
		t.Fatalf("allowed = %v", allowed.set)
	}
	d.Finder.SetOrgs([]string{"acme"})
	d.pass(context.Background())
	if !allowed.set["acme/a"] || allowed.set["ana/dots"] {
		t.Fatalf("allowed after scope = %v", allowed.set)
	}
	d.Kick()
	d.Kick()
	if len(d.wakeCh()) != 1 {
		t.Fatalf("kicks must coalesce, got %d", len(d.wakeCh()))
	}
}

func TestTeamRescopeUnfollowsOutOfScopeAtOnce(t *testing.T) {
	t.Parallel()
	var gone []string
	d := &TeamDiscovery{Finder: discover.New(discover.Options{}), Unfollow: func(r string) bool { gone = append(gone, r); return true }}
	d.note("acme/a", true)
	d.note("ana/dots", true)
	d.Finder.SetOrgs([]string{"acme"})
	d.Rescope()
	if !reflect.DeepEqual(gone, []string{"ana/dots"}) {
		t.Fatalf("unfollowed = %v", gone)
	}
}

func TestOnDemandDiscoveryListsOnceAtStartAndAgainOnlyOnKick(t *testing.T) {
	t.Parallel()
	var lists atomic.Int32
	visible := []discover.Repo{}
	d, _ := newTestDiscovery(&visible, nil, 10, New(nil, nil, nil))
	inner := d.List
	d.List = func(ctx context.Context, n int) ([]discover.Repo, bool, error) {
		lists.Add(1)
		return inner(ctx, n)
	}
	d.OnDemand = true
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	waitLists(t, &lists, 1)
	time.Sleep(100 * time.Millisecond)
	if lists.Load() != 1 {
		t.Fatalf("lists = %d before any kick", lists.Load())
	}
	d.Kick()
	waitLists(t, &lists, 2)
}

func waitLists(t *testing.T, n *atomic.Int32, want int32) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); n.Load() != want; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("lists = %d, want %d", n.Load(), want)
		}
	}
}

func TestDiscoveryIsListingUntilItsFirstPassEnds(t *testing.T) {
	t.Parallel()
	fl := New(newFakeHub(), nil, func(string) PollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	answer := make(chan struct{})
	var none []discover.Repo
	d, _ := newTestDiscovery(&none, nil, 10, fl)
	d.OnDemand = true
	d.List = func(context.Context, int) ([]discover.Repo, bool, error) {
		<-answer
		return []discover.Repo{{Name: "o/a"}}, false, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	if !d.Listing() {
		t.Fatal("nothing was listed yet and discovery says it is over")
	}
	close(answer)
	deadline := time.Now().Add(2 * time.Second)
	for d.Listing() {
		if time.Now().After(deadline) {
			t.Fatal("discovery never said that its first pass ended")
		}
		time.Sleep(time.Millisecond)
	}
	if got := fl.Repos(); !reflect.DeepEqual(got, []string{"o/a"}) {
		t.Fatalf("followed %v when the listing ended, want o/a", got)
	}
	cancel()
	<-done
}
