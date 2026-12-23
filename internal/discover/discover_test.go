package discover

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func lister(byViewer map[string][]Repo, calls *int) func(string) ListFunc {
	return func(viewer string) ListFunc {
		return func(context.Context, int) ([]Repo, bool, error) {
			*calls++
			return byViewer[viewer], false, nil
		}
	}
}

func TestFindFiltersPerViewer(t *testing.T) {
	t.Parallel()
	var calls int
	mk := lister(map[string][]Repo{
		"ana": {{Name: "acme/api"}, {Name: "acme/old", Archived: true}, {Name: "ana/dots"}},
		"bob": {{Name: "acme/web"}, {Name: "acme/off", Disabled: true}},
	}, &calls)
	f := New(Options{})
	ana, err := f.Find(context.Background(), "ana", nil, mk("ana"))
	if err != nil {
		t.Fatal(err)
	}
	bob, _ := f.Find(context.Background(), "bob", nil, mk("bob"))
	if want := []string{"acme/api", "ana/dots"}; !reflect.DeepEqual(ana.Repos, want) {
		t.Fatalf("ana = %v, want %v", ana.Repos, want)
	}
	if want := []string{"acme/web"}; !reflect.DeepEqual(bob.Repos, want) {
		t.Fatalf("bob = %v, want %v", bob.Repos, want)
	}
}

func TestFindScopesToOrgs(t *testing.T) {
	t.Parallel()
	var calls int
	mk := lister(map[string][]Repo{"a": {{Name: "Acme/api"}, {Name: "ana/dots"}, {Name: "beta/x"}}}, &calls)
	f := New(Options{Orgs: []string{"acme", "BETA"}})
	res, _ := f.Find(context.Background(), "a", nil, mk("a"))
	if want := []string{"Acme/api", "beta/x"}; !reflect.DeepEqual(res.Repos, want) {
		t.Fatalf("got %v, want %v", res.Repos, want)
	}
}

func TestFindCapsDiscoveredButNeverPins(t *testing.T) {
	t.Parallel()
	var calls int
	mk := lister(map[string][]Repo{"a": {{Name: "o/1"}, {Name: "o/2"}, {Name: "o/3"}, {Name: "o/4"}}}, &calls)
	f := New(Options{Max: 2})
	res, _ := f.Find(context.Background(), "a", []string{"Pin/one", "O/2", "pin/two"}, mk("a"))
	want := []string{"Pin/one", "O/2", "pin/two", "o/1", "o/3"}
	if !reflect.DeepEqual(res.Repos, want) {
		t.Fatalf("got %v, want %v", res.Repos, want)
	}
	if !res.Capped || res.Found != 3 || res.Over != 1 {
		t.Fatalf("capped=%v found=%d over=%d, want true, 3 and 1", res.Capped, res.Found, res.Over)
	}
}

func TestFindNamesTheRepositoryPushedToLast(t *testing.T) {
	t.Parallel()
	at := time.Unix(1700000000, 0)
	list := func(context.Context, int) ([]Repo, bool, error) {
		return []Repo{
			{Name: "old/archive", PushedAt: at.Add(9 * time.Hour), Archived: true},
			{Name: "ana/notes", PushedAt: at},
			{Name: "acme/web", PushedAt: at.Add(2 * time.Hour)},
			{Name: "beta/api", PushedAt: at.Add(3 * time.Hour)},
			{Name: "zed/quiet"},
		}, false, nil
	}
	for name, c := range map[string]struct {
		orgs, pins []string
		want       string
	}{
		"of all":                             {nil, nil, "beta/api"},
		"among the owners that are followed": {[]string{"acme", "ana"}, nil, "acme/web"},
		"a pin counts as well":               {[]string{"acme"}, []string{"Beta/API"}, "beta/api"},
		"without a push there is none":       {[]string{"zed"}, nil, ""},
	} {
		if res, _ := New(Options{Orgs: c.orgs}).Find(t.Context(), "a", c.pins, list); res.Newest != c.want {
			t.Errorf("%s: %q, want %q", name, res.Newest, c.want)
		}
	}
}

