package live

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	wholeEvery  = 5 * time.Minute
	pushedFresh = 5 * time.Minute
	seenLately  = 30 * time.Second
	alikeRuns   = 10
)

// Glance looks at one run for those who follow it, after held, the answer of the look before, and shows what it found to the open pages of the run.
// What a page or a look read less than fresh ago needs no request; while webhooks tell of the repository that is five minutes.
func (p *Poller) Glance(ctx context.Context, repo string, id int64, held model.Glimpse, fresh time.Duration) (model.Glimpse, error) {
	r := p.repo(repo)
	if r == nil || p.opt.Source == nil {
		return held, ErrNotFollowed
	}
	known, w := p.overheard(r, id, held, fresh == model.AnyAge)
	if p.recent(known, fresh) {
		return known, nil
	}
	if w == nil {
		w = newWatch(watchKey{id: id})
	}
	if err := w.fetch.take(ctx); err != nil {
		return known, err
	}
	got, redraw, err := p.look(ctx, r, w, held, fresh)
	if !redraw || !p.later(func(ctx context.Context) { p.redraw(ctx, r, w, got.Run.Status == model.StatusCompleted) }) {
		w.fetch.give()
	}
	return got, err
}

func (p *Poller) later(work func(ctx context.Context)) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if !p.running || p.stopped {
		return false
	}
	ctx := p.runCtx
	p.loops.Go(func() { work(ctx) })
	return true
}

// redraw makes the view of w from the run a look found. What else the page shows is read again once the run is over, and by the refresh of the page before that.
func (p *Poller) redraw(ctx context.Context, r *repoState, w *watch, over bool) {
	defer w.fetch.give()
	ctx, cancel := context.WithTimeout(github.Waiting(ctx), lookPatience)
	defer cancel()
	if !over {
		ctx = github.WithHeld(ctx)
	}
	p.noteError(r, p.fetchWatch(ctx, r, w, modeLight))
}

func (p *Poller) recent(g model.Glimpse, fresh time.Duration) bool {
	if g.Pushed {
		fresh = max(fresh, pushedFresh)
	}
	return fresh == model.AnyAge || !g.At.IsZero() && p.now().Sub(g.At) < fresh
}

// overheard returns what became known of a run since held without a question, and the watch its pages are answered from.
// An ended attempt that was asked for by its number says nothing of a newer one, so it counts only with old, or when it is the one that went on.
func (p *Poller) overheard(r *repoState, id int64, held model.Glimpse, old bool) (model.Glimpse, *watch) {
	r.mu.Lock()
	defer r.mu.Unlock()
	g, was := held, held.Run
	g.Pushed = p.hookedLocked(r)
	if run, ok := r.knownRunLocked(model.RunRef{ID: id}); ok && (g.Pushed || old) && run.Attempt >= was.Attempt {
		g.Run = run
	}
	for k, w := range r.watches {
		if k.id != id || !w.has || w.run.Attempt < g.Run.Attempt || !w.lastFetch.After(g.At) {
			continue
		}
		wentOn := was.Attempt == w.run.Attempt && was.Status != model.StatusCompleted
		if old || k.attempt == 0 || wentOn || w.run.Status != model.StatusCompleted {
			g.Run, g.At, g.RunAt = w.run, w.lastFetch, w.wholeAt
		}
	}
	if usual := r.usualLocked(g.Run.Workflow); usual > 0 {
		g.ExpectedS = usual
	}
	return g, r.watchOfLocked(id, 0)
}

func (r *repoState) usualLocked(workflow string) int {
	var took []int
	for _, row := range r.runs {
		if row.Workflow == workflow && row.Conclusion == model.ConclusionSuccess && row.DurationS >= 1 && len(took) < alikeRuns {
			took = append(took, int(row.DurationS))
		}
	}
	if len(took) == 0 {
		return 0
	}
	slices.Sort(took)
	return took[len(took)/2]
}

// look asks GitHub under the lock of w, unless somebody else did while it waited for that lock, and reports whether the page of w has to be drawn again.
func (p *Poller) look(ctx context.Context, r *repoState, w *watch, held model.Glimpse, fresh time.Duration) (model.Glimpse, bool, error) {
	known, _ := p.overheard(r, w.key.id, held, false)
	if p.recent(known, fresh) {
		return known, false, nil
	}
	r.mu.Lock()
	seen, before := w.has, r.attemptsLocked(w.key.id)
	r.mu.Unlock()
	got, news, err := p.ask(github.Waiting(ctx), r, watchKey{id: w.key.id}, known, seen)
	if isRateLimit(err) {
		p.noteError(r, err)
	}
	if err != nil || !news || p.follower() {
		return got, false, err
	}
	redraw := p.show(r, w, &got, before)
	return got, redraw, nil
}

