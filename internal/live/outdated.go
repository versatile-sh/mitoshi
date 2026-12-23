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

func (p *Poller) remake(ctx context.Context, r *repoState, w *watch, v model.RunView) model.RunView {
	if !p.outdated(v) {
		return v
	}
	if !w.fetch.try() {
		return p.anew(ctx, r, v)
	}
	defer w.fetch.give()
	if err := p.fetchWatch(trail.Without(ctx), r, w, modeKnown); err != nil {
		p.noteError(r, err)
		return v
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return w.view
}

func (p *Poller) anew(ctx context.Context, r *repoState, v model.RunView) model.RunView {
	now, err := p.v.View(trail.Without(ctx), v.Run)
	if err != nil {
		p.noteError(r, err)
		return v
	}
	now.Rev = v.Rev
	return now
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

func sameRow(now, before model.RunSummary) bool {
	if !endedRow(now) {
		now.DurationS = before.DurationS
		if now.CostUSD != nil && before.CostUSD != nil {
			now.CostUSD = before.CostUSD
		}
		if now.MaxQueueS != nil && before.MaxQueueS != nil {
			now.MaxQueueS = before.MaxQueueS
		}
	}
	return reflect.DeepEqual(now, before)
}

func (r *repoState) movedLocked(rows []model.RunSummary) {
	if !r.hasRuns || !slices.EqualFunc(rows, r.runs, sameButProgress) {
		r.moves.n++
	}
}

func sameButProgress(now, before model.RunSummary) bool {
	if !endedRow(now) && !endedRow(before) {
		now.JobsDone, now.JobsTotal, now.DurationS = before.JobsDone, before.JobsTotal, before.DurationS
		now.QueueS, now.MaxQueueS, now.CostUSD = before.QueueS, before.MaxQueueS, before.CostUSD
		now.Findings, now.TopSeverity = before.Findings, before.TopSeverity
	}
	return sameRow(now, before)
}

func (p *Poller) retallyLocked(r *repoState, now model.RunSummary, asked bool) []model.RunSummary {
	i := slices.IndexFunc(r.runs, func(old model.RunSummary) bool { return old.ID == now.ID })
	if i < 0 {
		return nil
	}
	row := r.runs[i]
	switch {
	case asked && (now.Attempt > row.Attempt || now.Attempt == row.Attempt && !endedRow(row)):
		row = now
	case now.RunRef != row.RunRef:
		return nil
	default:
		row.Findings, row.TopSeverity, row.CostUSD = now.Findings, now.TopSeverity, now.CostUSD
	}
	if sameRow(row, r.runs[i]) {
		return nil
	}
	rows := slices.Clone(r.runs)
	rows[i] = row
	r.movedLocked(rows)
	r.runs, r.runsRev = rows, p.nextRunsRev(r, rows)
	p.publish(r, p.event(model.EventRuns, r.runsRev, nil, rows))
	return rows
}
