package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

type teamLister struct {
	mu       sync.Mutex
	repos    map[string][]string
	calls    map[string]int
	followed []string
}

func newTeamLister(repos map[string][]string) *teamLister {
	return &teamLister{repos: repos, calls: map[string]int{}}
}

func (l *teamLister) list(token string) discover.ListFunc {
	return func(context.Context, int) ([]discover.Repo, bool, error) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.calls[token]++
		out := make([]discover.Repo, len(l.repos[token]))
		for i, r := range l.repos[token] {
			out[i] = discover.Repo{Name: r}
		}
		return out, false, nil
	}
}

func (l *teamLister) follow(repo string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.followed = append(l.followed, repo)
	return true
}

func (l *teamLister) deps() *TeamDiscovery {
	return &TeamDiscovery{Finder: discover.New(discover.Options{Max: 10, TTL: time.Hour}), List: l.list, Follow: l.follow}
}

func newDiscoverServer(t *testing.T, f *authFixture, l *teamLister, repos ...string) *Server {
	t.Helper()
	deps := Deps{Hub: newFakeHub(), UI: testUI, Now: func() time.Time { return f.now }, Discover: l.deps()}
	return New(deps, Options{Mode: ModeServer, Auth: f.auth, Repos: repos, SecureCookies: true})
}

func configRepos(t *testing.T, h http.Handler, c *http.Cookie) ([]string, string) {
	t.Helper()
	rec := do(h, http.MethodGet, "/api/config", func(r *http.Request) { r.AddCookie(c) })
	var doc struct {
		Repos     []string `json:"repos"`
		Discovery string   `json:"discovery"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	sort.Strings(doc.Repos)
	return doc.Repos, doc.Discovery
}

func TestTeamDiscoveryShowsOnlyRepositoriesTheUserCanRead(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	l := newTeamLister(map[string][]string{"tok-alice": {"o/mine", "o/shared", "o/hidden", "other/outside"}})
	s := newDiscoverServer(t, f, l, "o/*", "o/pinned")
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/mine"] = true
	f.readable["tok-alice|o/shared"] = true
	got, mode := configRepos(t, h, c)
	if want := []string{"o/mine", "o/shared"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("repos = %v, want %v", got, want)
	}
	if mode != discoveryGitHub {
		t.Fatalf("discovery = %q", mode)
	}
	sort.Strings(l.followed)
	if want := []string{"o/hidden", "o/mine", "o/shared"}; !reflect.DeepEqual(l.followed, want) {
		t.Fatalf("followed = %v, want %v", l.followed, want)
	}
}

func TestTeamDiscoveryCacheIsKeyedPerViewer(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	l := newTeamLister(map[string][]string{"tok-alice": {"o/a"}, "tok-bob": {"o/b"}})
	s := newDiscoverServer(t, f, l, "o/*")
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	alice := auth.NewSession("alice", "tok-alice", "", true)
	bob := auth.NewSession("Bob", "tok-bob", "", true)
	for range 3 {
		if got := s.discoveredFor(req, alice, ""); !reflect.DeepEqual(got, []string{"o/a"}) {
			t.Fatalf("alice = %v", got)
		}
		if got := s.discoveredFor(req, bob, ""); !reflect.DeepEqual(got, []string{"o/b"}) {
			t.Fatalf("bob = %v", got)
		}
	}
	if l.calls["tok-alice"] != 1 || l.calls["tok-bob"] != 1 {
		t.Fatalf("list calls = %v", l.calls)
	}
}

func TestTeamDiscoveryFallsBackToRBACWithoutAGitHubToken(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	l := newTeamLister(map[string][]string{"": {"o/leak"}})
	s := newDiscoverServer(t, f, l, "o/*")
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	oidc := auth.NewSession("carol", "", "sub-1", false)
	if got := s.discoveryMode(oidc); got != discoveryRBACOnly {
		t.Fatalf("mode = %q", got)
	}
	if got := s.discoveredFor(req, oidc, ""); len(got) != 0 {
		t.Fatalf("discovered = %v", got)
	}
	if len(l.calls) != 0 || len(l.followed) != 0 {
		t.Fatalf("calls = %v followed = %v", l.calls, l.followed)
	}
	plain := New(Deps{Hub: newFakeHub(), UI: testUI}, Options{Mode: ModeServer, Auth: f.auth, Repos: []string{"o/*"}})
	if got := plain.discoveryMode(auth.NewSession("", "tok-x", "", false)); got != discoveryOff {
		t.Fatalf("mode without discovery = %q", got)
	}
}

func TestTeamDiscoveryRepositoryOutsideTheViewerSetIsNotFound(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	l := newTeamLister(map[string][]string{"tok-alice": {"o/mine", "o/secret"}})
	s := newDiscoverServer(t, f, l, "o/*")
	h := s.Handler()
	c := login(t, f, h)
	f.readable["tok-alice|o/mine"] = true
	get := func(target string) int {
		return do(h, http.MethodGet, target, func(r *http.Request) { r.AddCookie(c) }).Code
	}
	if got := get("/api/runs?repo=o/mine"); got != http.StatusOK {
		t.Fatalf("own repo = %d", got)
	}
	for _, target := range []string{"/api/runs?repo=o/secret", "/api/prs?repo=o/secret", "/api/runs?repo=other/x"} {
		if got := get(target); got != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", target, got)
		}
	}
	rec := do(h, http.MethodGet, "/api/overview", func(r *http.Request) { r.AddCookie(c) })
	var ov struct {
		Repos []struct {
			Repo string `json:"repo"`
		} `json:"repos"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if len(ov.Repos) != 1 || ov.Repos[0].Repo != "o/mine" {
		t.Fatalf("overview = %s", rec.Body.String())
	}
}

func TestParseConfigDiscover(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(validConfig))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Discover.On() || c.Discover.budget() != defaultAPIBudget {
		t.Fatalf("defaults = %+v", c.Discover)
	}
	off := strings.Replace(validConfig, `"session_key_env"`, `"discover": {"enabled": false, "orgs": ["acme"], "max_repos": 50, "api_budget": 0}, "session_key_env"`, 1)
	c, err = ParseConfig(strings.NewReader(off))
	if err != nil {
		t.Fatal(err)
	}
	if c.Discover.On() || c.Discover.MaxRepos != 50 || c.Discover.budget() != 0 {
		t.Fatalf("explicit = %+v", c.Discover)
	}
	bad := strings.Replace(validConfig, `"session_key_env"`, `"discover": {"max_repos": 9999}, "session_key_env"`, 1)
	if _, err := ParseConfig(strings.NewReader(bad)); err == nil {
		t.Fatal("max_repos above the follow cap accepted")
	}
}

