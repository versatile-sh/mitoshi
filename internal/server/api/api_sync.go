package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

type syncReader interface {
	Sync(repo string) (model.RepoSync, bool)
}

func (s *Handlers) syncOf(repo string) (model.RepoSync, bool) {
	reader, ok := s.deps.Hub.(syncReader)
	if !ok {
		return model.RepoSync{}, false
	}
	return reader.Sync(repo)
}

type syncTeller interface {
	SyncFor(ctx context.Context, repo string) (model.RepoSync, bool)
}

func (s *Handlers) syncFor(ctx context.Context, repo string) (model.RepoSync, bool) {
	if hub, ok := s.deps.Hub.(syncTeller); ok {
		return hub.SyncFor(ctx, repo)
	}
	return s.syncOf(repo)
}

// Sync serves, per visible repository, when its stored runs were last refreshed from GitHub and whether the first refresh is still pending; it never calls GitHub.
func (s *Handlers) Sync(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	out := []model.RepoSync{}
	for _, repo := range s.visibleRepos(r, false, org) {
		if st, found := s.syncFor(r.Context(), repo); found {
			st.Repo = repo
			out = append(out, st)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type refresher interface {
	Refresh(ctx context.Context, repo string) (model.RepoSync, bool)
}

const (
	refreshMaxRepos = 25
	refreshWorkers  = 8
	refreshTimeout  = 25 * time.Second
)

func (s *Handlers) refreshRun(w http.ResponseWriter, r *http.Request, hub core.RunRefresher) {
	repo, id, attempt, ok := RunParams(w, r, httpx.PlainFail)
	if !ok || !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTimeout)
	defer cancel()
	if answers.Pressed(r) {
		ctx = github.WithAsk(ctx)
	}
	if _, err := hub.RefreshRun(ctx, repo, id, attempt); err != nil {
		s.log.WarnContext(ctx, "refresh of a run failed", "repo", repo, "run", id, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "run unavailable")
		return
	}
	out := []model.RepoSync{}
	if st, found := s.syncOf(repo); found {
		st.Repo = repo
		out = append(out, st)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Refresh asks GitHub once, for one run when an id is given and else for the runs of the given repositories, and answers how fresh these repositories are; with no repo it re-runs repository discovery. Local mode only.
func (s *Handlers) Refresh(w http.ResponseWriter, r *http.Request) {
	reader, ok := s.deps.Hub.(refresher)
	if s.opt.Mode != core.ModeLocal || !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "refresh is available on a local server only")
		return
	}
	if hub, ok := s.deps.Hub.(core.RunRefresher); ok && r.URL.Query().Has("id") {
		s.refreshRun(w, r, hub)
		return
	}
	var repos []string
	for _, v := range r.URL.Query()["repo"] {
		repos = append(repos, strings.Split(v, ",")...)
	}
	if len(repos) > refreshMaxRepos {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "too many repositories")
		return
	}
	for _, repo := range repos {
		if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
			return
		}
	}
	if len(repos) == 0 && s.deps.Rediscover != nil {
		s.deps.Rediscover()
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTimeout)
	defer cancel()
	out := make([]model.RepoSync, len(repos))
	found := make([]bool, len(repos))
	var wg sync.WaitGroup
	sem := make(chan struct{}, refreshWorkers)
	for i, repo := range repos {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[i], found[i] = reader.Refresh(ctx, repo)
			out[i].Repo = repo
		}()
	}
	wg.Wait()
	res := make([]model.RepoSync, 0, len(repos))
	for i := range out {
		if found[i] {
			res = append(res, out[i])
		}
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
