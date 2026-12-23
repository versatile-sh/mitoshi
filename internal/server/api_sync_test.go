package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

type syncHub struct {
	*fakeHub
	state map[string]model.RepoSync
}

func (h syncHub) Sync(repo string) (model.RepoSync, bool) {
	s, ok := h.state[repo]
	return s, ok
}

func TestSyncEndpointReportsFreshnessPerRepositoryWithoutCallingASource(t *testing.T) {
	t.Parallel()
	at := time.Unix(1700000000, 0).UTC()
	hub := syncHub{fakeHub: newFakeHub(), state: map[string]model.RepoSync{
		"o/a": {Repo: "o/a", SyncedAt: &at, Stored: 30},
		"o/b": {Repo: "o/b", Syncing: true},
	}}
	s := New(Deps{Hub: hub, UI: testUI}, Options{Repos: []string{"o/a", "o/b", "o/missing"}})
	rec := do(s.Handler(), http.MethodGet, "/api/sync", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got []model.RepoSync
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Repo != "o/a" || got[0].Syncing || got[0].Stored != 30 || got[0].SyncedAt == nil || !got[1].Syncing || got[1].SyncedAt != nil {
		t.Fatalf("sync = %+v", got)
	}
}

func TestOnlyALocalServerSaysHowToLetItsTokenIn(t *testing.T) {
	t.Parallel()
	const page = "https://github.com/orgs/o/sso?authorization_request=once"
	state := map[string]model.RepoSync{
		"o/a": {Repo: "o/a", Problem: "sso_required", AllowURL: page},
		"o/b": {Repo: "o/b", Problem: "http_403", Words: "not from here"},
	}
	for mode, want := range map[string]map[string]model.RepoSync{
		core.ModeLocal: state,
		core.ModeServer: {
			"o/a": {Repo: "o/a", Problem: "sso_required"},
			"o/b": {Repo: "o/b", Problem: "http_403"},
		},
	} {
		s := New(Deps{Hub: syncHub{fakeHub: newFakeHub(), state: state}, UI: testUI}, Options{Mode: mode, Repos: []string{"o/a", "o/b"}})
		var got []model.RepoSync
		if err := json.Unmarshal(do(s.Handler(), http.MethodGet, "/api/sync", nil).Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %+v", mode, got)
		}
		for _, row := range got {
			if row != want[row.Repo] {
				t.Errorf("%s: %+v, want %+v", mode, row, want[row.Repo])
			}
		}
	}
}

func TestSyncEndpointIsAnEmptyListWhenTheHubKeepsNoFreshness(t *testing.T) {
	t.Parallel()
	s := New(Deps{Hub: newFakeHub(), UI: testUI}, Options{Repos: []string{"o/a"}})
	rec := do(s.Handler(), http.MethodGet, "/api/sync", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "[]\n" && rec.Body.String() != "[]" {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body)
	}
}
