package api

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
	"github.com/versatile-sh/mitoshi/internal/view"
)

const (
	loaderWorkers   = 4
	loaderEntries   = 4096
	loaderFetchWait = time.Minute
	loaderLiveTTL   = 30 * time.Second
	loaderFailTTL   = 15 * time.Second
	lightWait       = 1500 * time.Millisecond
	testsTTL        = 5 * time.Minute
)

type runJobsReader interface {
	RunJobs(ctx context.Context, repo string, id int64, attempt int) (model.Run, error)
}

type loaded[V any] struct {
	val   V
	err   error
	until time.Time
	made  trail.Made
	size  int
}

type loader[V any] struct {
	now      func() time.Time
	fetch    func(ctx context.Context, ref scanRef) (V, error)
	ttl      func(V) time.Duration
	sem      chan struct{}
	mu       sync.Mutex
	done     map[string]loaded[V]
	order    []string
	inflight map[string]*load[V]
	limit    int
	held     int
	size     func(V) int
	local    bool
}

type load[V any] struct {
	done chan struct{}
	got  *loaded[V]
}

func newLoader[V any](now func() time.Time, fetch func(ctx context.Context, ref scanRef) (V, error), ttl func(V) time.Duration) *loader[V] {
	return &loader[V]{
		now: now, fetch: fetch, ttl: ttl,
		sem:      make(chan struct{}, loaderWorkers),
		done:     map[string]loaded[V]{},
		inflight: map[string]*load[V]{},
	}
}

func (l *loader[V]) within(limit int, size func(V) int) *loader[V] {
	l.limit, l.size = limit, size
	return l
}

func (l *loader[V]) ofHeld() *loader[V] {
	l.local = true
	return l
}

func (l *loader[V]) lasting(e loaded[V]) loaded[V] {
	if e.err != nil {
		e.until = l.now().Add(loaderFailTTL)
	} else if d := l.ttl(e.val); d > 0 {
		e.until = l.now().Add(d)
	}
	return e
}

func refKey(ref scanRef) string {
	key := ref.rs.RunRef.Repo + "#" + strconv.FormatInt(ref.rs.ID, 10) + "#" + strconv.Itoa(ref.rs.Attempt)
	if ref.rs.Conclusion == model.ConclusionActionRequired {
		key += "#waits"
	}
	return key
}

func (l *loader[V]) cached(ctx context.Context, key string) (loaded[V], bool) {
	e, ok := l.done[key]
	if !ok || (!e.until.IsZero() && !l.now().Before(e.until)) || !e.made.Take(ctx) {
		return loaded[V]{}, false
	}
	return e, true
}

func (l *loader[V]) store(key string, e loaded[V]) {
	if l.size != nil && e.err == nil {
		e.size = l.size(e.val)
	}
	if old, ok := l.done[key]; ok {
		l.held -= old.size
		l.order = slices.DeleteFunc(l.order, func(k string) bool { return k == key })
	}
	l.order = append(l.order, key)
	l.done[key], l.held = e, l.held+e.size
	for len(l.order) > loaderEntries || l.size != nil && l.held > l.limit {
		l.held -= l.done[l.order[0]].size
		delete(l.done, l.order[0])
		l.order = l.order[1:]
	}
}

func (l *loader[V]) start(ctx context.Context, ref scanRef) (loaded[V], *load[V]) {
	key := refKey(ref)
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.cached(ctx, key); ok {
		return e, nil
	}
	if ld, ok := l.inflight[key]; ok {
		return loaded[V]{}, ld
	}
	ld := &load[V]{done: make(chan struct{})}
	l.inflight[key] = ld
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), loaderFetchWait)
	bg, made := trail.Making(bg)
	go func() {
		defer cancel()
		l.sem <- struct{}{}
		val, err := l.fetch(bg, ref)
		<-l.sem
		var limited *github.RateLimitError
		if errors.As(err, &limited) {
			l.mu.Lock()
			delete(l.inflight, key)
			l.mu.Unlock()
			close(ld.done)
			return
		}
		e := l.lasting(loaded[V]{val: val, err: err, made: made()})
		l.mu.Lock()
		ld.got = &e
		l.store(key, e)
		delete(l.inflight, key)
		l.mu.Unlock()
		close(ld.done)
	}()
	return loaded[V]{}, ld
}

