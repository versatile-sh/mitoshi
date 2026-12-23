package live

import (
	"context"
	"errors"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Values of SourceInfo.State.
const (
	StateActive    = "active"
	StateWebhook   = "webhook"
	StateIdle      = "idle"
	StateNoActions = "no-actions"
)

const (
	activeWindow   = 30 * time.Minute
	actionsRecheck = 6 * time.Hour
	probeEvery     = 15 * time.Minute
	feedFresh      = 15 * time.Minute
)

const (
	actionsUnknown = iota
	actionsYes
	actionsNone
)

// ActivityProbe is the optional capability of a Source that lets the poller sleep: whether a repository defines workflows, and when it last received a push.
// A source that returns errors.ErrUnsupported keeps the repository on plain adaptive polling.
type ActivityProbe interface {
	HasWorkflows(ctx context.Context, repo string) (bool, error)
	PushedAt(ctx context.Context, repo string) (time.Time, error)
}

// NotePush records the last push time GitHub reported for repo, usually from the discovery list; a later time wakes a sleeping repository.
func (p *Poller) NotePush(repo string, at time.Time) {
	r := p.repo(repo)
	if r == nil || at.IsZero() {
		return
	}
	r.mu.Lock()
	r.feedAt = p.now()
	wake := !r.pushedAt.IsZero() && at.After(r.pushedAt)
	if at.After(r.pushedAt) {
		r.pushedAt = at
	}
	if wake {
		r.wake, r.kickList = true, true
	}
	r.mu.Unlock()
	if wake {
		p.signal(r)
	}
}

func (r *repoState) feedFreshLocked(now time.Time) bool {
	return !r.feedAt.IsZero() && now.Sub(r.feedAt) < feedFresh
}

func (p *Poller) dormantLocked(r *repoState) bool {
	if r.actions == actionsNone {
		return true
	}
	if r.noProbe || p.probe() == nil || p.hookedLocked(r) || len(r.subs) > 0 {
		return false
	}
	now := p.now()
	if now.Sub(r.lastActive) < activeWindow || !r.pushedAt.IsZero() && now.Sub(r.pushedAt) < activeWindow {
		return false
	}
	for _, s := range r.runs {
		if s.Status != model.StatusCompleted {
			return false
		}
	}
	for _, w := range r.watches {
		if w.goesOnLocked() {
			return false
		}
	}
	return true
}

func (p *Poller) stateLocked(r *repoState) string {
	switch {
	case r.actions == actionsNone:
		return StateNoActions
	case p.hookedLocked(r):
		return StateWebhook
	case p.dormantLocked(r):
		return StateIdle
	}
	return StateActive
}

func (p *Poller) dormantWaitLocked(r *repoState) time.Duration {
	if r.actions != actionsNone && !r.feedFreshLocked(p.now()) {
		return probeEvery
	}
	return actionsRecheck
}

func (p *Poller) probe() ActivityProbe {
	pr, _ := p.opt.Source.(ActivityProbe)
	return pr
}

func (r *repoState) actionsDueLocked(now time.Time) bool {
	pushedSince := r.actions != actionsYes && r.pushedAt.After(r.actionsPush)
	return r.actions == actionsUnknown || now.Sub(r.actionsAt) >= actionsRecheck || pushedSince
}

func (p *Poller) checkActions(ctx context.Context, r *repoState, wake bool) {
	pr := p.probe()
	r.mu.Lock()
	skip := pr == nil || r.noProbe || !r.actionsDueLocked(p.now()) && (!wake || r.actions != actionsNone)
	pushed := r.pushedAt
	r.mu.Unlock()
	if skip {
		return
	}
	has, err := pr.HasWorkflows(ctx, r.name)
	if err != nil {
		if errors.Is(err, errors.ErrUnsupported) {
			r.mu.Lock()
			r.noProbe = true
			r.mu.Unlock()
			return
		}
		p.noteError(r, err)
		return
	}
	r.mu.Lock()
	r.actions, r.actionsAt, r.actionsPush = actionsYes, p.now(), pushed
	if !has {
		r.actions = actionsNone
	}
	r.mu.Unlock()
}

func (p *Poller) listsFirst(r *repoState) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return p.onDemand(r) && r.actions == actionsUnknown && !p.knownLocked(r)
}

func (p *Poller) showsActions(ctx context.Context, r *repoState) bool {
	r.mu.Lock()
	if len(r.runs) > 0 {
		r.actions, r.actionsAt, r.actionsPush = actionsYes, p.now(), r.pushedAt
	}
	listed := p.knownLocked(r)
	r.mu.Unlock()
	if !listed {
		return true
	}
	p.checkActions(ctx, r, false)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.actions != actionsNone
}

func (p *Poller) probePush(ctx context.Context, r *repoState) bool {
	pr := p.probe()
	r.mu.Lock()
	skip := pr == nil || r.noProbe || r.feedFreshLocked(p.now())
	r.mu.Unlock()
	if skip {
		return false
	}
	at, err := pr.PushedAt(ctx, r.name)
	if err != nil {
		if errors.Is(err, errors.ErrUnsupported) {
			r.mu.Lock()
			r.noProbe = true
			r.mu.Unlock()
			return false
		}
		p.noteError(r, err)
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !at.After(r.pushedAt) {
		return false
	}
	first := r.pushedAt.IsZero()
	r.pushedAt = at
	return !first
}

func (p *Poller) gate(ctx context.Context, r *repoState, wake bool) bool {
	p.checkActions(ctx, r, wake)
	r.mu.Lock()
	none := r.actions == actionsNone
	sleeping := !wake && p.dormantLocked(r)
	r.mu.Unlock()
	if none {
		return false
	}
	if !sleeping {
		return true
	}
	if p.probePush(ctx, r) {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return p.now().Sub(r.reconciled) >= actionsRecheck
}

func (c countedSource) HasWorkflows(ctx context.Context, repo string) (bool, error) {
	pr, ok := c.inner.(ActivityProbe)
	if !ok {
		return false, errors.ErrUnsupported
	}
	c.p.count(repo)
	return pr.HasWorkflows(ctx, repo)
}

func (c countedSource) PushedAt(ctx context.Context, repo string) (time.Time, error) {
	pr, ok := c.inner.(ActivityProbe)
	if !ok {
		return time.Time{}, errors.ErrUnsupported
	}
	c.p.count(repo)
	return pr.PushedAt(ctx, repo)
}
