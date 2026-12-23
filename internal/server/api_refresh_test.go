package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

type refreshHub struct {
	*fakeHub
	mu    sync.Mutex
	asked []string
}

func (h *refreshHub) Refresh(_ context.Context, repo string) (model.RepoSync, bool) {
	h.mu.Lock()
	h.asked = append(h.asked, repo)
	h.mu.Unlock()
	at := time.Unix(1700000000, 0).UTC()
	return model.RepoSync{Repo: repo, SyncedAt: &at, Stored: 3}, repo != "o/missing"
}

func TestRefreshEndpointSyncsOnlyTheAskedRepositories(t *testing.T) {
	t.Parallel()
	hub := &refreshHub{fakeHub: newFakeHub()}
	s := New(Deps{Hub: hub, UI: testUI}, Options{Repos: []string{"o/a", "o/b", "o/missing"}})
	rec := do(s.Handler(), http.MethodPost, "/api/refresh?repo=o/a,o/missing", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got []model.RepoSync
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Repo != "o/a" || got[0].SyncedAt == nil {
		t.Fatalf("refresh = %+v", got)
	}
	if len(hub.asked) != 2 {
		t.Fatalf("asked %v, want only the two named repositories", hub.asked)
	}
}

func TestRefreshWithoutARepositoryRunsDiscoveryOnce(t *testing.T) {
	t.Parallel()
	var kicks []bool
	s := New(Deps{Hub: &refreshHub{fakeHub: newFakeHub()}, UI: testUI, Rediscover: func(_ context.Context, pressed bool) { kicks = append(kicks, pressed) }}, Options{Repos: []string{"o/a"}})
	if rec := do(s.Handler(), http.MethodPost, "/api/refresh", nil); rec.Code != http.StatusOK || !slices.Equal(kicks, []bool{false}) {
		t.Fatalf("status = %d kicks = %v", rec.Code, kicks)
	}
	pressed := httptest.NewRequest(http.MethodPost, "/api/refresh", nil)
	pressed.Header.Set(answers.Header, answers.Fresh)
	s.Handler().ServeHTTP(httptest.NewRecorder(), pressed)
	if !slices.Equal(kicks, []bool{false, true}) {
		t.Fatalf("a person pressed refresh, and the list was asked for with %v", kicks)
	}
}

func TestRefreshIsLocalOnly(t *testing.T) {
	t.Parallel()
	hub := &refreshHub{fakeHub: newFakeHub()}
	s := New(Deps{Hub: hub, UI: testUI}, Options{Mode: core.ModeServer, Repos: []string{"o/a"}})
	if rec := do(s.Handler(), http.MethodPost, "/api/refresh?repo=o/a", nil); rec.Code == http.StatusOK || len(hub.asked) != 0 {
		t.Fatalf("a team server answered a refresh: status %d, asked %v", rec.Code, hub.asked)
	}
}

func TestConfigNamesTheSyncModeOfALocalServerOnly(t *testing.T) {
	t.Parallel()
	get := func(opt Options) map[string]any {
		s := newTestServer(t, newFakeHub(), nil, opt)
		var c map[string]any
		if err := json.Unmarshal(do(s.Handler(), http.MethodGet, "/api/config", nil).Body.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	if got := get(Options{Repos: []string{"o/r"}})["sync"]; got != "on-demand" {
		t.Errorf("local default sync = %v", got)
	}
	cfg, err := config.Parse("x.yaml", []byte("polling:\n  sync: background\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := get(Options{Repos: []string{"o/r"}, Actions: cfg})["sync"]; got != "background" {
		t.Errorf("configured sync = %v", got)
	}
	if _, has := get(Options{Mode: core.ModeServer, Repos: []string{"o/r"}})["sync"]; has {
		t.Error("the team server reported a sync mode")
	}
}

func TestServeRejectsAnUnknownSyncMode(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	out, errb := &lockedBuf{}, &lockedBuf{}
	if code := MainServe(context.Background(), []string{"--sync=sometimes", "--addr", "127.0.0.1:0", "--open=false"}, out, errb); code != 2 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
}
