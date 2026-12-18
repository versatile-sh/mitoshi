package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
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

type retentionView struct {
	SamplesDays  int `json:"samples_days"`
	AnalysesDays int `json:"analyses_days"`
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
	if s.opt.Auth == nil {
		return "local", true
	}
	sess, ok := s.opt.Auth.session(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return "", false
	}
	if s.opt.Policy == nil || !sess.linked {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return "", false
	}
	user := s.userOf(sess)
	var last Decision
	for _, tenant := range s.auditTenants() {
		last = s.opt.Policy.Decide(subjectOf(user), Resource{Owner: tenant, Complete: true}, ActionAdminSettings)
		if last.Allow {
			s.auditDecision(r.Context(), user, ActionAdminSettings, "settings", last)
			return actorOf(user), true
		}
	}
	s.auditDecision(r.Context(), user, ActionAdminSettings, "settings", last)
	writeProblem(w, r, http.StatusNotFound, "not found")
	return "", false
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

func decodePatch(r *http.Request) (settingsPatch, error) {
	var p settingsPatch
	dec := json.NewDecoder(io.LimitReader(r.Body, maxSettingsBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, err
	}
	if dec.More() {
		return p, errors.New("trailing data")
	}
	return p, nil
}

func (s *Server) handleSettingsPatch(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.settingsActor(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	p, err := decodePatch(r)
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "the body is not a valid settings patch")
		return
	}
	res := s.settings.apply(r.Context(), p)
	switch {
	case res.status == http.StatusUnprocessableEntity:
		s.writeValidation(w, r, res)
		return
	case res.status != 0:
		writeProblem(w, r, res.status, res.detail)
		return
	}
	s.syncAllowlist(p)
	if len(res.changed) > 0 {
		s.audit(context.WithoutCancel(r.Context()), actor, "settings.update", "settings", strings.Join(res.changed, ","))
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
	next := randomToken(24)
	if _, err := h.PublishToken(next); err != nil {
		s.log.Warn("ingest token rotation failed", "err", err.Error())
		writeProblem(w, r, http.StatusInternalServerError, "the new token could not be written")
		return
	}
	s.tokenMu.Lock()
	s.ingestTok = next
	s.tokenMu.Unlock()
	s.audit(context.WithoutCancel(r.Context()), actor, "settings.ingest_token.rotate", "settings", "")
	writeJSON(w, http.StatusOK, s.settings.view(r.Context(), s.opt.Mode, s.caches()))
}

func (s *Server) handleClearCache(w http.ResponseWriter, r *http.Request) {
	actor, ok := s.settingsActor(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	s.prList.clear()
	s.metaCache.clear()
	s.runCache.clear()
	s.audit(context.WithoutCancel(r.Context()), actor, "settings.cache.clear", "settings", "")
	writeJSON(w, http.StatusOK, map[string][]cacheView{"caches": s.caches()})
}
