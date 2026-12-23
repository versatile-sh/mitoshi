package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/trail"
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
	ctx, end := trail.Joined(r.Context())
	defer end()
	out := []model.RepoSync{}
	for _, repo := range s.visibleRepos(r, false, org) {
		if st, found := s.syncFor(ctx, repo); found {
			st.Repo = repo
			if s.opt.Mode != core.ModeLocal {
				st.AllowURL, st.Words = "", ""
			}
			out = append(out, st)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type refresher interface {
	Refresh(ctx context.Context, repo string) (model.RepoSync, bool)
}

const (
	maxListsShown   = 1000
	refreshMaxRepos = 25
	refreshWorkers  = 8
	refreshTimeout  = 25 * time.Second
	listPatience    = 3 * time.Second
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
	var next time.Duration
	if pacer, ok := s.deps.Hub.(core.Pacer); ok {
		next = pacer.NextLook(repo, id, attempt)
	}
	httpx.WriteJSON(w, http.StatusOK, s.looked([]string{repo}, func(string) time.Duration { return next }))
}

func (s *Handlers) looked(repos []string, next func(repo string) time.Duration) []model.RepoSync {
	out := []model.RepoSync{}
	for _, repo := range repos {
		wait := next(repo)
		if st, found := s.syncOf(repo); found {
			st.Repo, st.NextS = repo, wait.Round(100*time.Millisecond).Seconds()
			out = append(out, st)
		}
	}
	return out
}

func (s *Handlers) lookAtLists(hub core.ListWatcher, repos []string, shown int) []model.RepoSync {
	if shown == 0 {
		return s.looked(repos, func(repo string) time.Duration { return hub.LookAtList(repo, 0) })
	}
	busy := 0
	for _, repo := range repos {
		if hub.GoesOn(repo) {
			busy++
		}
	}
	return s.looked(repos, func(repo string) time.Duration {
		if hub.GoesOn(repo) {
			return hub.LookAtList(repo, busy)
		}
		return hub.LookAtList(repo, max(shown, len(repos)))
	})
}

func (s *Handlers) lookAtEvery(w http.ResponseWriter, r *http.Request, hub core.ListWatcher, shown int) {
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos := slices.Clone(s.visibleRepos(r, false, org))
	if shown == 0 {
		repos = slices.DeleteFunc(repos, func(repo string) bool { return !hub.GoesOn(repo) })
	}
	var soonest model.RepoSync
	for _, st := range s.lookAtLists(hub, repos, shown) {
		if st.NextS > 0 && (soonest.NextS == 0 || st.NextS < soonest.NextS) {
			soonest.NextS = st.NextS
		}
	}
	httpx.WriteJSON(w, http.StatusOK, []model.RepoSync{soonest})
}

func (s *Handlers) refreshPull(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	number, err := strconv.Atoi(r.URL.Query().Get("pull"))
	if err != nil || number <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid number")
		return
	}
	src, looks := s.prSource(repo).(model.PRLooker)
	hub, paces := s.deps.Hub.(core.PullWatcher)
	if !looks || !paces {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTimeout)
	defer cancel()
	next, err := hub.LookAtPull(ctx, repo, number, func(ctx context.Context) (model.PRLook, error) { return src.LookAtPull(ctx, repo, number) })
	if err != nil {
		s.log.WarnContext(ctx, "look at a pull request failed", "repo", repo, "number", number, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull request unavailable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, s.looked([]string{repo}, func(string) time.Duration { return next }))
}

// Refresh asks GitHub once: for one run when an id is given, for one pull request with pull, else for the runs of the given repositories, with look only for those whose time has come.
// It answers how fresh these are; with no repo it lists the repositories again, at once and waiting a moment when a person pressed refresh, and with look it looks at every list of the organization and says when the next is due. Local mode only.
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
	if r.URL.Query().Has("pull") {
		s.refreshPull(w, r)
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
	if hub, ok := s.deps.Hub.(core.ListWatcher); ok && r.URL.Query().Has("look") {
		look, _ := strconv.Atoi(r.URL.Query().Get("look"))
		shown := min(look, maxListsShown)
		if len(repos) == 0 {
			s.lookAtEvery(w, r, hub, shown)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, s.lookAtLists(hub, repos, shown))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), refreshTimeout)
	defer cancel()
	if len(repos) == 0 && s.deps.Rediscover != nil {
		patient, done := context.WithTimeout(ctx, listPatience)
		s.deps.Rediscover(patient, answers.Pressed(r))
		done()
	}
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
