package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const e2ePullWait = 2500 * time.Millisecond

func withoutErrors(c *model.E2EComparison) {
	for _, run := range c.Runs {
		for _, list := range run.Lists() {
			for i := range list.Tests {
				list.Tests[i].Error = ""
			}
		}
	}
}

// RunE2ECompare serves what a run did to the browser tests against the newest earlier run on its base branch.
// The text of errors stays out without the export permission.
func (s *Handlers) RunE2ECompare(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	c, err := s.e2e.Compare(ctx, v.Run)
	if err != nil {
		s.e2eProblem(w, r, v.Run, err)
		return
	}
	if c.CanReadDetail = s.CanDo(r, v.Run.Repo, rbac.ActionReadRuns, rbac.ActionExport); !c.CanReadDetail {
		withoutErrors(&c)
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

// PRE2E serves what the runs on the head commit of a pull request did to its browser tests.
// It answers within a few seconds with what is read by then and counts the rest.
func (s *Handlers) PRE2E(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	number, err := strconv.Atoi(r.URL.Query().Get("number"))
	if err != nil || number <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid number")
		return
	}
	src := s.prSource(repo)
	if src == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	pr, err := src.PullRequest(github.WithStale(r.Context()), repo, number)
	if err != nil {
		s.log.WarnContext(r.Context(), "pull request failed", "repo", repo, "number", number, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull request unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2ePullWait)
	defer cancel()
	out, err := s.e2e.Pull(ctx, pr)
	if err != nil {
		s.e2eProblem(w, r, model.Run{RunRef: model.RunRef{Repo: repo}}, err)
		return
	}
	detail := s.CanDo(r, repo, rbac.ActionReadRuns, rbac.ActionExport)
	for i := range out.Runs {
		if out.Runs[i].CanReadDetail = detail; !detail {
			withoutErrors(&out.Runs[i])
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
