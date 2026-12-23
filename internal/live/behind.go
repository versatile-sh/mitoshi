package live

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	looksAtOnce  = 4
	looksWaiting = 64
	lookPatience = time.Minute
	listLookGap  = 30 * time.Second
	settledAfter = time.Minute
)

// Looks is the few places for what Pollers ask GitHub behind their answers. The Pollers of a process share one, so that no page waits in line behind them.
type Looks struct{ places chan struct{} }

// NewLooks returns the places of one process.
func NewLooks() *Looks { return &Looks{places: make(chan struct{}, looksAtOnce)} }

type look struct {
	r *repoState
	w *watch
}

func viewPiece(repo string, k watchKey) string { return "view|" + viewKey(strings.ToLower(repo), k) }

func listPiece(repo string) string { return "runs|" + strings.ToLower(repo) }

func (p *Poller) checked(ctx context.Context, repo, piece string, found trail.Outcome) {
	if p.opt.OnChecked != nil {
		p.opt.OnChecked(ctx, repo, piece, found)
	}
}

// life is the context of the running poller, nil when nothing can be asked behind an answer: before Run, after it and on a pod that does not poll.
func (p *Poller) life() context.Context {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.running || p.stopped || p.follower() {
		return nil
	}
	return p.runCtx
}

func (p *Poller) mayLook(r *repoState) bool {
	if p.life() == nil || p.rateLow() || p.pace().Paused {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.until.After(p.now())
}

func (p *Poller) stretched(gap time.Duration) time.Duration {
	return time.Duration(float64(gap) * max(p.pace().Stretch, 1))
}

// lookBehind records that the answer under ctx was made from the view of w, and asks GitHub behind the answer whether it is still right.
// A finished attempt that was asked for by its number cannot change; any other view is looked at once every gap, a few at a time.
func (p *Poller) lookBehind(ctx context.Context, r *repoState, w *watch, attempt int) {
	piece, may := viewPiece(r.name, w.key), !github.HeldOnly(ctx) && p.mayLook(r)
	gap, now := p.stretched(p.opt.MinGap), p.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if w.done && attempt > 0 {
		trail.Used(ctx, viewPiece(r.name, watchKey{w.key.id, attempt}), time.Time{})
		return
	}
	trail.Used(ctx, piece, w.lastFetch)
	if !w.looking {
		if !may || now.Sub(w.lastFetch) < gap || now.Sub(w.lookedAt) < gap || !p.queueLook(look{r, w}) {
			return
		}
		w.looking = true
	}
	trail.Checking(ctx, piece)
}

func (p *Poller) queueLook(l look) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	p.lookMu.Lock()
	defer p.lookMu.Unlock()
	if !p.running || p.stopped || len(p.queued) >= looksWaiting {
		return false
	}
	p.queued = append(p.queued, l)
	if p.looking < looksAtOnce {
		p.looking++
		p.loops.Go(p.lookAtViews)
	}
	return true
}

func (p *Poller) lookAtViews() {
	for {
		p.lookMu.Lock()
		if len(p.queued) == 0 {
			p.looking--
			p.lookMu.Unlock()
			return
		}
		l := p.queued[0]
		p.queued = p.queued[1:]
		p.lookMu.Unlock()
		found := p.lookAtView(l)
		l.r.mu.Lock()
		l.w.looking, l.w.lookedAt = false, p.now()
		l.r.mu.Unlock()
		p.checked(context.Background(), l.r.name, viewPiece(l.r.name, l.w.key), found)
	}
}

func (p *Poller) lookAtView(l look) trail.Outcome {
	life := p.life()
	if life == nil {
		return trail.Failed
	}
	select {
	case p.looks.places <- struct{}{}:
	case <-life.Done():
		return trail.Failed
	}
	defer func() { <-p.looks.places }()
	ctx, cancel := context.WithTimeout(github.Waiting(life), lookPatience)
	defer cancel()
	l.r.mu.Lock()
	before := l.w.rev
	l.r.mu.Unlock()
	if err := p.refreshWatch(ctx, l.r, l.w, modeLook); err != nil {
		p.noteError(l.r, err)
		return trail.Failed
	}
	l.r.mu.Lock()
	defer l.r.mu.Unlock()
	if l.w.rev != before {
		return trail.Changed
	}
	return trail.Same
}

// readView reads the view of w while the caller waits; everybody who waits for the same view shares one read.
func (p *Poller) readView(ctx context.Context, r *repoState, w *watch, now bool) error {
	mode, read := modeFirst, github.Waiting(ctx)
	r.mu.Lock()
	if w.unsureLocked(w.key.attempt) {
		mode = modeLook
	}
	r.mu.Unlock()
	if now {
		mode = modeAsk
	}
	if github.Asked(ctx) {
		read = trail.Without(ctx)
	}
	p.reading(r, w, 1)
	defer p.reading(r, w, -1)
	err := p.refreshWatch(read, r, w, mode)
	p.noteError(r, err)
	return err
}

