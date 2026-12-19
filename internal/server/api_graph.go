package server

import (
	"net/http"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, ActionReadRuns)
	if !ok {
		return
	}
	var defs []model.WorkflowJob
	if s.deps.Workflows != nil && !(s.opt.LocalRuns && isLocalRepo(v.Run.Repo)) {
		var err error
		if defs, err = s.deps.Workflows.WorkflowJobs(r.Context(), v.Run); err != nil {
			s.log.Warn("workflow file unavailable", "repo", v.Run.Repo, "run", v.Run.ID, "err", err.Error())
			defs = nil
		}
	}
	httpx.WriteJSON(w, http.StatusOK, model.BuildGraph(v, defs))
}
