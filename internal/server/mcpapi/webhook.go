package mcpapi

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

type sourcer interface {
	Sources() []live.SourceInfo
}

func (b *mcpBackend) readable(repo string, more ...rbac.Action) bool {
	if b.s.opt.Auth == nil {
		return b.s.repos.Allows(repo)
	}
	code, _ := b.s.G.CheckWith(b.r, repo, false, append([]rbac.Action{rbac.ActionReadRuns}, more...)...)
	return code == 0
}

func (b *mcpBackend) WebhookHealth(_ context.Context, repo string) ([]model.WebhookHealth, error) {
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
			return nil, err
		}
	}
	sp, ok := b.s.deps.Hub.(sourcer)
	if !ok {
		return []model.WebhookHealth{}, nil
	}
	var in []live.SourceInfo
	for _, s := range sp.Sources() {
		if sources.IsLocalRepo(s.Repo) || repo != "" && s.Repo != repo {
			continue
		}
		in = append(in, s)
	}
	rows := b.s.health.Build(in, func(r string) bool { return repo != "" || b.readable(r) })
	if repo == "" {
		repos := make([]string, 0, len(rows))
		for _, r := range rows {
			repos = append(repos, r.Repo)
		}
		b.noteReads(repos)
	}
	return rows, nil
}
