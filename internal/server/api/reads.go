package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	readWorkers  = 4
	readTimeout  = 2 * time.Minute
	readWait     = 2 * time.Second
	readFailLife = time.Minute
	readsKept    = 256
)

type readOf[V any] struct {
	val   V
	err   error
	since time.Time
	until time.Time
}

type fetchOf[K comparable, V any] func(ctx context.Context, key K, since time.Time, last *readOf[V]) (V, time.Time, error)

type reads[K comparable, V any] struct {
	now   func() time.Time
	life  time.Duration
	wait  time.Duration
	fetch fetchOf[K, V]
	turn  chan struct{}
	mu    sync.Mutex
	kept  map[K]readOf[V]
	busy  map[K]chan struct{}
}

func newReads[K comparable, V any](now func() time.Time, life time.Duration, fetch fetchOf[K, V]) *reads[K, V] {
	return &reads[K, V]{
		now: now, life: life, wait: readWait, fetch: fetch, turn: make(chan struct{}, readWorkers),
		kept: map[K]readOf[V]{}, busy: map[K]chan struct{}{},
	}
}

func (r *reads[K, V]) fresh(key K, since time.Time) (readOf[V], bool) {
	e, ok := r.kept[key]
	return e, ok && r.now().Before(e.until) && !since.Before(e.since)
}

func (r *reads[K, V]) last(key K) (V, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.kept[key]
	return e.val, ok && e.err == nil
}

func (r *reads[K, V]) start(ctx context.Context, key K, since time.Time) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.fresh(key, since); ok {
		return nil
	}
	if ch, ok := r.busy[key]; ok {
		return ch
	}
	var last *readOf[V]
	if e, ok := r.kept[key]; ok {
		last = &e
	}
	ch := make(chan struct{})
	r.busy[key] = ch
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
	go func() {
		defer cancel()
		r.turn <- struct{}{}
		val, from, err := r.fetch(bg, key, since, last)
		<-r.turn
		r.keep(key, readOf[V]{val: val, err: err, since: from})
		close(ch)
	}()
	return ch
}

func (r *reads[K, V]) keep(key K, e readOf[V]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	e.until = now.Add(r.life)
	if e.err != nil {
		e.since, e.until = time.Time{}, now.Add(readFailLife)
	}
	delete(r.kept, key)
	delete(r.busy, key)
	var oldest K
	var until time.Time
	for k, v := range r.kept {
		if now.Sub(v.until) > r.life {
			delete(r.kept, k)
		} else if until.IsZero() || v.until.Before(until) {
			oldest, until = k, v.until
		}
	}
	if len(r.kept) >= readsKept {
		delete(r.kept, oldest)
	}
	r.kept[key] = e
}

func (r *reads[K, V]) gather(ctx context.Context, keys []K, since time.Time) map[K]readOf[V] {
	chans := make([]chan struct{}, len(keys))
	for i, key := range keys {
		chans[i] = r.start(ctx, key, since)
	}
	timer := time.NewTimer(r.wait)
	defer timer.Stop()
wait:
	for _, ch := range chans {
		if ch == nil {
			continue
		}
		select {
		case <-ch:
		case <-timer.C:
			break wait
		case <-ctx.Done():
			break wait
		}
	}
	out := make(map[K]readOf[V], len(keys))
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, key := range keys {
		if e, ok := r.fresh(key, since); ok {
			out[key] = e
		}
	}
	return out
}

func stateOf[V any](repos []string, got map[string]readOf[V], what, needs string) model.ReadState {
	st := model.ReadState{Repositories: len(repos)}
	for _, repo := range repos {
		switch e, ok := got[repo]; {
		case !ok:
			st.Pending++
		case e.err != nil:
			st.Unavailable++
			if st.Reason == "" {
				st.Reason = unreadReason(e.err, what, needs)
			}
		default:
			st.Read++
		}
	}
	return st
}

func unreadReason(err error, what, needs string) string {
	var api *github.APIError
	var rate *github.RateLimitError
	switch {
	case errors.As(err, &api) && (api.Status == http.StatusForbidden || api.Status == http.StatusNotFound):
		return "The token may not read the " + what + " (HTTP " + strconv.Itoa(api.Status) + "). It needs " + needs + "."
	case errors.As(err, &rate):
		return "The GitHub request budget is spent until " + rate.Reset.UTC().Format("15:04") + " UTC, so the " + what + " were not read."
	case errors.Is(err, errors.ErrUnsupported):
		return "This source has no " + what + "."
	}
	return "The " + what + " could not be read."
}

func sourceFor[T any](s *Handlers, repo string) (T, bool) {
	var none T
	d, ok := s.diagSource(repo)
	if !ok {
		return none, false
	}
	src, ok := any(d).(T)
	return src, ok
}
