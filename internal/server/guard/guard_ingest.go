package guard

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// IngestToken returns the current ingest bearer token.
func (g *Guard) IngestToken() string {
	g.tokenMu.RLock()
	defer g.tokenMu.RUnlock()
	return g.ingest
}

// SetIngestToken replaces the ingest bearer token in memory.
func (g *Guard) SetIngestToken(tok string) {
	g.tokenMu.Lock()
	g.ingest = tok
	g.tokenMu.Unlock()
}

// SettingsActor authorizes the settings admin action and returns the actor.
func (g *Guard) SettingsActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	return g.SessionActor(w, r, rbac.ActionAdminSettings, "settings")
}

// MutationAllowed requires a JSON content type and, with auth on, an allowed origin.
func (g *Guard) MutationAllowed(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		httpx.WriteProblem(w, r, http.StatusUnsupportedMediaType, "send application/json")
		return false
	}
	if g.cfg.Auth != nil && !g.cfg.Sessions.OriginOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return false
	}
	return true
}

// RotateIngestToken publishes a fresh token and swaps it in only when publish succeeds.
func (g *Guard) RotateIngestToken(publish func(string) (string, error)) bool {
	g.rotateMu.Lock()
	defer g.rotateMu.Unlock()
	next := httpx.RandomToken(24)
	if _, err := publish(next); err != nil {
		g.cfg.Log.Warn("ingest token rotation failed", "err", err.Error())
		return false
	}
	g.SetIngestToken(next)
	return true
}

func (g *Guard) sharedIngestOK(r *http.Request) bool {
	want, tok := g.IngestToken(), httpx.Bearer(r)
	return want != "" && tok != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(want)) == 1
}

// IngestTokenOK reports whether the request carries the current ingest token or an unrestricted API token with the ingest scope.
func (g *Guard) IngestTokenOK(r *http.Request) bool {
	id, ok := g.IngestAuthorize(r)
	return ok && len(id.Repos) == 0
}

// MetricsTokenOK reports whether the request carries the ingest token or an API token with the scope metrics or ingest and no repository limits.
func (g *Guard) MetricsTokenOK(r *http.Request) bool {
	id, ok := g.scopedToken(r, model.ScopeMetrics, model.ScopeIngest)
	return ok && len(id.Repos) == 0
}