func TestFindReportsCapWhenListerStoppedEarly(t *testing.T) {
	t.Parallel()
	f := New(Options{Max: 1})
	res, _ := f.Find(context.Background(), "a", nil, func(context.Context, int) ([]Repo, bool, error) {
		return []Repo{{Name: "o/1"}}, true, nil
	})
	if !res.Capped {
		t.Fatal("a list cut short by the limit must report the cap")
	}
}

func TestFindPaginationLimitIsRequested(t *testing.T) {
	t.Parallel()
	var got int
	f := New(Options{Max: 10})
	_, _ = f.Find(context.Background(), "a", []string{"p/1", "p/2"}, func(_ context.Context, limit int) ([]Repo, bool, error) {
		got = limit
		return nil, false, nil
	})
	if got != 22 {
		t.Fatalf("limit = %d, want 22", got)
	}
}

func TestFindCachesPerViewerUntilTTL(t *testing.T) {
	t.Parallel()
	var calls int
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	mk := lister(map[string][]Repo{"a": {{Name: "o/1"}}, "b": {{Name: "o/2"}}}, &calls)
	f := New(Options{TTL: time.Minute, Now: func() time.Time { return now }})
	for range 3 {
		_, _ = f.Find(context.Background(), "a", nil, mk("a"))
	}
	_, _ = f.Find(context.Background(), "b", nil, mk("b"))
	if calls != 2 {
		t.Fatalf("calls = %d, want one per viewer", calls)
	}
	now = now.Add(2 * time.Minute)
	_, _ = f.Find(context.Background(), "a", nil, mk("a"))
	if calls != 3 {
		t.Fatalf("calls = %d, want a refresh after the TTL", calls)
	}
}

func TestAnExpiredListIsAskedForAgainAndStaysWhenThatFails(t *testing.T) {
	t.Parallel()
	f := New(Options{})
	names, down := []string{"o/a"}, error(nil)
	list := func(context.Context, int) ([]Repo, bool, error) {
		out := make([]Repo, len(names))
		for i, name := range names {
			out[i] = Repo{Name: name}
		}
		return out, false, down
	}
	find := func() []string {
		res, _ := f.Find(t.Context(), "me", nil, list)
		return res.Repos
	}
	f.Expire("me")
	find()
	names = []string{"o/a", "acme/web"}
	if got := find(); len(got) != 1 {
		t.Fatalf("a new list was read before the old one expired: %v", got)
	}
	f.Expire("me")
	if got := find(); len(got) != 2 {
		t.Fatalf("after it expired the list is %v", got)
	}
	f.Expire("me")
	down = errors.New("no route")
	if got := find(); len(got) != 2 {
		t.Fatalf("a list that failed took away %v", got)
	}
}

func TestFindServesStaleOnTransientErrorButNotOnLostAccess(t *testing.T) {
	t.Parallel()
	errAuth := errors.New("unauthorized")
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	f := New(Options{TTL: time.Minute, Now: func() time.Time { return now }, Recheck: func(err error) bool { return errors.Is(err, errAuth) }})
	ok := func(context.Context, int) ([]Repo, bool, error) { return []Repo{{Name: "o/1"}}, false, nil }
	_, _ = f.Find(context.Background(), "a", nil, ok)
	now = now.Add(2 * time.Minute)
	boom := errors.New("boom")
	res, err := f.Find(context.Background(), "a", []string{"p/1"}, func(context.Context, int) ([]Repo, bool, error) { return nil, false, boom })
	if !errors.Is(err, boom) || !reflect.DeepEqual(res.Repos, []string{"p/1", "o/1"}) {
		t.Fatalf("transient: res=%v err=%v", res.Repos, err)
	}
	res, err = f.Find(context.Background(), "a", []string{"p/1"}, func(context.Context, int) ([]Repo, bool, error) { return nil, false, errAuth })
	if !errors.Is(err, errAuth) || !reflect.DeepEqual(res.Repos, []string{"p/1"}) {
		t.Fatalf("lost access: res=%v err=%v", res.Repos, err)
	}
	res, _ = f.Find(context.Background(), "a", nil, func(context.Context, int) ([]Repo, bool, error) { return []Repo{{Name: "o/9"}}, false, nil })
	if !reflect.DeepEqual(res.Repos, []string{"o/9"}) {
		t.Fatalf("after lost access the cache must be gone, got %v", res.Repos)
	}
}

