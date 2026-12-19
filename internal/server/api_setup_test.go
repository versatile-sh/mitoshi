package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/api"
)

func TestSetupWithoutProbeReportsNoSource(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	rec := do(s.Handler(), http.MethodGet, "/api/setup", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var body api.SetupBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.GitHub.Source != "none" || body.GitHub.Connected {
		t.Fatalf("github = %+v", body.GitHub)
	}
}

func TestSetupReportsProbeWithoutCredential(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	s.deps.GitHub = func(context.Context) github.Status {
		return github.Status{
			Source: "GH_TOKEN", Connected: true, Scopes: []string{"repo"},
			Rate: &github.RateStatus{Limit: 5000, Remaining: 4000, Reset: time.Unix(1700000000, 0).UTC()},
		}
	}
	s.resyncAPI()
	rec := do(s.Handler(), http.MethodGet, "/api/setup", nil)
	var raw map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	gh := raw["github"]
	if gh["source"] != "GH_TOKEN" || gh["connected"] != true {
		t.Fatalf("github = %v", gh)
	}
	if strings.Contains(rec.Body.String(), "Bearer") {
		t.Fatalf("body leaks a credential: %s", rec.Body.String())
	}
}