func TestTeamDiscoverySweepsReposNoViewerSeesAnyMore(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_000_000, 0)
	var removed []string
	fl := newFleet(newFakeHub(), []string{"acme/pinned"}, func(string) pollerHub { return &intervalPoller{fakeHub: newFakeHub()} })
	d := &TeamDiscovery{
		Follow: fl.Add,
		Unfollow: func(r string) bool {
			removed = append(removed, r)
			return fl.Remove(r)
		},
		Now: func() time.Time { return now },
	}
	d.note("acme/pinned", fl.Add("acme/pinned"))
	d.note("acme/a", fl.Add("acme/a"))
	now = now.Add(teamGrace - time.Minute)
	d.Sweep()
	if len(removed) != 0 {
		t.Fatalf("removed %v before the grace period", removed)
	}
	d.note("acme/a", fl.Add("acme/a"))
	now = now.Add(teamGrace)
	d.Sweep()
	if len(removed) != 0 {
		t.Fatalf("removed %v although a viewer saw the repo inside the grace period", removed)
	}
	now = now.Add(teamGrace + teamSweepEvery)
	d.Sweep()
	if !reflect.DeepEqual(removed, []string{"acme/a"}) {
		t.Fatalf("removed %v, want only the discovered repo", removed)
	}
	if got := fl.Repos(); len(got) != 0 {
		t.Fatalf("still followed %v", got)
	}
}
