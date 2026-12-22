package server

import (
	"encoding/json"
	"net/http"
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

func TestOverviewSaysWhyACardHasNoRun(t *testing.T) {
	t.Parallel()
	at := time.Unix(1700000000, 0).UTC()
	hub := syncHub{fakeHub: newFakeHub(), state: map[string]model.RepoSync{
		"o/busy":    {Syncing: true, SyncedAt: &at},
		"o/idle":    {SyncedAt: &at},
		"o/refused": {Problem: "http_403"},
		"o/waiting": {Syncing: true},
	}}
	hub.runs["o/busy"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/busy", ID: 1, Attempt: 1}, Status: model.StatusCompleted, CreatedAt: at}}
	s := New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return at }}, Options{Repos: []string{"o/busy", "o/idle", "o/refused", "o/waiting"}})
	var got model.Overview
	if err := json.Unmarshal(do(s.Handler(), http.MethodGet, "/api/overview", nil).Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"o/busy": "", "o/idle": "", "o/refused": model.UnreadRefused, "o/waiting": model.UnreadPending}
	if len(got.Repos) != len(want) {
		t.Fatalf("cards = %+v", got.Repos)
	}
	for _, card := range got.Repos {
		if card.Unread != want[card.Repo] {
			t.Errorf("%s unread = %q, want %q", card.Repo, card.Unread, want[card.Repo])
		}
	}
}

func TestOverviewAsksGitHubNothingAboutARepositoryItCannotFind(t *testing.T) {
	t.Parallel()
	hub := syncHub{fakeHub: newFakeHub(), state: map[string]model.RepoSync{"o/typo": {Problem: "http_404"}}}
	prs := &fakePRs{branch: "main"}
	s := New(Deps{Hub: hub, UI: testUI, PRs: prs}, Options{Repos: []string{"o/typo"}})
	for range 3 {
		if rec := do(s.Handler(), http.MethodGet, "/api/overview", nil); rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
	}
	prs.mu.Lock()
	defer prs.mu.Unlock()
	if prs.metaHits != 0 {
		t.Fatalf("asked %d times for the pull requests of a repository GitHub does not show", prs.metaHits)
	}
}
