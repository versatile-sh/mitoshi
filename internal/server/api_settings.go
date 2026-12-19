package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxSettingsBody = 64 << 10

type settingsView struct {
	Mode           string         `json:"mode"`
	Writable       bool           `json:"writable"`
	ReadOnlyReason string         `json:"read_only_reason,omitempty"`
	File           string         `json:"file"`
	FileExists     bool           `json:"file_exists"`
	Source         string         `json:"source"`
	Versions       map[string]int `json:"versions,omitempty"`
	Managed        []string       `json:"managed,omitempty"`
	General        generalView    `json:"general"`
	Detectors      []detectorView `json:"detectors"`
	Data           dataView       `json:"data"`
	Tokens         tokensView     `json:"tokens"`
}

type generalView struct {
	Repos       []string    `json:"repos"`
	CanFollow   bool        `json:"can_follow"`
	Polling     pollingView `json:"polling"`
	HistoryRuns numView     `json:"history_runs"`
}

type pollingView struct {
	FastS int `json:"fast_s"`
	SlowS int `json:"slow_s"`
	MaxS  int `json:"max_s"`
}

type numView struct {
	Value   float64 `json:"value"`
	Default float64 `json:"default"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

type thresholdView struct {
	detect.ThresholdInfo
	Value  float64 `json:"value"`
	Custom bool    `json:"custom"`
}

type detectorView struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Enabled    bool            `json:"enabled"`
	Thresholds []thresholdView `json:"thresholds"`
}

type storeView struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

type cacheView struct {
	Name    string `json:"name"`
	Entries int    `json:"entries"`
	TTLS    int    `json:"ttl_s"`
}

type dataView struct {
	Store     storeView      `json:"store"`
	Retention *retentionView `json:"retention"`
	Caches    []cacheView    `json:"caches"`
}

type githubTokenView struct {
	Source        string     `json:"source"`
	Configured    bool       `json:"configured"`
	Scopes        []string   `json:"scopes"`
	ScopesKnown   bool       `json:"scopes_known"`
	RateRemaining *int       `json:"rate_remaining"`
	RateLimit     *int       `json:"rate_limit"`
	RateResetAt   *time.Time `json:"rate_reset_at"`
	Error         string     `json:"error,omitempty"`
}

type ingestView struct {
	Configured bool   `json:"configured"`
	Path       string `json:"path"`
	CanRotate  bool   `json:"can_rotate"`
}

type tokensView struct {
	GitHub githubTokenView `json:"github"`
	Ingest ingestView      `json:"ingest"`
}

type validationProblem struct {
	model.Problem
	Errors []fieldError `json:"errors"`
}

func (s *Server) registerSettings(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", s.handleSettings)
	mux.HandleFunc("PATCH /api/settings", s.handleSettingsPatch)
	mux.HandleFunc("GET /api/settings/versions", s.handleSettingsVersions)
	mux.HandleFunc("POST /api/settings/rollback", s.handleSettingsRollback)
	mux.HandleFunc("POST /api/settings/ingest-token/rotate", s.handleRotateToken)
	mux.HandleFunc("POST /api/settings/cache/clear", s.handleClearCache)
	mux.HandleFunc("GET /api/integrations", s.handleIntegrations)
	mux.HandleFunc("POST /api/mcp/report", s.handleMCPReport)
}

func (s *Server) caches() []cacheView {
	return []cacheView{
		{Name: "Pull requests", Entries: s.prList.size(), TTLS: int(apiCacheTTL / time.Second)},
		{Name: "Repository metadata", Entries: s.metaCache.size(), TTLS: int(apiCacheTTL / time.Second)},
		{Name: "Runs", Entries: s.runCache.size(), TTLS: int(runCacheTTL / time.Second)},
	}
}

func (c *ttlCache[V]) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}

func (c *ttlCache[V]) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.m)
}

func (s *Server) ingestToken() string {
	s.tokenMu.RLock()
	defer s.tokenMu.RUnlock()
	return s.ingestTok
}

func (s *Server) settingsActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	return s.sessionActor(w, r, ActionAdminSettings, "settings")
}

func (s *Server) mutationAllowed(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "send application/json")
		return false
	}
	if s.opt.Auth != nil && !s.originOK(r) {
		writeProblem(w, r, http.StatusForbidden, "origin not allowed")
		return false
	}
	return true
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.settingsActor(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.settings.view(r.Context(), s.opt.Mode, s.caches()))
}

func (s *Server) handleSettingsPatch(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.settingsActor(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	var p settingsPatch
	if !decodeJSON(w, r, maxSettingsBody, true, &p, "the body is not a valid settings patch") {
		return
	}
	var audit func(applyResult) error
	if s.settings.db != nil {
		audit = func(res applyResult) error {
			return s.auditErr(context.WithoutCancel(r.Context()), actor, "settings.update", "settings",
				strings.Join(res.changed, ",")+" before_digest="+res.before+" after_digest="+res.after)
		}
	}
	res := s.settings.apply(r.Context(), p, actor, audit)
	switch {
	case res.auditFailed:
		s.metrics.auditFailed.Add(1)
		writeProblem(w, r, res.status, res.detail)
		return
	case res.status == http.StatusUnprocessableEntity:
		s.writeValidation(w, r, res)
		return
	case res.status != 0:
		writeProblem(w, r, res.status, res.detail)
		return
	}
	s.syncAllowlist(p)
	if len(res.changed) > 0 && !res.audited {
		if !s.auditRequired(w, r, context.WithoutCancel(r.Context()), actor, "settings.update", "settings",
			strings.Join(res.changed, ",")+" before_digest="+res.before+" after_digest="+res.after) {
			return
		}
	}
	writeJSON(w, http.StatusOK, s.settings.view(r.Context(), s.opt.Mode, s.caches()))
}

func (s *Server) syncAllowlist(p settingsPatch) {
	if p.General == nil || p.General.Repos == nil {
		return
	}
	followed := map[string]bool{}
	for _, r := range s.settings.followed() {
		followed[strings.ToLower(r)] = true
	}
	for _, r := range p.General.Repos.Add {
		if followed[strings.ToLower(r)] {
			s.repos.add(r)
		}
	}
	for _, r := range p.General.Repos.Remove {
		if !followed[strings.ToLower(r)] {
			s.repos.remove(r)
		}
	}
}

func (s *Server) writeValidation(w http.ResponseWriter, r *http.Request, res applyResult) {
	pr := model.NewProblem(http.StatusUnprocessableEntity, model.CodeBadRequest, res.detail, r.URL.Path, w.Header().Get(requestIDHeader))
	w.Header().Set("Content-Type", problemType)
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(validationProblem{Problem: pr, Errors: res.errs})
}

func (s *Server) handleRotateToken(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.settingsActor(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	h := s.settings.h
	if h.PublishToken == nil {
		writeProblem(w, r, http.StatusConflict, "the sampler ingest token is managed outside this process")
		return
	}
	before := fingerprint(s.ingestToken())
	if !s.rotateIngestToken(h.PublishToken) {
		s.audit(context.WithoutCancel(r.Context()), actor, "settings.ingest_token.rotate", "settings", "outcome=failed before_digest="+before)
		writeProblem(w, r, http.StatusInternalServerError, "the new token could not be written")
		return
	}
	if !s.auditRequired(w, r, context.WithoutCancel(r.Context()), actor, "settings.ingest_token.rotate", "settings",
		"outcome=ok before_digest="+before+" after_digest="+fingerprint(s.ingestToken())) {
		return
	}
	writeJSON(w, http.StatusOK, s.settings.view(r.Context(), s.opt.Mode, s.caches()))
}

func (s *Server) handleClearCache(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.settingsActor(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	entries := s.prList.size() + s.metaCache.size() + s.runCache.size()
	s.prList.clear()
	s.metaCache.clear()
	s.runCache.clear()
	if !s.auditRequired(w, r, context.WithoutCancel(r.Context()), actor, "settings.cache.clear", "settings", "entries_before="+strconv.Itoa(entries)+" entries_after=0") {
		return
	}
	writeJSON(w, http.StatusOK, map[string][]cacheView{"caches": s.caches()})
}

func (s *Server) rotateIngestToken(publish func(string) (string, error)) bool {
	s.rotateMu.Lock()
	defer s.rotateMu.Unlock()
	next := randomToken(24)
	if _, err := publish(next); err != nil {
		s.log.Warn("ingest token rotation failed", "err", err.Error())
		return false
	}
	s.tokenMu.Lock()
	s.ingestTok = next
	s.tokenMu.Unlock()
	return true
}
