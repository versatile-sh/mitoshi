package live

import (
	"context"
	"reflect"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type configured interface{ ConfigDigest() string }

func (p *Poller) outdated(v model.RunView) bool {
	c, ok := p.v.(configured)
	return ok && !v.Analysis.Unread() && v.Analysis.Config != c.ConfigDigest()
}

// remake returns v, or the view of w made again from what is held of its run when v was made under other settings.
// While w is being read it returns v: that read makes the view again.
func (p *Poller) remake(ctx context.Context, r *repoState, w *watch, v model.RunView) model.RunView {
	if !p.outdated(v) || !w.fetch.TryLock() {
		return v
	}
	defer w.fetch.Unlock()
	if err := p.fetchWatch(trail.Without(ctx), r, w, modeKnown); err != nil {
		p.noteError(r, err)
		return v
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return w.view
}

func (p *Poller) remakeSeen(ctx context.Context, r *repoState) {
	r.mu.Lock()
	seen := map[int64]bool{}
	for s := range r.subs {
		seen[s.id] = true
	}
	var ws []*watch
	for k, w := range r.watches {
		if seen[k.id] && w.has && p.outdated(w.view) {
			ws = append(ws, w)
		}
	}
	r.mu.Unlock()
	for _, w := range ws {
		if err := p.refreshWatch(github.WithHeld(ctx), r, w, modeKnown); err != nil {
			p.report(err)
		}
	}
}

func (p *Poller) retallyLocked(r *repoState, now model.RunSummary) []model.RunSummary {
	i := slices.IndexFunc(r.runs, func(old model.RunSummary) bool { return old.RunRef == now.RunRef })
	if i < 0 {
		return nil
	}
	row := r.runs[i]
	row.Findings, row.TopSeverity, row.CostUSD = now.Findings, now.TopSeverity, now.CostUSD
	if reflect.DeepEqual(row, r.runs[i]) {
		return nil
	}
	rows := slices.Clone(r.runs)
	rows[i] = row
	r.runs, r.runsRev = rows, p.nextRunsRev(r, rows)
	p.publish(r, p.event(model.EventRuns, r.runsRev, nil, rows))
	return rows
}
