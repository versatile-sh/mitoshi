package live

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	kindRuns    = "hub-runs"
	kindView    = "hub-view"
	kindLatest  = "hub-latest"
	kindSynced  = "hub-synced"
	persistWait = 5 * time.Second
	keepEvery   = 30 * time.Second
)

// storedView is a view as the store has it: with the diagnosis, which is no part of the answer about a run.
type storedView struct {
	model.RunView
	Diagnosis *model.Diagnosis `json:"diagnosis,omitempty"`
}

func viewKey(repo string, k watchKey) string {
	return repo + "#" + strconv.FormatInt(k.id, 10) + "#" + strconv.Itoa(k.attempt)
}

func (p *Poller) persist(kind, key string, v any) {
	if p.opt.Cache == nil {
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistWait)
	defer cancel()
	_ = p.opt.Cache.PutCache(ctx, kind, key, model.CacheEntry{Immutable: false, Body: raw, At: p.now()})
}

func (p *Poller) load(kind, key string, v any) bool {
	_, ok := p.loadAt(kind, key, v)
	return ok
}

func (p *Poller) loadAt(kind, key string, v any) (time.Time, bool) {
	if p.opt.Cache == nil {
		return time.Time{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistWait)
	defer cancel()
	e, ok, err := p.opt.Cache.GetCache(ctx, kind, key)
	return e.At, err == nil && ok && json.Unmarshal(e.Body, v) == nil
}

// toKeepLocked returns the view of w when the store should have it: a finished one as soon as it is final, one that goes on every 30 seconds.
func (p *Poller) toKeepLocked(w *watch) *model.RunView {
	now := p.now()
	if p.opt.Cache == nil || !w.has || !w.done && (w.run.Status == model.StatusCompleted || now.Sub(w.keptAt) < keepEvery) {
		return nil
	}
	w.keptAt = now
	v := w.view
	return &v
}

func (p *Poller) keepView(repo string, k watchKey, v model.RunView) {
	p.storeView(repo, v)
	if k.attempt == 0 {
		p.persist(kindLatest, latestKey(repo, v.Run.ID), v.Run.Attempt)
	}
}

// storeView gives the store the view of an attempt. A diagnosis that misses a job stays out, so that it is made again.
func (p *Poller) storeView(repo string, v model.RunView) {
	kept := storedView{RunView: v}
	if d := v.Diagnosis; d != nil && !d.Partial {
		kept.Diagnosis = d
	}
	p.persist(kindView, viewKey(repo, watchKey{v.Run.ID, v.Run.Attempt}), kept)
}

// loadView takes the view of an attempt from the store, and says when it was put there.
func (p *Poller) loadView(repo string, k watchKey) (model.RunView, time.Time, bool) {
	var kept storedView
	at, ok := p.loadAt(kindView, viewKey(repo, k), &kept)
	v := kept.RunView
	v.Diagnosis = kept.Diagnosis
	return v, at, ok
}

// finishedView takes the view of an attempt from the store when the attempt had ended by then.
func (p *Poller) finishedView(repo string, k watchKey) (model.RunView, bool) {
	v, _, ok := p.loadView(repo, k)
	if !ok || v.Run.Status != model.StatusCompleted {
		return model.RunView{}, false
	}
	return v, true
}

func settledRow(s model.RunSummary) bool {
	return s.Status == model.StatusCompleted && s.Conclusion != "" && s.JobsTotal > 0
}

func (p *Poller) warm(r *repoState) {
	if p.shared != nil {
		p.reload(context.Background(), r)
		return
	}
	var rows []model.RunSummary
	if !p.load(kindRuns, r.name, &rows) {
		return
	}
	var at time.Time
	synced := p.load(kindSynced, r.name, &at)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hasRuns, r.runs = true, rows
	if synced {
		r.syncedAt = at
	}
	r.runsRev++
	for _, row := range rows {
		if settledRow(row) {
			r.counts[row.RunRef] = jobCounts{done: row.JobsDone, total: row.JobsTotal, queueS: row.QueueS, final: true}
		}
	}
}

// unsureLocked is true for the view of an attempt, zero for the latest one, that comes from the store and may have changed since: the run went on, or there may be a newer attempt.
func (w *watch) unsureLocked(attempt int) bool { return w.stored && (!w.done || attempt == 0) }

// heldView returns the view of an attempt from w without a question; one that is unsure only with old.
func (p *Poller) heldView(r *repoState, w *watch, attempt int, old bool) (model.RunView, bool) {
	r.mu.Lock()
	has, unsure, view := w.has, w.unsureLocked(attempt), w.view
	r.mu.Unlock()
	if has {
		return view, old || !unsure
	}
	return p.warmView(r, w, old)
}

// warmView takes the view of w from the store. One that is unsure is taken only while the poller runs and can look at it again.
func (p *Poller) warmView(r *repoState, w *watch, old bool) (model.RunView, bool) {
	attempts := []int{w.key.attempt}
	if w.key.attempt == 0 {
		read, listed := p.latestAttempts(r, w.key.id)
		attempts = []int{max(read, listed), read}
	}
	for _, attempt := range attempts {
		if attempt == 0 {
			continue
		}
		v, at, ok := p.loadView(r.name, watchKey{w.key.id, attempt})
		ended := v.Run.Status == model.StatusCompleted
		unsure := !ended || w.key.attempt == 0
		if !ok || unsure && (!old || p.life() == nil) {
			continue
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if w.has {
			return w.view, old || !w.unsureLocked(w.key.attempt)
		}
		w.rev++
		v.Rev = w.rev
		w.run, w.view, w.has, w.lastFetch = v.Run, v, true, at
		w.done, w.completed, w.stale, w.stored = ended, ended, !ended, true
		return v, true
	}
	return model.RunView{}, false
}

// Read counts one GitHub read of repo by how it was answered; use it with Options.ClientCounted.
func (p *Poller) Read(repo string, kind github.ReadKind) {
	r := p.repo(repo)
	if r == nil {
		return
	}
	now := p.now()
	switch kind {
	case github.ReadBilled:
		r.calls.add(now)
	case github.ReadConditional:
		r.cond.add(now)
	default:
		r.hits.add(now)
	}
}

func (p *Poller) engineError(source string, err error) {
	if p.opt.OnError != nil {
		p.opt.OnError(source, err)
	}
	if !isRateLimit(err) {
		return
	}
	p.mu.RLock()
	repos := make([]*repoState, 0, len(p.repos))
	for _, r := range p.repos {
		repos = append(repos, r)
	}
	p.mu.RUnlock()
	for _, r := range repos {
		p.noteError(r, err)
	}
}
