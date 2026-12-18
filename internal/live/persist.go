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
	persistWait = 5 * time.Second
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
	if p.opt.Cache == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistWait)
	defer cancel()
	e, ok, err := p.opt.Cache.GetCache(ctx, kind, key)
	return err == nil && ok && json.Unmarshal(e.Body, v) == nil
}

func settledRow(s model.RunSummary) bool {
	return s.Status == model.StatusCompleted && s.Conclusion != "" && s.JobsTotal > 0
}

func (p *Poller) warm(r *repoState) {
	var rows []model.RunSummary
	if !p.load(kindRuns, r.name, &rows) {
		return
	}
	h, ok := hashOf(rows)
	if !ok {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hasRuns, r.runsHash, r.runs = true, h, rows
	r.runsRev++
	for _, row := range rows {
		if settledRow(row) {
			r.counts[row.RunRef] = jobCounts{done: row.JobsDone, total: row.JobsTotal, queueS: row.QueueS, final: true}
		}
	}
}

func (p *Poller) warmView(r *repoState, w *watch) (model.RunView, bool) {
	var v model.RunView
	if w.key.attempt == 0 || !p.load(kindView, viewKey(r.name, w.key), &v) || v.Run.Status != model.StatusCompleted {
		return model.RunView{}, false
	}
	h, _ := hashView(v)
	r.mu.Lock()
	defer r.mu.Unlock()
	if w.has {
		return w.view, true
	}
	w.rev++
	v.Rev = w.rev
	w.run, w.view, w.has, w.hash = v.Run, v, true, h
	w.done, w.completed = true, true
	return v, true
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
