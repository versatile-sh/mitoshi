package memo

import (
	"slices"
	"sync"
	"time"
)

type weighed[V any] struct {
	key    string
	v      V
	weight int
	until  time.Time
}

// Weighted keeps the newest values within a budget of weight, each until its own time; the newest always stays.
type Weighted[V any] struct {
	now    func() time.Time
	budget int
	most   int
	weigh  func(V) int

	mu    sync.Mutex
	items []weighed[V]
}

// NewWeighted returns an empty Weighted for at most this many values whose weights, by weigh, add up to budget.
func NewWeighted[V any](budget, most int, weigh func(V) int, now func() time.Time) *Weighted[V] {
	return &Weighted[V]{now: now, budget: budget, most: most, weigh: weigh}
}

func (w *Weighted[V]) drop(key string) {
	now := w.now()
	w.items = slices.DeleteFunc(w.items, func(it weighed[V]) bool { return it.key == key || !now.Before(it.until) })
}

// Get returns the value under key and whether it is kept and not over its time.
func (w *Weighted[V]) Get(key string) (V, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, it := range w.items {
		if it.key == key && w.now().Before(it.until) {
			return it.v, true
		}
	}
	var none V
	return none, false
}

// Put keeps v under key for ttl and lets the oldest values go when they do not fit any more.
func (w *Weighted[V]) Put(key string, v V, ttl time.Duration) {
	it := weighed[V]{key: key, v: v, weight: w.weigh(v), until: w.now().Add(ttl)}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.drop(key)
	w.items = append(w.items, it)
	sum, first := it.weight, len(w.items)-1
	for first > 0 && len(w.items)-first < w.most && sum+w.items[first-1].weight <= w.budget {
		first--
		sum += w.items[first].weight
	}
	w.items = slices.Delete(w.items, 0, first)
}
