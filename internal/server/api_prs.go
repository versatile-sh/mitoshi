package server

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	apiCacheTTL     = 30 * time.Second
	apiCacheEntries = 512
)

type cacheEntry[V any] struct {
	v     V
	until time.Time
}

type ttlCache[V any] struct {
	mu  sync.Mutex
	ttl time.Duration
	now func() time.Time
	m   map[string]cacheEntry[V]
}

func newTTLCache[V any](ttl time.Duration, now func() time.Time) *ttlCache[V] {
	return &ttlCache[V]{ttl: ttl, now: now, m: map[string]cacheEntry[V]{}}
}

func (c *ttlCache[V]) get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || !c.now().Before(e.until) {
		var zero V
		return zero, false
	}
	return e.v, true
}

func (c *ttlCache[V]) dropWhere(match func(key string) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if match(k) {
			delete(c.m, k)
		}
	}
}

func (c *ttlCache[V]) put(key string, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= apiCacheEntries {
		now := c.now()
		for k, e := range c.m {
			if !now.Before(e.until) {
				delete(c.m, k)
			}
		}
		for k := range c.m {
			if len(c.m) < apiCacheEntries {
				break
			}
			delete(c.m, k)
		}
	}
	c.m[key] = cacheEntry[V]{v: v, until: c.now().Add(c.ttl)}
}

func (s *Server) dropPRCache(repo string) {
	s.prList.dropWhere(func(key string) bool {
		name, _, _ := strings.Cut(key, "\x00")
		return strings.EqualFold(name, repo)
	})
}

func (s *Server) prSource(repo string) model.PRSource {
	if s.deps.PRs == nil || (s.opt.LocalRuns && isLocalRepo(repo)) {
		return nil
	}
	return s.deps.PRs
}

func (s *Server) handlePRs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.authorize(w, r, repo, ActionReadRuns) {
		return
	}
	state := q.Get("state")
	switch state {
	case "":
		state = model.PRStateOpen
	case model.PRStateOpen, model.PRStateClosed, "all":
	default:
		writeProblem(w, r, http.StatusBadRequest, "invalid state")
		return
	}
	limit, ok := intParam(r, "limit", 30, 1, 100)
	if !ok {
		writeProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	src := s.prSource(repo)
	if src == nil {
		writeJSON(w, http.StatusOK, []model.PRSummary{})
		return
	}
	key := repo + "\x00" + state + "\x00" + strconv.Itoa(limit)
	if v, ok := s.prList.get(key); ok {
		writeJSON(w, http.StatusOK, v)
		return
	}
	list, err := src.PullRequests(github.WithStale(r.Context()), repo, state, limit)
	if err != nil {
		s.log.Warn("pull requests failed", "repo", repo, "err", err.Error())
		s.upstreamProblem(w, r, err, "pull requests unavailable")
		return
	}
	if list == nil {
		list = []model.PRSummary{}
	}
	s.prList.put(key, list)
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handlePR(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.authorize(w, r, repo, ActionReadRuns) {
		return
	}
	number, err := strconv.Atoi(q.Get("number"))
	if err != nil || number <= 0 {
		writeProblem(w, r, http.StatusBadRequest, "invalid number")
		return
	}
	src := s.prSource(repo)
	if src == nil {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	ctx := github.WithStale(r.Context())
	var pr model.PRSummary
	var checks []model.Check
	if d, ok := src.(model.PRDetailSource); ok {
		pr, checks, err = d.PullRequestDetail(ctx, repo, number)
		if err != nil {
			s.log.Warn("pull request failed", "repo", repo, "number", number, "err", err.Error())
			s.upstreamProblem(w, r, err, "pull request unavailable")
			return
		}
	} else {
		if pr, err = src.PullRequest(ctx, repo, number); err != nil {
			s.log.Warn("pull request failed", "repo", repo, "number", number, "err", err.Error())
			s.upstreamProblem(w, r, err, "pull request unavailable")
			return
		}
		if checks, err = src.Checks(ctx, repo, pr.HeadSHA, pr.Base); err != nil {
			s.log.Warn("checks failed", "repo", repo, "number", number, "err", err.Error())
			s.upstreamProblem(w, r, err, "checks unavailable")
			return
		}
		pr.Checks = model.Rollup(checks)
	}
	writeJSON(w, http.StatusOK, model.PRDetail{PR: pr, Runs: s.runsOfChecks(repo, checks), Checks: checks})
}

func (s *Server) runsOfChecks(repo string, checks []model.Check) []model.RunSummary {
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
