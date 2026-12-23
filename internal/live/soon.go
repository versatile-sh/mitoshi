package live

import (
	"context"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/view"
)

const (
	firstPatience = 1500 * time.Millisecond
	soonEnough    = 300 * time.Millisecond
	goesOnFor     = 30 * time.Second
)

func (p *Poller) lookFirst(ctx context.Context, r *repoState, w *watch) model.RunView {
	gap, may, now := p.stretched(p.opt.MinGap), p.mayLook(r), p.now()
	r.mu.Lock()
	if !r.overtakenLocked(w.key, w.view.Run) && (github.HeldOnly(ctx) || !p.agedLocked(r, w)) {
		defer r.mu.Unlock()
		return w.view
	}
	if may && !w.looking && now.Sub(w.lookedAt) >= gap && p.queueLook(&p.soon, look{r, w, modeSoon}) {
		waited := make(chan struct{})
		w.looking, w.awaited = true, waited
		time.AfterFunc(p.patience, func() { r.stopWaiting(w, waited) })
	}
	waited := w.awaited
	r.mu.Unlock()
	if waited != nil {
		select {
		case <-waited:
		case <-ctx.Done():
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return w.view
}

func (p *Poller) agedLocked(r *repoState, w *watch) bool {
	fresh := goesOnFor
	if !w.stored && p.hookedLocked(r) {
		fresh = pushedFresh
	}
	return !w.view.Run.Over() && p.now().Sub(w.lastFetch) >= fresh
}

func (r *repoState) stopWaiting(w *watch, waited chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if w.awaited == waited {
		w.answerLocked()
	}
}

func (w *watch) answerLocked() {
	if w.awaited != nil {
		close(w.awaited)
		w.awaited = nil
	}
}

func (p *Poller) showSoon(r *repoState, w *watch, run model.Run) {
	r.mu.Lock()
	before, news := w.view, w.has && !sameJobs(run, w.view.Run)
	r.mu.Unlock()
	var v model.RunView
	if news {
		v = unreadView(run, before, p.now())
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	defer w.answerLocked()
	if !news || w.view.Rev != before.Rev {
		return
	}
	w.newsLocked(v, p.now())
	w.rev = p.nextViewRev(w, run.RunRef)
	v.Rev = w.rev
	w.view = v
	ref := v.Run.RunRef
	p.publish(r, p.event(model.EventRunView, w.rev, &ref, v))
}

func unreadView(run model.Run, before model.RunView, now time.Time) model.RunView {
	var found []model.Finding
	if before.Run.Attempt == run.Attempt {
		found = before.Analysis.Findings
	}
	v := view.Build(model.Input{Run: run, Now: now}, found)
	v.Analysis.Engine = model.LightEngine
	return v
}

func (r *repoState) overtakenLocked(k watchKey, run model.Run) bool {
	news := func(ref model.RunRef, ended bool) bool {
		return ref.ID == run.ID && (k.attempt == 0 && ref.Attempt > run.Attempt || ref.Attempt == run.Attempt && ended && !run.Over())
	}
	for ref, told := range r.known {
		if news(ref, told.Over()) {
			return true
		}
	}
	return slices.ContainsFunc(r.runs, func(row model.RunSummary) bool { return news(row.RunRef, endedRow(row)) })
}

func endedRow(row model.RunSummary) bool {
	return row.Status == model.StatusCompleted && !waits(row.Conclusion)
}

func (p *Poller) asKnown(r *repoState, v model.RunView) model.RunView {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asKnownLocked(v, p.now())
}

func (r *repoState) asKnownLocked(v model.RunView, now time.Time) model.RunView {
	run, ended := r.endLocked(v.Run)
	if !ended {
		return v
	}
	run.Jobs = endedJobs(run.Jobs)
	known := unreadView(run, v, now)
	known.Rev = v.Rev
	return known
}

func (r *repoState) endLocked(run model.Run) (model.Run, bool) {
	if run.Over() {
		return run, false
	}
	for ref, told := range r.known {
		if ref.ID == run.ID && ref.Attempt == run.Attempt && told.Over() {
			if len(told.Jobs) == 0 {
				told.Jobs = run.Jobs
			}
			return told, true
		}
	}
	for _, row := range r.runs {
		if row.ID == run.ID && row.Attempt == run.Attempt && endedRow(row) {
			end := detect.RunStart(run).Add(time.Duration(row.DurationS * float64(time.Second)))
			run.Status, run.Conclusion, run.CompletedAt, run.UpdatedAt = row.Status, row.Conclusion, &end, end
			return run, true
		}
	}
	return run, false
}

func endedJobs(jobs []model.Job) []model.Job {
	out := slices.Clone(jobs)
	for i, j := range out {
		if j.Status == model.StatusCompleted {
			continue
		}
		out[i].Status, out[i].Conclusion, out[i].StartedAt, out[i].CompletedAt = model.StatusCompleted, "", nil, nil
		out[i].Steps = slices.DeleteFunc(slices.Clone(j.Steps), func(s model.Step) bool { return s.Status != model.StatusCompleted })
	}
	return out
}
