package server

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func (s *Server) handleRetention(w http.ResponseWriter, r *http.Request) {
	if s.opt.Auth != nil {
		if _, ok := s.liveSession(r); !ok {
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
			return
		}
	}
	if s.opt.Retention == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, s.opt.Retention.view())
}
