package api

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const branchRefresh = 10 * time.Minute

const branchLearnLimit = 300

// LearnDefaultBranches reads the default branch of each followed repository now and, unless this is an on-demand local server, every ten minutes.
func (s *Handlers) LearnDefaultBranches(ctx context.Context) {
	if s.deps.Branches == nil || s.deps.PRs == nil {
		return
	}
	s.learnDefaultBranches(ctx)
	if s.onDemand() {
		return
	}
	tick := time.NewTicker(branchRefresh)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.learnDefaultBranches(ctx)
		}
	}
}

func (s *Handlers) learnDefaultBranches(ctx context.Context) {
	ctx = github.WithStale(ctx)
	for i, repo := range s.configRepos() {
		src := s.prSource(repo)
		if i >= branchLearnLimit || ctx.Err() != nil {
			return
		}
		if src == nil || !httpx.ValidRepo(repo) {
			continue
		}
		if b, err := src.DefaultBranch(ctx, repo); err == nil {
			s.deps.Branches.Set(repo, b)
		}
	}
}

func (s *Handlers) onDemand() bool {
	return s.opt.Mode == core.ModeLocal && s.opt.Actions != nil && s.opt.Actions.Polling.SyncMode() == config.SyncOnDemand
}
