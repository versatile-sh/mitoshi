package live

import (
	"context"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func (p *Poller) viewAhead(ctx context.Context, r *repoState, id int64, attempt int) (model.RunView, error) {
	w := p.knownWatch(r, id, attempt)
	v, held := p.heldView(r, w, attempt, true)
	if !held || p.outdated(v) {
		ahead.Miss(ctx)
		return model.RunView{}, ahead.ErrNotHeld
	}
	p.lookBehind(ctx, r, w, attempt)
	return v, nil
}

func (p *Poller) listAhead(ctx context.Context, repo string) []model.RunSummary {
	r := p.repo(repo)
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.unlistedLocked(p.now()) {
		ahead.Miss(ctx)
		return nil
	}
	trail.Used(ctx, listPiece(r.name), r.syncedAt)
	if r.looking {
		trail.Checking(ctx, listPiece(r.name))
	}
	return slices.Clone(r.runs)
}

func (r *repoState) unlistedLocked(now time.Time) bool {
	return !r.hasRuns && (r.actions != actionsNone || r.actionsDueLocked(now))
}
