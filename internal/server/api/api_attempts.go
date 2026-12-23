package api

import (
	"net/http"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	attemptListCap   = 20
	attemptFetchPool = 4
)

// RunAttempts serves every attempt of a run, newest first, capped at the latest twenty.
func (s *Handlers) RunAttempts(w http.ResponseWriter, r *http.Request) {
	repo, id, _, ok := RunParams(w, r, httpx.PlainFail)
	if !ok || !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	out := model.RunAttempts{Attempts: []model.RunAttempt{}}
	if s.deps.Source == nil {
		httpx.WriteJSON(w, http.StatusOK, out)
		return
	}
	ctx := github.WithoutJobs(r.Context())
	latest, err := s.deps.Source.GetRun(ctx, repo, id, 0)
	if err != nil {
		s.log.WarnContext(ctx, "run attempts failed", "repo", repo, "run", id, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "run unavailable")
		return
	}
	out.Attempts = append(out.Attempts, model.AttemptOf(latest))
	first := max(latest.Attempt-attemptListCap+1, 1)
	earlier := make([]*model.RunAttempt, max(latest.Attempt-first, 0))
	sem := make(chan struct{}, attemptFetchPool)
	var wg sync.WaitGroup
	for i := range earlier {
		n := latest.Attempt - 1 - i
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			run, err := s.deps.Source.GetRun(ctx, repo, id, n)
			if err != nil {
				s.log.Debug("run attempt skipped", "repo", repo, "run", id, "attempt", n, "err", err.Error())
				return
			}
			a := model.AttemptOf(run)
			a.Attempt = n
			earlier[i] = &a
		}()
	}
	wg.Wait()
	for _, a := range earlier {
		if a != nil {
			out.Attempts = append(out.Attempts, *a)
		}
	}
	out.Freshness = freshness(ctx)
	httpx.WriteJSON(w, http.StatusOK, out)
}
