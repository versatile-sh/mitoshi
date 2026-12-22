package e2e

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	recentBytes = 64 << 20
	recentRuns  = 512
)

type recentItem struct {
	key   string
	by    string
	rec   *model.E2ERecord
	size  int
	until time.Time
	made  trail.Made
}

type recent struct {
	now    func() time.Time
	budget int

	mu    sync.Mutex
	items []recentItem
}

func newRecent(now func() time.Time) *recent { return &recent{now: now, budget: recentBytes} }

func (r *recent) drop(key string) {
	now := r.now()
	r.items = slices.DeleteFunc(r.items, func(it recentItem) bool { return it.key == key || !now.Before(it.until) })
}

func (r *recent) get(ctx context.Context, key, by string) (*model.E2ERecord, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.drop("")
	i := slices.IndexFunc(r.items, func(it recentItem) bool { return it.key == key })
	if i < 0 {
		return nil, false
	}
	if r.items[i].by != by {
		r.items = slices.Delete(r.items, i, i+1)
		return nil, false
	}
	if !r.items[i].made.Take(ctx) {
		return nil, false
	}
	return r.items[i].rec, true
}

func (r *recent) put(key, by string, rec *model.E2ERecord, ttl time.Duration, made trail.Made) {
	it := recentItem{key: key, by: by, rec: rec, until: r.now().Add(ttl), made: made}
	if rec != nil {
		it.size = e2ereport.Weight(*rec)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.drop(key)
	r.items = append(r.items, it)
	used, first := it.size, len(r.items)-1
	for first > 0 && len(r.items)-first < recentRuns && used+r.items[first-1].size <= r.budget {
		first--
		used += r.items[first].size
	}
	r.items = slices.Delete(r.items, 0, first)
}
