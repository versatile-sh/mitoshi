package server

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	branchRefresh    = 10 * time.Minute
	branchLearnLimit = 300
)

// LearnDefaultBranches reads the default branch of each followed repository now and every ten minutes, so run classes use the real one.
func (s *Server) LearnDefaultBranches(ctx context.Context) {
	if s.deps.Branches == nil || s.deps.PRs == nil {
		return
	}
	s.learnDefaultBranches(ctx)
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

func (s *Server) learnDefaultBranches(ctx context.Context) {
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
