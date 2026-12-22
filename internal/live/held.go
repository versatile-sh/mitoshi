package live

import "github.com/versatile-sh/mitoshi/internal/model"

// Held returns the finished view of one run attempt that was built before, from memory or from the store.
// It reads nothing from GitHub and does not watch the run.
func (p *Poller) Held(repo string, id int64, attempt int) (model.RunView, bool) {
	r := p.repo(repo)
	if r == nil || attempt <= 0 {
		return model.RunView{}, false
	}
	r.mu.Lock()
	w := r.watchOfLocked(id, attempt)
	if w != nil && w.has {
		v := w.view
		r.mu.Unlock()
		return v, v.Run.Status == model.StatusCompleted
	}
	r.mu.Unlock()
	var v model.RunView
	if !p.load(kindView, viewKey(r.name, watchKey{id, attempt}), &v) || v.Run.Status != model.StatusCompleted {
		return model.RunView{}, false
	}
	return v, true
}
