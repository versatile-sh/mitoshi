package engine

import (
	"context"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	vtcTimeout  = 5 * time.Second
	vtcCacheCap = 1024
)

type vtcSource interface {
	RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error)
}

type vtcCache struct {
	mu    sync.Mutex
	byRun map[model.RunRef][]model.VTCRun
	order []model.RunRef
}

func (c *vtcCache) get(ref model.RunRef) ([]model.VTCRun, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.byRun[ref]
	return v, ok
}

func (c *vtcCache) put(ref model.RunRef, v []model.VTCRun) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byRun == nil {
		c.byRun = map[model.RunRef][]model.VTCRun{}
	}
	if _, ok := c.byRun[ref]; !ok {
		c.order = append(c.order, ref)
	}
	c.byRun[ref] = v
	c.order = evict(c.order, vtcCacheCap, func(k model.RunRef) { delete(c.byRun, k) })
}

func (e *Engine) vtcRecords(ctx context.Context, run model.Run) (records []model.VTCRun, tooLate bool) {
	src, ok := e.Source.(vtcSource)
	if !ok || run.Status != model.StatusCompleted {
		return nil, false
	}
	if v, ok := e.vtcs.get(run.RunRef); ok {
		return v, false
	}
	own, late, done := within(ctx, vtcTimeout)
	defer done()
	got, err := src.RunTests(model.WithEnded(own, run.CompletedAt), run.Repo, run.ID, nil)
	if err != nil {
		return nil, late()
	}
	e.vtcs.put(run.RunRef, got.VTC)
	return got.VTC, false
}
