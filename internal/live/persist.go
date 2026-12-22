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
	p.persist(kindView, viewKey(repo, watchKey{v.Run.ID, v.Run.Attempt}), v)
	if k.attempt == 0 {
		p.persist(kindLatest, latestKey(repo, v.Run.ID), v.Run.Attempt)
	}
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

func (p *Poller) heldView(r *repoState, w *watch) (model.RunView, bool) {
	r.mu.Lock()
	has, view := w.has, w.view
	r.mu.Unlock()
	if has {
		return view, true
	}
	return p.warmView(r, w)
}

// warmView takes the view of w from the store. One that goes on, or that may not be the latest attempt any more, is taken only while the poller runs and can look at it again.
func (p *Poller) warmView(r *repoState, w *watch) (model.RunView, bool) {
	attempts := []int{w.key.attempt}
	if w.key.attempt == 0 {
		read, listed := p.latestAttempts(r, w.key.id)
		attempts = []int{max(read, listed), read}
	}
	for _, attempt := range attempts {
		if attempt == 0 {
			continue
		}
		var v model.RunView
		at, ok := p.loadAt(kindView, viewKey(r.name, watchKey{w.key.id, attempt}), &v)
		ended := v.Run.Status == model.StatusCompleted
		if !ok || (!ended || w.key.attempt == 0) && p.life() == nil {
			continue
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if w.has {
			return w.view, true
		}
		w.rev++
		v.Rev = w.rev
		w.run, w.view, w.has, w.lastFetch = v.Run, v, true, at
		w.done, w.completed, w.stale = ended, ended, !ended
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
