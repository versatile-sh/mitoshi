package server

import (
	"context"
	"strings"
	"time"
)

const (
	maxRateIdentities = 20
	rateScrapeBudget  = 5 * time.Second
)

func (s *Server) ciRates(ctx context.Context) map[string]int {
	if s.deps.Identity == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, rateScrapeBudget)
	defer cancel()
	out := map[string]int{}
	owners := map[string]struct{}{}
	for _, repo := range s.configRepos() {
		owner, _, _ := strings.Cut(repo, "/")
		if _, dup := owners[owner]; dup || len(owners) >= maxRateIdentities || ctx.Err() != nil {
			continue
		}
		owners[owner] = struct{}{}
		v := s.deps.Identity(ctx, repo)
		if v.Remaining == nil {
			continue
		}
		out[v.Name+" @"+owner] = *v.Remaining
	}
	return out
}
