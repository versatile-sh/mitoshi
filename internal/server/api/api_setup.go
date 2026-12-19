package api

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// SetupBody is the body of the setup endpoint.
type SetupBody struct {
	GitHub github.Status `json:"github"`
}

// Setup serves the GitHub connection status.
func (s *Handlers) Setup(w http.ResponseWriter, r *http.Request) {
	if s.opt.Auth != nil {
		if _, ok := s.live(r); !ok {
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
			return
		}
	}
	st := github.Status{Source: "none"}
	if s.deps.GitHub != nil {
		st = s.deps.GitHub(r.Context())
	}
	httpx.WriteJSON(w, http.StatusOK, SetupBody{GitHub: st})
}
