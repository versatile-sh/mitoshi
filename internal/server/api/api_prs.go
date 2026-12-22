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

const maxCursorLen = 512

func (s *Handlers) loadPRPage(w http.ResponseWriter, r *http.Request) (model.PRPage, bool) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return model.PRPage{}, false
	}
	state := q.Get("state")
	switch state {
	case "":
		state = model.PRStateOpen
	case model.PRStateOpen, model.PRStateClosed, "all":
	default:
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid state")
		return model.PRPage{}, false
	}
	limit, ok := httpx.IntParam(r, "limit", 30, 1, 100)
	cursor := q.Get("cursor")
	if !ok || len(cursor) > maxCursorLen {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit or cursor")
		return model.PRPage{}, false
	}
	src := s.prSource(repo)
	if src == nil {
		return model.PRPage{PRs: []model.PRSummary{}}, true
	}
	key := repo + "\x00" + state + "\x00" + strconv.Itoa(limit) + "\x00" + cursor
	if v, ok := s.cache.PRList.Get(key); ok {
		return v, true
	}
	ctx := github.WithStale(r.Context())
	var page model.PRPage
	var err error
	if ps, ok := src.(model.PRPageSource); ok {
		page, err = ps.PullRequestsPage(ctx, repo, state, limit, cursor)
	} else {
		page.PRs, err = src.PullRequests(ctx, repo, state, limit)
	}
	if err != nil {
		s.log.Warn("pull requests failed", "repo", repo, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull requests unavailable")
		return model.PRPage{}, false
	}
	if page.PRs == nil {
		page.PRs = []model.PRSummary{}
	}
	rollupFromRuns(page.PRs, s.deps.Hub.Runs(repo))
	s.cache.PRList.Put(key, page)
	return page, true
}

// PRs serves the pull request list of a repository.
func (s *Handlers) PRs(w http.ResponseWriter, r *http.Request) {
	if page, ok := s.loadPRPage(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, page.PRs)
	}
}

// PRsPage serves one page of the pull request list with has_more and the cursor of the next page.
func (s *Handlers) PRsPage(w http.ResponseWriter, r *http.Request) {
	if page, ok := s.loadPRPage(w, r); ok {
		httpx.WriteJSON(w, http.StatusOK, page)
	}
}

// PRCounts serves the real open, closed and all pull request totals of a repository.
func (s *Handlers) PRCounts(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	src, _ := s.prSource(repo).(model.PRCountSource)
	if src == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	if v, ok := s.cache.PRCounts.Get(repo); ok {
		httpx.WriteJSON(w, http.StatusOK, v)
		return
	}
	counts, err := src.PRCounts(github.WithStale(r.Context()), repo)
	if err != nil {
		s.log.Warn("pull request counts failed", "repo", repo, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull request counts unavailable")
		return
	}
	s.cache.PRCounts.Put(repo, counts)
	httpx.WriteJSON(w, http.StatusOK, counts)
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
	pr.Repo = repo
	httpx.WriteJSON(w, http.StatusOK, model.PRDetail{PR: pr, Runs: s.runsOfHead(ctx, src, pr, checks), Checks: checks})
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
