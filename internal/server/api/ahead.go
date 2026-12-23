package api

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const aheadWorkers = 4

func fewAtOnce(ctx context.Context, n int, read func(i int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(n, aheadWorkers) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
				read(i)
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		ahead.Miss(ctx)
	}
}

func (s *Handlers) storeLater(ctx context.Context, run model.Run, job model.Job, jl model.JobLog) {
	if !ahead.Is(ctx) {
		s.deps.StoreLater(run, job, jl)
	}
}

func (l *loader[V]) eachAhead(ctx context.Context, refs []scanRef) []outcome[V] {
	out := make([]outcome[V], len(refs))
	fewAtOnce(ctx, len(refs), func(i int) {
		key := refKey(refs[i])
		e, ok := l.result(ctx, key)
		if !ok {
			inner, made := trail.Making(ctx)
			val, err := l.fetch(inner, refs[i])
			e = l.lasting(loaded[V]{val: val, err: err, made: made()})
			if l.local {
				l.mu.Lock()
				l.store(key, e)
				l.mu.Unlock()
			}
		}
		out[i] = outcome[V]{val: e.val, err: e.err}
	})
	return out
}

func (r *reads[K, V]) readAhead(ctx context.Context, key K, since time.Time) readOf[V] {
	r.mu.Lock()
	e, ok := r.fresh(ctx, key, since)
	kept, known := r.kept[key]
	r.mu.Unlock()
	if ok {
		return e
	}
	var last *readOf[V]
	if known {
		last = &kept
	}
	val, from, err := r.fetch(ctx, key, since, last)
	return readOf[V]{val: val, err: err, since: from}
}

func (r *reads[K, V]) gatherAhead(ctx context.Context, keys []K, since time.Time) map[K]readOf[V] {
	got := make([]readOf[V], len(keys))
	fewAtOnce(ctx, len(keys), func(i int) { got[i] = r.readAhead(ctx, keys[i], since) })
	out := make(map[K]readOf[V], len(keys))
	for i, key := range keys {
		out[key] = got[i]
	}
	return out
}
