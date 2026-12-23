package api

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	readWorkers  = 4
	readTimeout  = 15 * time.Minute
	readWait     = 2 * time.Second
	readFailLife = time.Minute
	readsKept    = 256
)

type readOf[V any] struct {
	val   V
	err   error
	since time.Time
	until time.Time
	made  trail.Made
}

type fetchOf[K comparable, V any] func(ctx context.Context, key K, since time.Time, last *readOf[V]) (V, time.Time, error)

type readTurn[K comparable] struct {
	key   K
	asked bool
}

type reading[V any] struct {
	done chan struct{}
	got  readOf[V]
}

type reads[K comparable, V any] struct {
	now     func() time.Time
	life    time.Duration
	wait    time.Duration
	settled bool
	fetch   fetchOf[K, V]
	turn    chan struct{}
	mu      sync.Mutex
	kept    map[K]readOf[V]
	busy    map[readTurn[K]]*reading[V]
}

func newReads[K comparable, V any](now func() time.Time, life time.Duration, fetch fetchOf[K, V]) *reads[K, V] {
	return &reads[K, V]{
		now: now, life: life, wait: readWait, fetch: fetch, turn: make(chan struct{}, readWorkers),
		kept: map[K]readOf[V]{}, busy: map[readTurn[K]]*reading[V]{},
	}
}

func (r *reads[K, V]) unchanging() *reads[K, V] {
	r.settled = true
	return r
}

func (r *reads[K, V]) asked(ctx context.Context) bool { return !r.settled && github.Asked(ctx) }

func (r *reads[K, V]) fresh(ctx context.Context, key K, since time.Time) (readOf[V], bool) {
	e, ok := r.kept[key]
	return e, ok && r.now().Before(e.until) && !since.Before(e.since) && !r.asked(ctx) && e.made.Take(ctx)
}

func (r *reads[K, V]) last(key K) (V, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.kept[key]
	return e.val, ok && e.err == nil
}

func (r *reads[K, V]) start(ctx context.Context, key K, since time.Time) (readOf[V], *reading[V]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.fresh(ctx, key, since); ok {
		return e, nil
	}
	turn := readTurn[K]{key, r.asked(ctx)}
	if b, ok := r.busy[turn]; ok {
		return readOf[V]{}, b
	}
	var last *readOf[V]
	if e, ok := r.kept[key]; ok {
		last = &e
	}
	b := &reading[V]{done: make(chan struct{})}
	r.busy[turn] = b
	bg, made := trail.Making(context.WithoutCancel(ctx))
	go func() {
		r.turn <- struct{}{}
		own, cancel := context.WithTimeout(bg, readTimeout)
		defer cancel()
		val, from, err := r.fetch(own, key, since, last)
		<-r.turn
		b.got = r.keep(turn, readOf[V]{val: val, err: cmp.Or(err, own.Err()), since: from, made: made()})
		close(b.done)
	}()
	return readOf[V]{}, b
}

func (r *reads[K, V]) early(ctx context.Context, key K, since time.Time) {
	if !ahead.Is(ctx) {
		r.start(ctx, key, since)
	}
}

func (r *reads[K, V]) keep(turn readTurn[K], e readOf[V]) readOf[V] {
	key := turn.key
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	e.until = now.Add(r.life)
	if e.err != nil {
		e.since, e.until = time.Time{}, now.Add(readFailLife)
	}
	delete(r.kept, key)
	delete(r.busy, turn)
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
	return e
}

func (r *reads[K, V]) gather(ctx context.Context, keys []K, since time.Time) map[K]readOf[V] {
	if ahead.Is(ctx) {
		return r.gatherAhead(ctx, keys, since)
	}
	out, busy := make(map[K]readOf[V], len(keys)), make(map[K]*reading[V], len(keys))
	for _, key := range keys {
		if e, b := r.start(ctx, key, since); b != nil {
			busy[key] = b
		} else {
			out[key] = e
		}
	}
	timer := time.NewTimer(r.wait)
	defer timer.Stop()
wait:
	for _, b := range busy {
		select {
		case <-b.done:
		case <-timer.C:
			break wait
		case <-ctx.Done():
			break wait
		}
	}
	for key, b := range busy {
		select {
		case <-b.done:
			if !since.Before(b.got.since) {
				b.got.made.Note(ctx)
				out[key] = b.got
			}
		default:
		}
	}
	return out
}

func stateOf[V any](now time.Time, repos []string, got map[string]readOf[V], what, needs string) model.ReadState {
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
			st.RetryAfterS = sooner(st.RetryAfterS, triedAgain(e.err, e.until, now))
		default:
			st.Read++
		}
	}
	return st
}

func sooner(a, b int) int {
	if a == 0 || b == 0 {
		return max(a, b)
	}
	return min(a, b)
}

func triedAgain(err error, kept, now time.Time) int {
	var api *github.APIError
	var rate *github.RateLimitError
	switch {
	case errors.Is(err, errors.ErrUnsupported), errors.As(err, &api) && api.Status < http.StatusInternalServerError:
		return 0
	case errors.As(err, &rate) && rate.Reset.After(kept):
		kept = rate.Reset
	}
	return max(1, int(math.Ceil(kept.Sub(now).Seconds())))
}

func unreadReason(err error, what, needs string) string {
	var api *github.APIError
	var rate *github.RateLimitError
	var link net.Error
	switch {
	case errors.As(err, &api) && (api.Status == http.StatusForbidden || api.Status == http.StatusNotFound):
		return "The token may not read the " + what + " (HTTP " + strconv.Itoa(api.Status) + "). It needs " + needs + "."
	case errors.As(err, &rate):
		return "The GitHub request budget is spent until " + rate.Reset.UTC().Format("15:04") + " UTC, so the " + what + " were not read."
	case errors.Is(err, errors.ErrUnsupported):
		return "This source has no " + what + "."
	case errors.As(err, &api) && api.Status >= http.StatusInternalServerError:
		return "GitHub failed (HTTP " + strconv.Itoa(api.Status) + "), so the " + what + " were not read."
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &link):
		return "GitHub did not answer in time, or could not be reached from this server, so the " + what + " were not read."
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
