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
	quickLook      = 5 * time.Second
	calmLook       = 10 * time.Second
	stillLook      = 15 * time.Second
	hookedLook     = 30 * time.Second
	idleLook       = time.Minute
	listsApart     = 5 * time.Second
	calmAfter      = time.Minute
	readAgainAfter = 10 * time.Minute
	logsWithin     = 2 * time.Minute
)

// NextLook says in how long a page that shows one run should ask for it again: soon while something changed in the last minute, later while a job runs for long,
// rarely while webhooks tell of the repository. Little budget makes it longer, and what another page asked for lately counts.
func (p *Poller) NextLook(repo string, id int64, attempt int) time.Duration {
	r := p.repo(repo)
	if r == nil {
		return 0
	}
	var asked, news time.Time
	r.mu.Lock()
	if w := r.watchOfLocked(id, attempt); w != nil {
		asked, news = w.askedAt, w.newsAt
	}
	gap := p.gapLocked(r, news, true)
	r.mu.Unlock()
	return p.nextLook(r, gap, asked)
}

func (p *Poller) gapLocked(r *repoState, news time.Time, goesOn bool) time.Duration {
	hooked := p.hookedLocked(r)
	switch {
	case hooked && goesOn:
		return hookedLook
	case hooked:
		return idleLook
	case p.now().Sub(news) < calmAfter:
		return quickLook
	case goesOn:
		return calmLook
	}
	return stillLook
}

func (p *Poller) nextLook(r *repoState, gap time.Duration, asked time.Time) time.Duration {
	pace, now, paused := p.pace(), p.now(), time.Time{}
	gap = time.Duration(float64(max(gap, p.opt.MinGap)) * max(pace.Stretch, 1))
	if !asked.After(now.Add(-gap)) {
		asked = now
	}
	if pace.Paused {
		paused = pace.Until
	}
	r.mu.Lock()
	until := r.until
	r.mu.Unlock()
	next := slices.MaxFunc([]time.Time{asked.Add(gap), until, paused}, time.Time.Compare)
	return max(next.Sub(now), time.Second)
}

type tally struct{ n, told int64 }

func (t *tally) take() bool {
	fresh := t.n != t.told
	t.told = t.n
	return fresh
}

func (w *watch) newsLocked(v model.RunView, now time.Time) bool {
	if w.has && sameNews(w.view, v) {
		return false
	}
	found := w.has && !v.Run.Over() && w.view.Analysis.Config == v.Analysis.Config && reflect.DeepEqual(w.view.Diagnosis, v.Diagnosis)
	if !found || !sameHalts(w.view.Run, v.Run) {
		w.turns.n++
	}
	if !found || !sameEnds(w.view.Run, v.Run) {
		w.ends.n++
	}
	w.news++
	w.newsAt = now
	return true
}

func sameEnds(a, b model.Run) bool { return sameHalts(endedOnly(a), endedOnly(b)) }

func endedOnly(run model.Run) model.Run {
	run.Jobs = slices.DeleteFunc(slices.Clone(run.Jobs), func(j model.Job) bool { return j.Status != model.StatusCompleted })
	return run
}

func sameHalts(a, b model.Run) bool {
	return a.Attempt == b.Attempt && a.Status == b.Status && a.Conclusion == b.Conclusion && slices.EqualFunc(a.Jobs, b.Jobs, func(x, y model.Job) bool {
		if x.Status != model.StatusCompleted && y.Status != model.StatusCompleted {
			x.Steps, y.Steps = nil, nil
		}
		return reflect.DeepEqual(x, y)
	})
}

func sameNews(a, b model.RunView) bool {
	if b.Run.Over() {
		return sameView(a, b)
	}
	return sameJobs(a.Run, b.Run) && a.HasSample == b.HasSample && a.Analysis.Config == b.Analysis.Config && a.Analysis.Engine == b.Analysis.Engine &&
		slices.EqualFunc(a.Analysis.Findings, b.Analysis.Findings, func(x, y model.Finding) bool { return x.ID == y.ID && x.Severity == y.Severity }) &&
		reflect.DeepEqual(a.Diagnosis, b.Diagnosis)
}

func (w *watch) unreadLocked(now time.Time) bool {
	d := w.view.Diagnosis
	return w.has && !w.finishing && w.run.Over() && d != nil && d.Partial && now.Sub(endedAt(w.run)) < logsWithin
}

func (p *Poller) finishLater(r *repoState, w *watch) {
	begun := p.later(func(ctx context.Context) {
		p.rest(ctx, calmLook)
		r.mu.Lock()
		w.finishing, w.dirty, r.kickSamples = false, true, true
		r.mu.Unlock()
		p.signal(r)
	})
	if !begun {
		r.mu.Lock()
		w.finishing = false
		r.mu.Unlock()
	}
}

func (p *Poller) hear(r *repoState, was, now model.Run) {
	if p.opt.Heard == nil || was.ID != now.ID {
		return
	}
	over := map[int64]bool{}
	for _, j := range was.Jobs {
		over[j.ID] = j.Status == model.StatusCompleted
	}
	if i := slices.IndexFunc(now.Jobs, func(j model.Job) bool { return j.Status == model.StatusCompleted && !j.Kept && !over[j.ID] }); i >= 0 {
		p.opt.Heard(github.Hook{Event: "workflow_job", Repo: r.name, Ref: now.RunRef, Job: &now.Jobs[i]})
	}
	if !sameRun(was, now) {
		p.opt.Heard(github.Hook{Event: "workflow_run", Repo: r.name, Ref: now.RunRef, Run: &now})
	}
}
