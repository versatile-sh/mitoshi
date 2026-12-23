package live

import (
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Covers reports whether the list of repo holds every run created since that time: it goes back further, or GitHub has no more runs than it holds.
func (p *Poller) Covers(repo string, since time.Time) bool {
	r := p.repo(repo)
	if r == nil || p.shared != nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.hasRuns && (len(r.runs) < p.listLimit() || slices.ContainsFunc(r.runs, func(row model.RunSummary) bool { return row.CreatedAt.Before(since) }))
}
