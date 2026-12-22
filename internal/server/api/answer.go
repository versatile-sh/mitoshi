package api

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func freshness(ctx context.Context) model.Freshness {
	at, checks := trail.Age(ctx)
	if at.IsZero() {
		return model.Freshness{Reading: checks}
	}
	return model.Freshness{At: &at, Reading: checks}
}

// runs returns the stored runs of repo for the answer under ctx; a hub that reads on demand looks behind the answer for newer ones.
func (s *Handlers) runs(ctx context.Context, repo string) []model.RunSummary {
	if hub, ok := s.deps.Hub.(core.Lister); ok {
		return hub.List(ctx, repo)
	}
	return s.deps.Hub.Runs(repo)
}
