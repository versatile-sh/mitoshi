package live

import (
	"context"
	"errors"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	coldStarts   = 16
	countReads   = 4
	coldPatience = 250 * time.Millisecond
)

// coldSlot waits for one of the places of a repository nobody has listed yet and returns what frees it, which is due as soon as its runs are listed.
func (p *Poller) coldSlot(ctx context.Context, r *repoState) func() {
	r.mu.Lock()
	cold := !p.knownLocked(r)
	r.mu.Unlock()
	if !cold {
		return func() {}
	}
	tick := time.NewTicker(coldPatience)
	defer tick.Stop()
	for {
		select {
		case p.cold <- struct{}{}:
			return func() { <-p.cold }
		case <-ctx.Done():
			return func() {}
		case <-tick.C:
			r.mu.Lock()
			watched := len(r.subs) > 0
			r.mu.Unlock()
			if watched {
				return func() {}
			}
		}
	}
}

// Pacer tells a poller how much of the token's budget is left; *github.Governor satisfies it.
type Pacer interface {
	Pace() github.Pace
}

func (p *Poller) pace() github.Pace {
	if p.opt.Budget == nil {
		return github.Pace{Stretch: 1}
	}
	return p.opt.Budget.Pace()
}

// roomForJobs reports whether the budget has room for the jobs of runs nobody opened: none while it is paused, and on demand they stop at half of it,
// so the lists a person asks for still fit.
func (p *Poller) roomForJobs(r *repoState) bool {
	pc := p.pace()
	return !pc.Paused && (!p.onDemand(r) || pc.Stretch <= 1)
}

type refused struct {
	problem, allow, words string
	passes                bool
}

func refusedBy(err error) refused {
	out := refused{problem: github.ProblemOf(err), passes: transient(err)}
	var api *github.APIError
	if errors.As(err, &api) {
		out.allow, out.words = api.AllowPage, api.Words()
	}
	return out
}

// Sync reports how fresh the stored runs of repo are: when this process last listed it, whether the first listing is still pending, how many rows are stored and why the last listing failed.
func (p *Poller) Sync(repo string) (model.RepoSync, bool) {
	return p.SyncFor(context.Background(), repo)
}

// SyncFor is Sync for the answer under ctx, whose reader is told each time the runs of repo have been looked at again.
func (p *Poller) SyncFor(ctx context.Context, repo string) (model.RepoSync, bool) {
	r := p.repo(repo)
	if r == nil {
		return model.RepoSync{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	pc := p.pace()
	why, again := p.unreadLocked(r, pc)
	out := model.RepoSync{Repo: r.name, Stored: len(r.runs), Syncing: p.onDemand(r) && (r.syncing || why == model.UnreadPending) || !p.onDemand(r) && r.actions != actionsNone && (!p.knownLocked(r) || p.shared == nil && r.syncedAt.IsZero())}
	switch {
	case pc.Paused:
		out.Stale = "budget"
		if pc.Exhausted {
			out.Stale = "rate_limit"
		}
		until := pc.Until
		out.PausedUntil = &until
		out.Syncing = false
	case why == model.UnreadPaused:
		out.Stale, out.PausedUntil, out.Syncing = "rate_limit", &again, false
	}
	out.Problem, out.AllowURL, out.Words = r.refused.problem, r.refused.allow, r.refused.words
	if r.looking {
		out.Reading = 1
	}
	at := r.syncedAt
	if r.actions == actionsNone && r.actionsAt.After(at) {
		at = r.actionsAt
	}
	if !at.IsZero() {
		out.SyncedAt = &at
		trail.Dated(ctx, movesPiece(r.name), at)
	}
	return out, true
}

// RunJobs returns run with its jobs without building a view or watching it: from a watched view, a stored settled view, else one source read.
func (p *Poller) RunJobs(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	r := p.repo(repo)
	if r == nil {
		return model.Run{}, errors.New("live: repository not polled")
	}
	if p.opt.Source == nil {
		return model.Run{}, errors.New("live: no source")
	}
	r.mu.Lock()
	w := r.watchOfLocked(id, attempt)
	if w != nil && w.has && !r.overtakenLocked(watchKey{id, attempt}, w.view.Run) {
		run := w.view.Run
		r.mu.Unlock()
		return run, nil
	}
	r.mu.Unlock()
	if attempt > 0 {
		if v, ok := p.finishedView(r.name, watchKey{id, attempt}); ok {
			return v.Run, nil
		}
	}
	return p.opt.Source.GetRun(github.AsListed(github.WithoutDefs(ctx)), r.name, id, attempt)
}
