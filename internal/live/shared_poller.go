package live

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
)

func (p *Poller) provider() string {
	if p.opt.Source != nil {
		return p.opt.Source.Provider()
	}
	return "github"
}

func (p *Poller) follower() bool { return p.shared != nil && !p.shared.Leading() }

func (p *Poller) listLimit() int {
	if p.shared != nil {
		return storedRunsLimit
	}
	return p.opt.Limit
}

func (p *Poller) report(err error) {
	if err != nil && p.opt.OnError != nil {
		p.opt.OnError("store", err)
	}
}

func (p *Poller) nextRunsRev(r *repoState, rows []model.RunSummary) int64 {
	rev := r.runsRev + 1
	if p.shared == nil {
		return rev
	}
	for _, row := range rows {
		rev = max(rev, p.shared.Rev(row.RunRef))
	}
	return rev
}

func (p *Poller) nextViewRev(w *watch, ref model.RunRef) int64 {
	rev := w.rev + 1
	if p.shared != nil {
		rev = max(rev, p.shared.Rev(ref))
	}
	return rev
}

func (p *Poller) reload(ctx context.Context, r *repoState) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sharedTimeout)
	defer cancel()
	runs, err := p.shared.runs.ListRuns(ctx, r.name, model.ListOptions{Limit: storedRunsLimit})
	if err != nil {
		p.report(err)
		return
	}
	p.listed(r, runs)
}

func (p *Poller) stored(r *repoState, ref model.RunRef) (model.Run, bool) {
	if p.shared == nil {
		return model.Run{}, false
	}
	ref.Provider = p.provider()
	ref.Repo = r.name
	run, _, ok, err := p.shared.Load(context.Background(), ref)
	p.report(err)
	run.Repo = r.name
	return run, ok && err == nil
}

func (p *Poller) settle(r *repoState, run model.Run) model.Run {
	if p.shared == nil {
		return run
	}
	w, err := p.shared.Put(context.Background(), run)
	if err != nil {
		p.report(err)
		return run
	}
	if w.Applied && len(run.Jobs) > 0 {
		return run
	}
	if stored, ok := p.stored(r, run.RunRef); ok {
		return stored
	}
	return run
}

func (p *Poller) onRun(ctx context.Context, ev bus.Event) {
	r := p.repo(ev.Repo)
	if r == nil {
		return
	}
	id, err := strconv.ParseInt(ev.RunID, 10, 64)
	if err != nil {
		return
	}
	attempt, _ := strconv.Atoi(ev.ID)
	ref := model.RunRef{Provider: p.provider(), Repo: r.name, ID: id, Attempt: attempt}
	if ev.Rev <= p.shared.Rev(ref) {
		return
	}
	run, _, ok, err := p.shared.Load(ctx, ref)
	if err != nil {
		p.report(err)
		return
	}
	if ok {
		p.applyStored(ctx, r, run)
	}
}

func (p *Poller) applyStored(ctx context.Context, r *repoState, run model.Run) {
	run.Repo = r.name
	r.mu.Lock()
	old, known := r.knownRunLocked(run.RunRef)
	rows := p.applyLocked(r, run)
	var ws []*watch
	for k, w := range r.watches {
		if k.id == run.ID && w.has {
			ws = append(ws, w)
		}
	}
	r.mu.Unlock()
	p.finishHook(r, run.SHA, rows, !known || !sameEnds(old, run))
	if p.follower() {
		for _, w := range ws {
			if err := p.refreshWatch(ctx, r, w, modeLight); err != nil {
				p.report(err)
			}
		}
	}
}

func (p *Poller) resync(ctx context.Context) {
	p.mu.RLock()
	repos := make([]*repoState, 0, len(p.repos))
	for _, r := range p.repos {
		repos = append(repos, r)
	}
	p.mu.RUnlock()
	for _, r := range repos {
		p.reload(ctx, r)
		r.mu.Lock()
		var refs []model.RunRef
		for _, w := range r.watches {
			if w.has {
				refs = append(refs, w.run.RunRef)
			}
		}
		r.mu.Unlock()
		for _, ref := range refs {
			run, _, ok, err := p.shared.Load(ctx, ref)
			if err != nil {
				p.report(err)
				continue
			}
			if ok {
				p.applyStored(ctx, r, run)
			}
		}
	}
}

func (p *Poller) onLeaderHint(ev bus.Event) {
	if !p.shared.Leading() {
		return
	}
	r := p.repo(ev.Repo)
	if r == nil {
		return
	}
	if ev.Kind == kindHook {
		r.mu.Lock()
		r.lastHook = p.now()
		r.mu.Unlock()
		return
	}
	id, _ := strconv.ParseInt(ev.RunID, 10, 64)
	p.touchLocal(r, id)
}

func (p *Poller) sweep() {
	if !p.follower() {
		return
	}
	p.mu.RLock()
	repos := make([]*repoState, 0, len(p.repos))
	for _, r := range p.repos {
		repos = append(repos, r)
	}
	p.mu.RUnlock()
	for _, r := range repos {
		p.expire(r)
	}
}

func (p *Poller) refreshDirty(r *repoState) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*sharedTimeout)
	defer cancel()
	r.mu.Lock()
	var ws []*watch
	for _, w := range r.watches {
		if w.has && w.dirty {
			ws = append(ws, w)
		}
	}
	r.mu.Unlock()
	for _, w := range ws {
		if err := p.refreshWatch(ctx, r, w, modeLight); err != nil {
			p.report(err)
		}
	}
}

type memClaims struct {
	mu   sync.Mutex
	seen map[model.RunRef]struct{}
}

func (m *memClaims) claim(ref model.RunRef) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.seen[ref]; ok {
		return false
	}
	if m.seen == nil || len(m.seen) >= maxClaims {
		m.seen = map[model.RunRef]struct{}{}
	}
	m.seen[ref] = struct{}{}
	return true
}

func (p *Poller) claim(ref model.RunRef) bool {
	if p.shared == nil || p.shared.claims == nil {
		return p.claims.claim(ref)
	}
	ctx, cancel := context.WithTimeout(context.Background(), sharedTimeout)
	defer cancel()
	won, err := p.shared.claims.Claim(ctx, ref)
	if err != nil {
		p.report(err)
		return true
	}
	return won
}

func (p *Poller) sweepCompleted(ctx context.Context, window time.Duration) {
	if !p.reports() || p.v == nil {
		return
	}
	p.mu.RLock()
	repos := make([]*repoState, 0, len(p.repos))
	for _, r := range p.repos {
		repos = append(repos, r)
	}
	p.mu.RUnlock()
	cutoff := p.now().Add(-window)
	for _, r := range repos {
		if ctx.Err() != nil {
			return
		}
		runs, err := p.shared.runs.ListRuns(ctx, r.name, model.ListOptions{Status: string(model.StatusCompleted), Limit: storedRunsLimit})
		if err != nil {
			p.report(err)
			continue
		}
		for _, run := range runs {
			if run.UpdatedAt.Before(cutoff) || !p.claim(run.RunRef) {
				continue
			}
			run.Repo = r.name
			p.notice(r, unsettled{run: run, claimed: true})
		}
	}
}
