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
	if !res.Capped || res.Found != 3 {
		t.Fatalf("capped=%v found=%d, want true and 3", res.Capped, res.Found)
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
