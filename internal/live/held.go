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
		return v, v.Run.Over()
	}
	r.mu.Unlock()
	return p.finishedView(r.name, watchKey{id, attempt})
}

// Known returns the last view that was built of one run attempt, finished or not, from memory or from the store; attempt 0 is the newest one.
// Like Held it reads nothing from GitHub and does not watch the run.
func (p *Poller) Known(repo string, id int64, attempt int) (model.RunView, bool) {
	r := p.repo(repo)
	if r == nil || attempt < 0 {
		return model.RunView{}, false
	}
	if attempt == 0 {
		read, listed := p.latestAttempts(r, id)
		attempt = max(read, listed)
	}
	r.mu.Lock()
	w := r.watchOfLocked(id, attempt)
	if w != nil && w.has {
		v := w.view
		r.mu.Unlock()
		return v, true
	}
	r.mu.Unlock()
	v, _, ok := p.loadView(r.name, watchKey{id, attempt})
	return v, ok
}
