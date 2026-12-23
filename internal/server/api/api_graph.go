package api

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

// Graph serves the job graph of a run.
func (s *Handlers) Graph(w http.ResponseWriter, r *http.Request) {
	v, ok := s.viewOfPlan(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	var defs []model.WorkflowJob
	if s.deps.Workflows != nil && !(s.opt.LocalRuns && sources.IsLocalRepo(v.Run.Repo)) {
		var err error
		if defs, err = s.deps.Workflows.WorkflowJobs(r.Context(), v.Run); err != nil {
			s.log.WarnContext(r.Context(), "workflow file unavailable", "repo", v.Run.Repo, "run", v.Run.ID, "err", err.Error())
			defs = nil
		}
	}
	httpx.WriteJSON(w, http.StatusOK, model.BuildGraph(v, defs))
}
