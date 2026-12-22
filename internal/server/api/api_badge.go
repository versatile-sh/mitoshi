package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/badge"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
)

const (
	badgeTTL        = time.Minute
	badgeVerdictTTL = 10 * time.Minute
	badgeTimeout    = 5 * time.Second
	badgeCSP        = "default-src 'none'; sandbox"
)

type badgeReads struct {
	turn  chan struct{}
	shown *memo.Cache[e2estats.Verdict]
	runs  *memo.Cache[e2estats.Verdict]
}

func newBadgeReads(now func() time.Time) *badgeReads {
	return &badgeReads{turn: make(chan struct{}, 1), shown: memo.NewCache[e2estats.Verdict](badgeTTL, now), runs: memo.NewCache[e2estats.Verdict](badgeVerdictTTL, now)}
}

func (s *Handlers) mountBadge(mux httpx.Router) {
	mux.HandleFunc("GET /badge/{owner}/{file}", s.Badge)
	mux.HandleFunc("GET /badge/", s.Badge)
}

// Badge serves the picture of how the newest browser tests of a repository ended, to anybody: it is the one read of results that asks for no login.
// Only a repository the configuration lists has one. Everything else gets the same 404, and a name that is not listed says unknown, both without a read.
func (s *Handlers) Badge(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	name, picture := strings.CutSuffix(r.PathValue("file"), ".svg")
	repo := r.PathValue("owner") + "/" + name
	open := s.opt.Actions.BadgeFor(repo)
	if !picture || open == nil || !s.repos.Allows(repo) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	var v e2estats.Verdict
	q := r.URL.Query()
	if workflow, branch, ok := open.Names(q.Get("workflow"), q.Get("branch")); ok {
		reach.AddRepo(r.Context(), open.Repo)
		v = s.badgeVerdict(r.Context(), open.Repo, workflow, branch)
	}
	svg := badge.SVG(v.Passed, v.Failed)
	sum := sha256.Sum256(svg)
	h.Set("Content-Type", "image/svg+xml; charset=utf-8")
	h.Set("Content-Security-Policy", badgeCSP)
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(svg))
}

func (s *Handlers) badgeVerdict(ctx context.Context, repo, workflow, branch string) e2estats.Verdict {
	key := strings.Join([]string{repo, workflow, branch}, "\x00")
	if v, ok := s.badges.shown.Get(key); ok {
		return v
	}
	wait, stop := context.WithTimeout(ctx, badgeTimeout)
	defer stop()
	select {
	case s.badges.turn <- struct{}{}:
		defer func() { <-s.badges.turn }()
	case <-wait.Done():
		return e2estats.Verdict{}
	}
	if v, ok := s.badges.shown.Get(key); ok {
		return v
	}
	read, cancel := context.WithTimeout(context.WithoutCancel(ctx), badgeTimeout)
	defer cancel()
	v, err := s.newestVerdict(read, repo, workflow, branch)
	if err != nil {
		s.log.Warn("badge without a result", "repo", repo, "err", err.Error())
	}
	s.badges.shown.Put(key, v)
	return v
}

func (s *Handlers) newestVerdict(ctx context.Context, repo, workflow, branch string) (e2estats.Verdict, error) {
	run, found, err := s.e2e.Newest(ctx, repo, workflow, branch)
	if err != nil || !found {
		return e2estats.Verdict{}, err
	}
	key := run.Repo + "#" + strconv.FormatInt(run.RunID, 10) + "#" + strconv.Itoa(run.RunAttempt)
	v, ok := s.badges.runs.Get(key)
	if !ok {
		if v, err = s.e2e.Verdict(ctx, run); err != nil {
			return e2estats.Verdict{}, err
		}
		s.badges.runs.Put(key, v)
	}
	if s.overtaken(run, v, branch) {
		return e2estats.Verdict{}, nil
	}
	return v, nil
}

func (s *Handlers) overtaken(run model.E2ERunSummary, v e2estats.Verdict, branch string) bool {
	if h, ok := s.deps.Hub.(syncReader); ok {
		if state, known := h.Sync(run.Repo); !known || state.Stored == 0 {
			return false
		}
	}
	return slices.ContainsFunc(s.deps.Hub.Runs(run.Repo), func(rs model.RunSummary) bool {
		if !strings.EqualFold(rs.Workflow, run.Workflow) || rs.ID < run.RunID || rs.ID == run.RunID && rs.Attempt <= run.RunAttempt {
			return false
		}
		class := s.RefOf(run.Repo, rs)
		if class == model.RefPR || branch == "" && class != model.RefDefault || branch != "" && rs.Branch != branch {
			return false
		}
		switch model.CheckState(model.Check{Status: rs.Status, Conclusion: rs.Conclusion}) {
		case "success":
			return !v.Passed
		case "failure":
			return true
		}
		return false
	})
}

type badgeView struct {
	Repo      string   `json:"repo"`
	Branches  []string `json:"branches"`
	Workflows []string `json:"workflows"`
}

func (s *Handlers) badgeViews(ac *config.Config, readable func(repo string) bool) []badgeView {
	var out []badgeView
	for _, b := range ac.Badges {
		if s.repos.Allows(b.Repo) && readable(b.Repo) {
			out = append(out, badgeView(b))
		}
	}
	return out
}
