package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestConfigSaysWhetherTheFirstReadingIsStillToCome(t *testing.T) {
	t.Parallel()
	at := time.Unix(1700000000, 0).UTC()
	waiting := model.RepoSync{Syncing: true}
	read := model.RepoSync{SyncedAt: &at}
	stored := model.RepoSync{Syncing: true, Stored: 12}
	refused := model.RepoSync{Problem: "http_404"}
	paused := model.RepoSync{Stale: "rate_limit", PausedUntil: &at}
	for _, tc := range []struct {
		name        string
		state       map[string]model.RepoSync
		listing     bool
		wantListing bool
		wantUnread  bool
	}{
		{"nothing followed, discovery running", nil, true, true, true},
		{"nothing followed, nothing to come", nil, false, false, false},
		{"every repository waits", map[string]model.RepoSync{"o/a": waiting, "o/b": waiting}, false, false, true},
		{"every repository waits for the end of a limit", map[string]model.RepoSync{"o/a": paused, "o/b": paused}, false, false, true},
		{"one was read", map[string]model.RepoSync{"o/a": read, "o/b": waiting}, false, false, false},
		{"one has runs from the last start", map[string]model.RepoSync{"o/a": stored}, false, false, false},
		{"one was refused", map[string]model.RepoSync{"o/a": refused, "o/b": waiting}, false, false, false},
		{"one was read while discovery runs", map[string]model.RepoSync{"o/a": read}, true, true, false},
		{"only a repository of this machine", map[string]model.RepoSync{"local/a": waiting}, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repos := make([]string, 0, len(tc.state))
			for name := range tc.state {
				repos = append(repos, name)
			}
			hub := syncHub{fakeHub: newFakeHub(), state: tc.state}
			s := New(Deps{Hub: hub, UI: testUI, Listing: func() bool { return tc.listing }}, Options{Repos: repos})
			var got struct{ Listing, Unread bool }
			if err := json.Unmarshal(do(s.Handler(), http.MethodGet, "/api/config", nil).Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Listing != tc.wantListing || got.Unread != tc.wantUnread {
				t.Fatalf("listing = %t unread = %t, want %t and %t", got.Listing, got.Unread, tc.wantListing, tc.wantUnread)
			}
		})
	}
}

func TestConfigSaysWhoseRepositoriesComeFirst(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		owner         string
		leftOut, over int
		want          map[string]any
	}{
		"known, and one organization is missing": {"beta", 1, 0, map[string]any{"first_owner": "beta", "left_out": 1.0, "not_followed": nil}},
		"the limit leaves some out":              {"beta", 0, 100, map[string]any{"left_out": nil, "not_followed": 100.0}},
		"not known yet":                          {"", 0, 0, map[string]any{"first_owner": nil, "left_out": nil, "not_followed": nil}},
	} {
		s := New(Deps{Hub: newFakeHub(), UI: testUI, FirstOwner: func() string { return c.owner }, LeftOut: func() int { return c.leftOut }, NotFollowed: func() int { return c.over }}, Options{Repos: []string{"acme/web", "beta/api"}})
		var got map[string]any
		if err := json.Unmarshal(do(s.Handler(), http.MethodGet, "/api/config", nil).Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		for key, want := range c.want {
			if got[key] != want {
				t.Errorf("%s: %s = %v, want %v", name, key, got[key], want)
			}
		}
	}
}

func TestOverviewSaysWhyACardHasNoRun(t *testing.T) {
	t.Parallel()
	at := time.Unix(1700000000, 0).UTC()
	hub := &unreadHub{fakeHub: newFakeHub(), unread: map[string]unreadList{
		"o/paused": {why: model.UnreadPaused}, "o/refused": {why: model.UnreadRefused}, "o/waiting": {why: model.UnreadPending},
	}}
	hub.runs["o/busy"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/busy", ID: 1, Attempt: 1}, Status: model.StatusCompleted, CreatedAt: at}}
	s := New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return at }}, Options{Repos: []string{"o/busy", "o/idle", "o/paused", "o/refused", "o/waiting"}})
	var got model.Overview
	if err := json.Unmarshal(do(s.Handler(), http.MethodGet, "/api/overview", nil).Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"o/busy": "", "o/idle": "", "o/paused": model.UnreadPaused, "o/refused": model.UnreadRefused, "o/waiting": model.UnreadPending}
	if len(got.Repos) != len(want) {
		t.Fatalf("cards = %+v", got.Repos)
	}
	for _, card := range got.Repos {
		if card.Unread != want[card.Repo] {
			t.Errorf("%s unread = %q, want %q", card.Repo, card.Unread, want[card.Repo])
		}
	}
}

func TestOverviewAnswersAtOnceAboutRepositoriesNobodyHasRead(t *testing.T) {
	t.Parallel()
	hub := &unreadHub{fakeHub: newFakeHub(), unread: map[string]unreadList{"o/new": {why: model.UnreadPending}, "o/typo": {why: model.UnreadRefused}}}
	prs := &fakePRs{branch: "main"}
	src := &countingSource{}
	s := New(Deps{Hub: hub, UI: testUI, PRs: prs, Source: src}, Options{Repos: []string{"o/new", "o/typo"}})
	var got model.Overview
	if err := json.Unmarshal(do(s.Handler(), http.MethodGet, "/api/overview?since=24h", nil).Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Pending != 0 || len(got.Repos) != 2 {
		t.Fatalf("overview = %+v", got)
	}
	time.Sleep(20 * time.Millisecond)
	prs.mu.Lock()
	defer prs.mu.Unlock()
	if asked := src.calls.Load(); prs.metaHits != 0 || asked != 0 {
		t.Fatalf("asked GitHub %d times for pull requests and %d times for counts before the first listing", prs.metaHits, asked)
	}
}

type meeting struct {
	arrived atomic.Int32
	all     chan struct{}
}

type meetingPRs struct {
	model.PRSource
	*meeting
}

type meetingCounts struct {
	model.Source
	*meeting
}

func (m *meeting) join(ctx context.Context) error {
	if m.arrived.Add(1) == 3 {
		close(m.all)
	}
	select {
	case <-m.all:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m meetingPRs) DefaultBranch(ctx context.Context, _ string) (string, error) {
	return "main", m.join(ctx)
}

func (m meetingPRs) OpenPRCount(ctx context.Context, _ string) (int, error) {
	return 2, m.join(ctx)
}

func (m meetingCounts) CountRuns(ctx context.Context, _ string, _ time.Time) (model.RunCount, error) {
	return model.RunCount{Total: 9, Failed: 1}, m.join(ctx)
}

func TestOverviewAsksEverythingACardNeedsAtTheSameTime(t *testing.T) {
	t.Parallel()
	m := &meeting{all: make(chan struct{})}
	s := New(Deps{Hub: newFakeHub(), UI: testUI, PRs: meetingPRs{meeting: m}, Source: meetingCounts{meeting: m}}, Options{Repos: []string{"o/r"}})
	got := overviewOf(t, s, "?since=24h")
	if got.Pending != 0 || got.Repos[0].DefaultBranch != "main" || got.Repos[0].OpenPRs != 2 || got.Repos[0].Runs != 9 {
		t.Fatalf("card = %+v with %d pending, want it whole: its three questions have to be asked together", got.Repos[0], got.Pending)
	}
}