func (p *Poller) reading(r *repoState, w *watch, n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w.readers += n
}

// RefreshRun asks GitHub for one run and returns its new view; calls within MinGap of the last one share its answer.
// What GitHub refused a while ago is asked for again only with a context made by github.WithAsk, for a person who pressed refresh.
func (p *Poller) RefreshRun(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	return p.viewOf(ctx, repo, id, attempt, true)
}

func longEnded(run model.Run, now time.Time) bool {
	at := endedAt(run)
	return !at.IsZero() && now.Sub(at) > settledAfter
}

type listState struct {
	listings int
	rev      int64
}

// lookAtList lists the runs of r for the answers that were made from the stored ones. A refresh that comes while it waits for a place goes first.
func (p *Poller) lookAtList(ctx context.Context, r *repoState) {
	select {
	case p.looks.places <- struct{}{}:
	case <-r.touch:
		p.signal(r)
		return
	case <-ctx.Done():
		return
	}
	defer func() { <-p.looks.places }()
	seen := p.beginLook(r, true)
	p.cycle(ctx, r, modeList)
	p.endLook(r, seen)
}

func (p *Poller) beginLook(r *repoState, glance bool) listState {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.glance = glance
	return listState{r.listings, r.runsRev}
}

// wantsJobs reports whether the jobs of listed runs are read too: not for a look at a list that only stands behind the figures of another page.
func (p *Poller) wantsJobs(r *repoState) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	open := !r.glance
	for s := range r.subs {
		open = open || s.id == 0
	}
	return open
}

// endLook ends a reading of the runs of r and tells what became of the list since seen.
func (p *Poller) endLook(r *repoState, seen listState) {
	r.mu.Lock()
	found := trail.Same
	switch {
	case r.listings == seen.listings:
		found = trail.Failed
	case r.runsRev != seen.rev:
		found = trail.Changed
	}
	r.looking, r.glance, r.lookedAt = false, false, p.now()
	r.mu.Unlock()
	p.checked(context.Background(), r.name, listPiece(r.name), found)
}

func sameRun(a, b model.Run) bool {
	return a.Attempt == b.Attempt && a.Status == b.Status && a.Conclusion == b.Conclusion && a.UpdatedAt.Equal(b.UpdatedAt)
}

// List returns the runs of repo for the answer under ctx. On demand it also asks GitHub behind the answer for newer ones, once every 30 seconds.
func (p *Poller) List(ctx context.Context, repo string) []model.RunSummary {
	rows := p.Runs(repo)
	r := p.repo(repo)
	if r == nil {
		return rows
	}
	piece, may := listPiece(r.name), !github.HeldOnly(ctx) && p.onDemand(r) && p.mayLook(r)
	gap, now := p.stretched(listLookGap), p.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	trail.Used(ctx, piece, r.syncedAt)
	if !r.looking {
		if !may || !r.hasRuns || r.actions == actionsNone || now.Sub(r.syncedAt) < gap || now.Sub(r.lookedAt) < gap {
			return rows
		}
		r.looking = true
		p.signal(r)
	}
	trail.Checking(ctx, piece)
	return rows
}

func latestKey(repo string, id int64) string { return repo + "#" + strconv.FormatInt(id, 10) }

// latestAttempts returns the attempt of a run that was read as its latest one, by this process or an earlier one, and the newest one its list shows; zero is unknown.
func (p *Poller) latestAttempts(r *repoState, id int64) (read, listed int) {
	p.load(kindLatest, latestKey(r.name, id), &read)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, row := range r.runs {
		if row.ID == id {
			listed = max(listed, row.Attempt)
		}
	}
	return read, listed
}

// viewWatch returns the watch that answers for an attempt. The latest attempt has a watch of its own once the run it was read with has ended, because a new one may have begun since;
// an attempt read by its number stands for the latest one only while no newer one is known.
func (p *Poller) viewWatch(r *repoState, id int64, attempt int) *watch {
	if attempt > 0 {
		return p.watchFor(r, id, attempt)
	}
	key := watchKey{id: id}
	r.mu.Lock()
	w := r.watches[key]
	r.mu.Unlock()
	latest := 0
	if w == nil {
		read, listed := p.latestAttempts(r, id)
		latest = max(read, listed)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if w = r.watches[key]; w == nil {
		w = newWatch(key)
		if best := r.watchOfLocked(id, 0); best != nil && best.has && best.run.Attempt >= latest {
			if !best.done {
				best.lastWant = p.now()
				return best
			}
			w.run, w.view, w.has, w.rev = best.run, best.view, true, best.rev
			w.done, w.completed, w.lastFetch, w.stored = true, true, best.lastFetch, best.stored
		}
		r.watches[key] = w
	}
	w.lastWant = p.now()
	return w
}
