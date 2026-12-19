package server

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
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
		gf, gs := budgetIntervals(c.n, c.hour, fast, slow)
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
	f := newFleet(newFakeHub(), nil, func(repo string) pollerHub {
		p := &intervalPoller{fakeHub: newFakeHub()}
		made[repo] = p
		return p
	})
	f.SetIntervals(3*time.Second, 15*time.Second)
	f.setBudget(3000)
	f.Add("local/a")
	for i := range 100 {
		f.Add("o/r" + strings.Repeat("x", i%3) + string(rune('a'+i%26)) + string(rune('a'+i/26)))
	}
	if fast, slow := made["local/a"].got(); fast != 3*time.Second || slow != 15*time.Second {
		t.Fatalf("local repo intervals = %v/%v, want the base", fast, slow)
	}
	remote := 0
	for repo, p := range made {
		if isLocalRepo(repo) {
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

func newTestDiscovery(visible *[]discover.Repo, pins []string, max int, fl *fleet) (*discovery, *allowSet) {
	al := &allowSet{set: map[string]bool{}}
	d := &discovery{
		finder: discover.New(discover.Options{Max: max, TTL: time.Nanosecond}),
		list: func(context.Context, int) ([]discover.Repo, bool, error) {
			return append([]discover.Repo(nil), *visible...), false, nil
		},
		key: "k", pins: func() []string { return pins },
		add: fl.Add, remove: fl.Remove, admit: al.add, revoke: al.remove,
		log: slog.New(slog.NewTextHandler(io.Discard, nil)), max: max,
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
	fl := newFleet(newFakeHub(), []string{"acme/pinned"}, func(string) pollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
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
	fl := newFleet(newFakeHub(), []string{"z/pin"}, func(string) pollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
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
	fl := newFleet(newFakeHub(), nil, func(string) pollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	visible := []discover.Repo{{Name: "o/1"}}
	d, _ := newTestDiscovery(&visible, nil, 5, fl)
	d.pass(context.Background())
	d.finder = discover.New(discover.Options{Max: 5})
	d.list = func(context.Context, int) ([]discover.Repo, bool, error) { return nil, false, context.DeadlineExceeded }
	d.pass(context.Background())
	if got := fl.Repos(); !reflect.DeepEqual(got, []string{"o/1"}) {
		t.Fatalf("a failed listing must not unfollow: %v", got)
	}
}
