package live

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func (p *Poller) viewAhead(ctx context.Context, r *repoState, id int64, attempt int) (model.RunView, error) {
	w := p.knownWatch(r, id, attempt)
	v, held := p.heldView(r, w, attempt, true)
	r.mu.Lock()
	overtaken := held && r.overtakenLocked(w.key, v.Run)
	r.mu.Unlock()
	if !held || overtaken || p.outdated(v) {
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
	if p.unlistedLocked(r) {
		ahead.Miss(ctx)
		return nil
	}
	piece := listPieceFor(ctx, r.name)
	trail.Used(ctx, piece, r.syncedAt)
	if r.looking {
		trail.Checking(ctx, piece)
	}
	return r.runs
}
