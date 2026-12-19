package server

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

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
		httpx.WriteProblem(w, r, http.StatusUnsupportedMediaType, "send application/json")
		return false
	}
	if s.opt.Auth != nil && !s.originOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return false
	}
	return true
}

func (s *Server) rotateIngestToken(publish func(string) (string, error)) bool {
	s.rotateMu.Lock()
	defer s.rotateMu.Unlock()
	next := httpx.RandomToken(24)
	if _, err := publish(next); err != nil {
		s.log.Warn("ingest token rotation failed", "err", err.Error())
		return false
	}
	s.tokenMu.Lock()
	s.ingestTok = next
	s.tokenMu.Unlock()
	return true
}

func (s *Server) ingestTokenOK(r *http.Request) bool {
	want, tok := s.ingestToken(), httpx.Bearer(r)
	return want != "" && tok != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(want)) == 1
}
