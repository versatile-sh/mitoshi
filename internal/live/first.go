package live

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const listingAgain = time.Second

// AwaitRuns waits until GitHub listed the runs of those of repos that nobody read yet, all beside each other: a listing is waited for no longer than a page may, counted from its start.
// An answer that asks GitHub waits until ctx ends, for every list that was not looked at within Options.MinGap.
func (p *Poller) AwaitRuns(ctx context.Context, repos []string) {
	if github.HeldOnly(ctx) || ahead.Is(ctx) {
		return
	}
	fresh := github.Asked(ctx)
	var open []<-chan struct{}
	var until time.Time
	for _, repo := range repos {
		if listed, since := p.beginList(p.repo(repo), fresh); listed != nil {
			open, until = append(open, listed), latest(until, since.Add(p.patience))
		}
	}
	if len(open) == 0 {
		return
	}
	if !fresh {
		patient, end := context.WithTimeout(ctx, until.Sub(p.now()))
		defer end()
		ctx = patient
	}
	for _, listed := range open {
		select {
		case <-listed:
		case <-ctx.Done():
			return
		}
	}
}

func (p *Poller) beginList(r *repoState, fresh bool) (listed <-chan struct{}, since time.Time) {
	if r == nil || !p.looping() {
		return nil, time.Time{}
	}
	renew := fresh && !p.follower() && p.mayLook(r)
	demand, now := p.onDemand(r), p.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	known := p.knownLocked(r)
	switch {
	case known && (!renew || !r.hasRuns || now.Sub(r.syncedAt) < p.opt.MinGap):
		return nil, time.Time{}
	case r.syncing:
		now = r.attemptAt
	case r.looking:
	case p.listsAgainLocked(r, known).After(now):
		return nil, time.Time{}
	case known && demand:
		r.looking = true
		p.signal(r)
	case known || demand:
		r.kickList = true
		p.signal(r)
	}
	if r.listed == nil {
		r.listed = make(chan struct{})
	}
	return r.listed, now
}

func (p *Poller) knownLocked(r *repoState) bool {
	return r.actions == actionsNone || r.hasRuns && (p.shared == nil || len(r.runs) > 0 || r.listings > 0 || p.follower())
}

func (p *Poller) unlistedLocked(r *repoState) bool {
	return !p.knownLocked(r) || !r.hasRuns && r.actionsDueLocked(p.now())
}

func (p *Poller) looping() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.running && !p.stopped
}

func (p *Poller) listsAgainLocked(r *repoState, known bool) time.Time {
	last, gap := r.attemptAt, p.opt.MinGap
	if r.lookedAt.After(last) {
		last = r.lookedAt
	}
	if last.IsZero() {
		return last
	}
	if !known && !p.onDemand(r) {
		gap = max(gap, r.wait)
	}
	return last.Add(gap)
}

func (r *repoState) endListLocked() {
	if r.listed != nil {
		close(r.listed)
		r.listed = nil
	}
}

// Unread says why the runs of repo are not known yet, as RepoCard.Unread does, and when it is worth asking again: the zero time where that would end the same.
// It is empty once the repository was read, and for one without Actions.
func (p *Poller) Unread(repo string) (why string, again time.Time) {
	r := p.repo(repo)
	if r == nil {
		return "", time.Time{}
	}
	pace := p.pace()
	r.mu.Lock()
	defer r.mu.Unlock()
	return p.unreadLocked(r, pace)
}

func (p *Poller) unreadLocked(r *repoState, pace github.Pace) (why string, again time.Time) {
	if p.knownLocked(r) {
		return "", time.Time{}
	}
	now := p.now()
	next := latest(now.Add(listingAgain), latest(r.until, p.listsAgainLocked(r, false)))
	switch {
	case pace.Paused:
		return model.UnreadPaused, pace.Until
	case r.syncing:
		return model.UnreadPending, now.Add(listingAgain)
	case r.refused.problem != "" && !r.refused.passes:
		return model.UnreadRefused, time.Time{}
	case r.refused.problem != "":
		return model.UnreadRefused, next
	case r.limited.After(now):
		return model.UnreadPaused, r.limited
	}
	return model.UnreadPending, next
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
