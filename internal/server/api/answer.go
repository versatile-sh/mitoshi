package api

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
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
