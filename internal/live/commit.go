package live

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func commitPiece(repo, sha string) string {
	return "commit|" + strings.ToLower(repo) + "@" + strings.ToLower(sha)
}

// CommitRuns returns what is known here of the runs of one commit, each at its latest attempt: what events told and open pages read.
// It asks GitHub nothing, and the answer under ctx is read again when one of them goes on.
func (p *Poller) CommitRuns(ctx context.Context, repo, sha string) []model.Run {
	r := p.repo(repo)
	if r == nil || sha == "" {
		return nil
	}
	trail.Used(ctx, commitPiece(repo, sha), p.now())
	found := map[int64]model.Run{}
	add := func(run model.Run) {
		if !strings.EqualFold(run.SHA, sha) {
			return
		}
		old, ok := found[run.ID]
		switch {
		case !ok || run.Attempt > old.Attempt:
			found[run.ID] = run
		case run.Attempt == old.Attempt:
			found[run.ID] = forward(old, run)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, run := range r.known {
		add(run)
	}
	for _, w := range r.watches {
		if w.has {
			add(w.run)
		}
	}
	return slices.SortedFunc(maps.Values(found), func(a, b model.Run) int { return cmp.Compare(a.ID, b.ID) })
}

func (p *Poller) tellCommit(r *repoState, sha string) {
	if sha != "" {
		p.tellSoon(r, commitPiece(r.name, sha), toldGap)
	}
}

func (p *Poller) tellView(r *repoState, w *watch, turned bool) {
	p.tellSoon(r, viewPiece(r.name, w.key), toldGapView)
	if turned {
		p.tellSoon(r, turnPiece(r.name, w.key), toldGapView)
	}
}

func (p *Poller) tellList(r *repoState) {
	gap := toldGapTeam
	if p.onDemand(r) {
		gap = toldGap
	}
	p.tellSoon(r, listPiece(r.name), gap)
}

func (p *Poller) tellSoon(r *repoState, piece string, gap time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, telling := r.telling[piece]; telling {
		r.telling[piece] = true
		return
	}
	if p.later(func(ctx context.Context) { p.tellOn(ctx, r, piece, gap) }) {
		r.telling[piece] = true
	}
}

func (p *Poller) tellOn(ctx context.Context, r *repoState, piece string, gap time.Duration) {
	for {
		r.mu.Lock()
		more := r.telling[piece] && ctx.Err() == nil
		r.telling[piece] = false
		if !more {
			delete(r.telling, piece)
		}
		r.mu.Unlock()
		if !more {
			return
		}
		p.checked(context.Background(), r.name, piece, trail.Changed)
		p.rest(ctx, gap)
	}
}
