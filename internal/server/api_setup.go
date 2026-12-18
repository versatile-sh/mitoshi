package server

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/github"
)

type setupBody struct {
	GitHub github.Status `json:"github"`
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if s.opt.Auth != nil {
		if _, ok := s.opt.Auth.session(r); !ok {
			writeProblem(w, r, http.StatusUnauthorized, "login required")
			return
		}
	}
	st := github.Status{Source: "none"}
	if s.deps.GitHub != nil {
		st = s.deps.GitHub(r.Context())
	}
	writeJSON(w, http.StatusOK, setupBody{GitHub: st})
}
