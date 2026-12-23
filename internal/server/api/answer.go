package api

import (
	"context"
	"math"
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/fleet/figures"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func freshness(ctx context.Context) model.Freshness {
	at, checks := trail.Age(ctx)
	if at.IsZero() {
		return model.Freshness{Reading: checks}
	}
	return model.Freshness{At: &at, Reading: checks}
}

func (s *Handlers) runs(ctx context.Context, repo string) []model.RunSummary {
	if hub, ok := s.deps.Hub.(core.Lister); ok {
		return hub.List(ctx, repo)
	}
	return s.deps.Hub.Runs(repo)
}

func (s *Handlers) listed(ctx context.Context, w http.ResponseWriter, repos ...string) {
	hub, ok := s.deps.Hub.(core.FirstReader)
	if !ok || ahead.Is(ctx) {
		return
	}
	hub.AwaitRuns(ctx, repos)
	why, wait := "", 0
	for _, repo := range repos {
		reason, again := hub.Unread(repo)
		if reason == "" {
			continue
		}
		in := 0
		if !again.IsZero() {
			in = max(int(math.Ceil(again.Sub(s.now()).Seconds())), 1)
		}
		if why == "" || in > 0 && (wait == 0 || in < wait) {
			why, wait = reason, in
		}
	}
	if why == "" {
		return
	}
	w.Header().Set(answers.UnreadHeader, why)
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
	}
}

func (s *Handlers) unreadOf(repo string) string {
	hub, ok := s.deps.Hub.(core.FirstReader)
	if !ok {
		return ""
	}
	why, _ := hub.Unread(repo)
	return why
}

func (s *Handlers) lend(ctx context.Context, repos []string) []figures.List {
	ctx, end := trail.Joined(ctx)
	defer end()
	hub, lends := s.deps.Hub.(core.Lender)
	out := make([]figures.List, len(repos))
	for i, repo := range repos {
		if lends {
			out[i].Runs, out[i].Full = hub.Lend(ctx, repo)
		} else {
			out[i].Runs = s.runs(ctx, repo)
		}
	}
	return out
}
