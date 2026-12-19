package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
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

func TestSyncEndpointIsAnEmptyListWhenTheHubKeepsNoFreshness(t *testing.T) {
	t.Parallel()
	s := New(Deps{Hub: newFakeHub(), UI: testUI}, Options{Repos: []string{"o/a"}})
	rec := do(s.Handler(), http.MethodGet, "/api/sync", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "[]\n" && rec.Body.String() != "[]" {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body)
	}
}