func (l *loader[V]) result(ctx context.Context, key string) (loaded[V], bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cached(ctx, key)
}

type outcome[V any] struct {
	val     V
	err     error
	pending bool
}

func (l *loader[V]) each(ctx context.Context, refs []scanRef, wait time.Duration) []outcome[V] {
	if ahead.Is(ctx) {
		return l.eachAhead(ctx, refs)
	}
	out, loads := make([]outcome[V], len(refs)), make([]*load[V], len(refs))
	for i, ref := range refs {
		e, ld := l.start(ctx, ref)
		out[i], loads[i] = outcome[V]{val: e.val, err: e.err, pending: ld != nil}, ld
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
wait:
	for _, ld := range loads {
		if ld == nil {
			continue
		}
		select {
		case <-ld.done:
		case <-timer.C:
			break wait
		case <-ctx.Done():
			break wait
		}
	}
	for i, ld := range loads {
		if ld == nil {
			continue
		}
		select {
		case <-ld.done:
			if e := ld.got; e != nil {
				e.made.Note(ctx)
				out[i] = outcome[V]{val: e.val, err: e.err}
			}
		default:
		}
	}
	return out
}

func (l *loader[V]) gather(ctx context.Context, refs []scanRef, wait time.Duration) (vals []V, failed, pending int) {
	for _, o := range l.each(ctx, refs, wait) {
		switch {
		case o.pending:
			pending++
		case o.err != nil:
			failed++
		default:
			vals = append(vals, o.val)
		}
	}
	return vals, failed, pending
}

func (l *loader[V]) reading() map[string]bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	keys := make(map[string]bool, len(l.inflight))
	for key := range l.inflight {
		keys[key] = true
	}
	return keys
}

func (l *loader[V]) keep(key string, val V, made trail.Made) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.store(key, loaded[V]{val: val, made: made})
}

func (l *loader[V]) one(ctx context.Context, ref scanRef) (V, error) {
	o := l.each(ctx, []scanRef{ref}, loaderFetchWait)[0]
	if o.pending {
		return o.val, errors.New("run unavailable")
	}
	return o.val, o.err
}

func runViewTTL(v model.RunView) time.Duration {
	if v.Run.Status == model.StatusCompleted {
		return 0
	}
	return loaderLiveTTL
}

func (s *Handlers) fetchRun(ctx context.Context, ref scanRef) (model.RunView, error) {
	if rj, ok := s.deps.Hub.(runJobsReader); ok {
		run, err := rj.RunJobs(ctx, ref.repo, ref.rs.ID, ref.rs.Attempt)
		if !errors.Is(err, errors.ErrUnsupported) {
			if err != nil {
				return model.RunView{}, err
			}
			jobs := make([]model.JobView, 0, len(run.Jobs))
			for _, j := range run.Jobs {
				jobs = append(jobs, model.JobView{Job: j})
			}
			return model.RunView{Run: run, Jobs: jobs, Analysis: model.Analysis{Engine: model.LightEngine}}, nil
		}
	}
	return s.deps.Hub.View(ctx, ref.repo, ref.rs.ID, ref.rs.Attempt)
}

func (s *Handlers) lightRuns(ctx context.Context, refs []scanRef) (views []model.RunView, failed, pending int) {
	views, failed, pending = s.loader.gather(ctx, refs, s.lightWait)
	at := s.now()
	out := make([]model.RunView, len(views))
	for i, v := range views {
		if v.At.IsZero() {
			v.At = at
		}
		out[i] = v
	}
	return out, failed, pending
}

func (s *Handlers) timedRuns(ctx context.Context, refs []scanRef) (views []model.RunView, failed, pending int) {
	views, failed, pending = s.loader.gather(ctx, refs, s.lightWait)
	now := s.now()
	out := make([]model.RunView, len(views))
	for i, v := range views {
		if v.Analysis.Unread() {
			built := view.Build(model.Input{Run: v.Run, Now: now}, nil)
			built.Rev = v.Rev
			v = built
		}
		out[i] = v
	}
	return out, failed, pending
}
