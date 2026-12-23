package live

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	drawGap     = 300 * time.Millisecond
	toldGap     = time.Second
	toldGapView = 5 * time.Second
	toldGapTeam = 5 * time.Second
)

func (p *Poller) drawPushed(r *repoState) {
	may := p.mayLook(r)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, w := range r.watches {
		if !w.drawing && p.undrawnLocked(r, w, may) {
			w.drawing = p.later(func(ctx context.Context) { p.draw(ctx, r, w) })
		}
	}
}

func (p *Poller) undrawnLocked(r *repoState, w *watch, may bool) bool {
	return w.has && (w.dirty || w.stale && may) && p.openLocked(r, w)
}

func (p *Poller) draw(ctx context.Context, r *repoState, w *watch) {
	for more := true; more; {
		sure := w.fetch.take(ctx) == nil && p.drawOnce(ctx, r, w)
		p.rest(ctx, drawGap)
		may := p.mayLook(r)
		r.mu.Lock()
		more = ctx.Err() == nil && p.undrawnLocked(r, w, may && sure)
		w.drawing = more
		r.mu.Unlock()
	}
}

func (p *Poller) drawOnce(ctx context.Context, r *repoState, w *watch) (sure bool) {
	defer w.fetch.give()
	may := p.mayLook(r)
	r.mu.Lock()
	dirty, unsure, over := w.dirty, w.stale, w.run.Status == model.StatusCompleted
	r.mu.Unlock()
	if unsure && may && p.paint(ctx, r, w, true) == nil {
		return true
	}
	if !dirty {
		return !unsure
	}
	r.mu.Lock()
	w.dirty, w.stale = true, false
	r.mu.Unlock()
	err := p.paint(ctx, r, w, over && may && !unsure)
	r.mu.Lock()
	w.stale = w.stale || unsure
	r.mu.Unlock()
	return err == nil && !unsure
}

func (p *Poller) rest(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

func (p *Poller) wantList(r *repoState) {
	may, gap, now := p.onDemand(r) && p.mayLook(r), p.stretched(listLookGap), p.now()
	r.mu.Lock()
	r.kickList = true
	if may && now.Sub(r.syncedAt) >= gap && now.Sub(r.lookedAt) >= gap && r.listOpenLocked() {
		r.looking = true
	}
	r.mu.Unlock()
	p.signal(r)
}

func (r *repoState) listOpenLocked() bool {
	for s := range r.subs {
		if s.id == 0 {
			return true
		}
	}
	return false
}

func (p *Poller) withTold(r *repoState, read model.Run) model.Run {
	ref := read.RunRef
	ref.Repo = r.name
	r.mu.Lock()
	told, ok := r.known[ref]
	r.mu.Unlock()
	if !ok {
		return read
	}
	return forward(read, told)
}

func stepsDone(j model.Job) (done, begun int) {
	for _, s := range j.Steps {
		switch s.Status.Stage() {
		case 2:
			done++
		case 1:
			begun++
		}
	}
	return done, begun
}

func mergeJob(jobs []model.Job, in model.Job) []model.Job {
	i := slices.IndexFunc(jobs, func(old model.Job) bool { return old.ID == in.ID })
	if i < 0 {
		return append(slices.Clone(jobs), in)
	}
	out := slices.Clone(jobs)
	out[i] = laterJob(out[i], in)
	return out
}

func laterJob(old, in model.Job) model.Job {
	if in.Status.Stage() < old.Status.Stage() {
		return old
	}
	done, begun := stepsDone(in)
	had, hadBegun := stepsDone(old)
	if len(in.Steps) == 0 || in.Status == old.Status && cmp.Or(cmp.Compare(done, had), cmp.Compare(begun, hadBegun)) < 0 {
		in.Steps = old.Steps
	}
	if len(in.Labels) == 0 {
		in.Labels, in.OS = old.Labels, old.OS
	}
	if in.RunnerName == "" {
		in.RunnerName, in.RunnerGroup = old.RunnerName, old.RunnerGroup
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = old.CreatedAt
	}
	if in.TimeoutMinutes == 0 {
		in.TimeoutMinutes = old.TimeoutMinutes
	}
	if len(in.Needs) == 0 {
		in.Needs = old.Needs
	}
	return in
}

func overtaken(in, known model.Run) bool {
	if in.Attempt != known.Attempt || in.UpdatedAt.After(known.UpdatedAt) {
		return false
	}
	return in.UpdatedAt.Before(known.UpdatedAt) || in.Status.Stage() < known.Status.Stage()
}

func forward(read, told model.Run) model.Run {
	if read.Attempt != told.Attempt || len(told.Jobs) == 0 {
		return read
	}
	jobs := slices.Clone(read.Jobs)
	for _, j := range told.Jobs {
		i := slices.IndexFunc(jobs, func(r model.Job) bool { return r.ID == j.ID })
		switch {
		case i < 0:
			jobs = append(jobs, j)
		case j.Status.Stage() > jobs[i].Status.Stage():
			jobs[i] = laterJob(jobs[i], j)
		}
	}
	read.Jobs = jobs
	read.MarkJobs()
	if overtaken(read, told) {
		told.Jobs = jobs
		return told
	}
	return read
}