func (r *repoState) attemptsLocked(id int64) map[int]model.Run {
	out := map[int]model.Run{}
	for ref, run := range r.known {
		if ref.ID == id {
			out[ref.Attempt] = run
		}
	}
	return out
}

// ask reads the jobs of a run, and the run itself only while none of them runs, because then it may wait, have ended or begun again, and every five minutes.
// Without news the run is over as before, and its jobs were not read. The run is asked for by its attempt in key.
func (p *Poller) ask(ctx context.Context, r *repoState, key watchKey, was model.Glimpse, seen bool) (got model.Glimpse, news bool, _ error) {
	run := was.Run
	read := func(ctx context.Context, attempt int) (model.Run, error) {
		next, err := p.opt.Source.GetRun(ctx, r.name, key.id, attempt)
		next.Repo = r.name
		return next, err
	}
	withJobs := func() (err error) {
		ctx := github.WithListed(ctx, run)
		if !seen {
			ctx = github.WithoutDefs(ctx)
		}
		run, err = read(ctx, run.Attempt)
		return err
	}
	var jobs []model.Job
	whole := !atWork(run) || p.now().Sub(was.RunAt) >= wholeEvery
	if !whole {
		if err := withJobs(); err != nil {
			return was, false, err
		}
		jobs, whole = run.Jobs, !atWork(run) && (key.attempt == 0 || run.Status != model.StatusCompleted)
	}
	got = was
	if whole {
		head, err := read(github.WithoutJobs(ctx), key.attempt)
		if err != nil {
			return was, false, err
		}
		got.RunAt = p.now()
		if run.Status == model.StatusCompleted && sameRun(head, run) {
			got.At = got.RunAt
			return got, false, nil
		}
		if len(head.Jobs) == 0 && head.Attempt == run.Attempt && head.Status != model.StatusCompleted {
			head.Jobs = jobs
		}
		run = head
	}
	if len(run.Jobs) == 0 {
		if err := withJobs(); err != nil {
			return was, false, err
		}
	}
	got.Run, got.At = run, p.now()
	return got, true, nil
}

func atWork(run model.Run) bool {
	return run.Status == model.StatusInProgress && slices.ContainsFunc(run.Jobs, func(j model.Job) bool { return j.Status == model.StatusInProgress })
}

// askAgain reads a run that went on when a page asked for it before, and says when the run itself was read last.
func (p *Poller) askAgain(ctx context.Context, r *repoState, key watchKey, run model.Run, whole time.Time) (model.Run, time.Time, error) {
	got, _, err := p.ask(ctx, r, key, model.Glimpse{Run: run, RunAt: whole}, true)
	return got.Run, got.RunAt, err
}

func sameJobs(a, b model.Run) bool { return sameRun(a, b) && reflect.DeepEqual(a.Jobs, b.Jobs) }

// show hands what a look found to the list of runs and to the watches of the run, and reports whether the page of w has to be drawn again.
// A webhook that came during the look is newer than its answer and stays.
func (p *Poller) show(r *repoState, w *watch, got *model.Glimpse, before map[int]model.Run) bool {
	got.Run = p.settle(r, got.Run)
	r.mu.Lock()
	var rows []model.RunSummary
	open := w.has && (w.key.attempt == 0 || w.key.attempt == got.Run.Attempt) && p.openLocked(r, w)
	switch now, known := r.known[got.Run.RunRef]; {
	case known && !sameJobs(now, before[got.Run.Attempt]):
		got.Run = now
	case !known || !sameJobs(now, got.Run) || open && !sameJobs(w.run, got.Run):
		rows = p.applyLocked(r, got.Run)
	}
	if open {
		w.lastFetch, w.glancedAt, w.wholeAt, w.stored = got.At, got.At, got.RunAt, false
	}
	redraw := open && w.dirty
	r.mu.Unlock()
	if rows != nil {
		p.storeRows(r, rows)
	}
	return redraw
}

func (p *Poller) openLocked(r *repoState, w *watch) bool {
	for s := range r.subs {
		if s.id == w.key.id {
			return true
		}
	}
	return p.now().Sub(w.lastWant) < seenLately
}
