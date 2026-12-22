package api

import (
	"errors"
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

// RepoWorkflows serves the workflows registered on a repository with their enabled state.
func (s *Handlers) RepoWorkflows(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	src, _ := s.deps.Source.(model.RepoWorkflowSource)
	if src == nil || (s.opt.LocalRuns && sources.IsLocalRepo(repo)) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	out, err := src.RepoWorkflows(github.WithStale(r.Context()), repo)
	if errors.Is(err, errors.ErrUnsupported) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	if err != nil {
		s.log.Warn("repository workflows failed", "repo", repo, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "workflows unavailable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
