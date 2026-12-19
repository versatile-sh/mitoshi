package api

import (
	"context"
	"strings"
	"time"
)

const maxRateIdentities = 20

const rateScrapeBudget = 5 * time.Second

// CiRates reports the remaining rate budget of each GitHub identity.
func (s *Handlers) CiRates(ctx context.Context) map[string]int {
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
		name, remaining := s.deps.Identity(ctx, repo)
		if remaining == nil {
			continue
		}
		out[name+" @"+owner] = *remaining
	}
	return out
}
