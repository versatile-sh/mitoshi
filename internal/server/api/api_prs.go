package api

import (
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

func (s *Handlers) prSource(repo string) model.PRSource {
	if s.deps.PRs == nil || (s.opt.LocalRuns && sources.IsLocalRepo(repo)) {
		return nil
	}
	return s.deps.PRs
}

// PRs serves the pull request list of a repository.
func (s *Handlers) PRs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	state := q.Get("state")
	switch state {
	case "":
		state = model.PRStateOpen
	case model.PRStateOpen, model.PRStateClosed, "all":
	default:
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid state")
		return
	}
	limit, ok := httpx.IntParam(r, "limit", 30, 1, 100)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	src := s.prSource(repo)
	if src == nil {
		httpx.WriteJSON(w, http.StatusOK, []model.PRSummary{})
		return
	}
	key := repo + "\x00" + state + "\x00" + strconv.Itoa(limit)
	if v, ok := s.cache.PRList.Get(key); ok {
		httpx.WriteJSON(w, http.StatusOK, v)
		return
	}
	list, err := src.PullRequests(github.WithStale(r.Context()), repo, state, limit)
	if err != nil {
		s.log.Warn("pull requests failed", "repo", repo, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull requests unavailable")
		return
	}
	if list == nil {
		list = []model.PRSummary{}
	}
	rollupFromRuns(list, s.deps.Hub.Runs(repo))
	s.cache.PRList.Put(key, list)
	httpx.WriteJSON(w, http.StatusOK, list)
}

// rollupFromRuns fills the rollup of a pull request the provider reported no checks for from the stored runs of its head commit, one check per run at its latest attempt.
// It adds no provider request and leaves a pull request with a rollup, or with no stored run, as it was.
func rollupFromRuns(list []model.PRSummary, runs []model.RunSummary) {
	bySHA := map[string]map[int64]model.RunSummary{}
	for _, rs := range runs {
		if rs.SHA == "" {
			continue
		}
		if bySHA[rs.SHA] == nil {
			bySHA[rs.SHA] = map[int64]model.RunSummary{}
		}
		if prev, ok := bySHA[rs.SHA][rs.ID]; !ok || rs.Attempt > prev.Attempt {
			bySHA[rs.SHA][rs.ID] = rs
		}
	}
	for i := range list {
		found := bySHA[list[i].HeadSHA]
		if list[i].Checks.Total > 0 || len(found) == 0 {
			continue
		}
		checks := make([]model.Check, 0, len(found))
		for _, rs := range found {
			checks = append(checks, model.Check{Name: rs.Workflow, Status: rs.Status, Conclusion: rs.Conclusion, RunID: rs.ID})
		}
		list[i].Checks = model.Rollup(checks)
	}
}

// PR serves one pull request with its checks.
func (s *Handlers) PR(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	number, err := strconv.Atoi(q.Get("number"))
	if err != nil || number <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid number")
		return
	}
	src := s.prSource(repo)
	if src == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	ctx := github.WithStale(r.Context())
	var pr model.PRSummary
	var checks []model.Check
	if d, ok := src.(model.PRDetailSource); ok {
		pr, checks, err = d.PullRequestDetail(ctx, repo, number)
		if err != nil {
			s.log.Warn("pull request failed", "repo", repo, "number", number, "err", err.Error())
			httpx.UpstreamProblem(s.now, w, r, err, "pull request unavailable")
			return
		}
	} else {
		if pr, err = src.PullRequest(ctx, repo, number); err != nil {
			s.log.Warn("pull request failed", "repo", repo, "number", number, "err", err.Error())
			httpx.UpstreamProblem(s.now, w, r, err, "pull request unavailable")
			return
		}
		if checks, err = src.Checks(ctx, repo, pr.HeadSHA, pr.Base); err != nil {
			s.log.Warn("checks failed", "repo", repo, "number", number, "err", err.Error())
			httpx.UpstreamProblem(s.now, w, r, err, "checks unavailable")
			return
		}
		pr.Checks = model.Rollup(checks)
	}
	httpx.WriteJSON(w, http.StatusOK, model.PRDetail{PR: pr, Runs: s.runsOfChecks(repo, checks), Checks: checks})
}

func (s *Handlers) runsOfChecks(repo string, checks []model.Check) []model.RunSummary {
	ids := map[int64]struct{}{}
	for _, c := range checks {
		if c.RunID != 0 {
			ids[c.RunID] = struct{}{}
		}
	}
	out := []model.RunSummary{}
	for _, rs := range s.deps.Hub.Runs(repo) {
		if _, ok := ids[rs.ID]; ok {
			out = append(out, rs)
		}
	}
	return out
}