func TestStoredOrgsNarrowTheCachedAnswerWithoutAskingAgain(t *testing.T) {
	t.Parallel()
	var calls int
	visible := []Repo{{Name: "acme/api"}, {Name: "acme/web"}, {Name: "ana/dots"}, {Name: "zed/x"}}
	list := func(context.Context, int) ([]Repo, bool, error) { calls++; return visible, false, nil }
	f := New(Options{})
	all, _ := f.Find(context.Background(), "k", nil, list)
	if len(all.Repos) != 4 {
		t.Fatalf("unscoped = %v", all.Repos)
	}
	f.SetOrgs([]string{"ACME"})
	got, _ := f.Find(context.Background(), "k", nil, list)
	if want := []string{"acme/api", "acme/web"}; !reflect.DeepEqual(got.Repos, want) || got.Found != 2 {
		t.Fatalf("scoped = %v found %d, want %v", got.Repos, got.Found, want)
	}
	if calls != 1 {
		t.Fatalf("list calls = %d, want 1", calls)
	}
	f.SetOrgs(nil)
	if again, _ := f.Find(context.Background(), "k", nil, list); len(again.Repos) != 4 {
		t.Fatalf("show all = %v", again.Repos)
	}
}

func TestPinnedOrgsWinOverTheStoredChoice(t *testing.T) {
	t.Parallel()
	f := New(Options{Orgs: []string{"acme"}})
	f.SetOrgs([]string{"zed"})
	if !f.Pinned() || !reflect.DeepEqual(f.Orgs(), []string{"acme"}) || f.InScope("zed/x") || !f.InScope("acme/api") {
		t.Fatalf("pinned = %v orgs = %v", f.Pinned(), f.Orgs())
	}
}

func TestPinsSurviveTheOrgScope(t *testing.T) {
	t.Parallel()
	f := New(Options{})
	f.SetOrgs([]string{"acme"})
	list := func(context.Context, int) ([]Repo, bool, error) { return []Repo{{Name: "ana/dots"}}, false, nil }
	got, _ := f.Find(context.Background(), "k", []string{"zed/pinned"}, list)
	if want := []string{"zed/pinned"}; !reflect.DeepEqual(got.Repos, want) {
		t.Fatalf("repos = %v, want %v", got.Repos, want)
	}
}

func TestOwnersCountsVisibleReposFromTheCache(t *testing.T) {
	t.Parallel()
	var calls int
	list := func(context.Context, int) ([]Repo, bool, error) {
		calls++
		return []Repo{{Name: "acme/a"}, {Name: "Acme/b"}, {Name: "ana/dots"}, {Name: "acme/old", Archived: true}}, true, nil
	}
	f := New(Options{})
	got, err := f.Owners(context.Background(), "k", list)
	if err != nil {
		t.Fatal(err)
	}
	want := Owners{List: []Owner{{Login: "acme", Repos: 2}, {Login: "ana", Repos: 1}}, Partial: true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("owners = %+v, want %+v", got, want)
	}
	if _, err := f.Find(context.Background(), "k", nil, list); err != nil || calls != 1 {
		t.Fatalf("calls = %d err = %v", calls, err)
	}
}
