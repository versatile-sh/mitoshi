package api

import (
	"cmp"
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
	bg, made := trail.Making(context.WithoutCancel(ctx))
	go func() {
		l.sem <- struct{}{}
		own, cancel := context.WithTimeout(bg, loaderFetchWait)
		defer cancel()
		val, err := l.fetch(own, ref)
		<-l.sem
		err = cmp.Or(err, own.Err())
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

func withEarlier(refs []scanRef) (all []scanRef, own []int) {
	for _, ref := range refs {
		for _, before := range ref.rs.Before() {
			all = append(all, scanRef{repo: ref.repo, rs: model.RunSummary{RunRef: before}})
		}
		own, all = append(own, len(all)), append(all, ref)
	}
	return all, own
}

func (s *Handlers) lightRuns(ctx context.Context, refs []scanRef) (views []model.RunView, failed, pending int) {
	all, own := withEarlier(refs)
	got, from, now := s.loader.each(ctx, all, s.lightWait), 0, s.now()
	for _, at := range own {
		earlier, asked, o := got[from:at], all[from:at], got[at]
		from = at + 1
		switch {
		case o.pending || o.err == nil && slices.ContainsFunc(earlier, func(e outcome[model.RunView]) bool { return e.pending }):
			pending++
		case o.err != nil:
			failed++
		default:
			v := o.val
			for i, e := range earlier {
				if e.err == nil && e.val.Run.Attempt == asked[i].rs.Attempt {
					v.Run.Earlier = append(v.Run.Earlier, withJobs(e.val))
				}
			}
			if v.At.IsZero() {
				v.At = now
			}
			views = append(views, v)
		}
	}
	return views, failed, pending
}

func (s *Handlers) timedRuns(ctx context.Context, refs []scanRef) (attempts []model.RunView, read, failed, pending int) {
	views, failed, pending := s.lightRuns(ctx, refs)
	now := s.now()
	for _, v := range views {
		run := withJobs(v)
		if run.Attempt < 2 && !v.Analysis.Unread() {
			attempts = append(attempts, v)
			continue
		}
		for _, a := range run.Attempts() {
			built := view.Build(model.Input{Run: a, Now: now}, nil)
			built.Rev = v.Rev
			attempts = append(attempts, built)
		}
	}
	return attempts, len(views), failed, pending
}
