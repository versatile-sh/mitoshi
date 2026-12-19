package server

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type setupBody struct {
	GitHub github.Status `json:"github"`
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if s.opt.Auth != nil {
		if _, ok := s.liveSession(r); !ok {
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
			return
		}
	}
	st := github.Status{Source: "none"}
	if s.deps.GitHub != nil {
		st = s.deps.GitHub(r.Context())
	}
	httpx.WriteJSON(w, http.StatusOK, setupBody{GitHub: st})
}
