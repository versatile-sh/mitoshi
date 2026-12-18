package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/store"
)

const bookkeepingTimeout = 10 * time.Second

type backend interface {
	insert(ctx context.Context, s Spec) (bool, error)
	claim(ctx context.Context, kinds []string, n int, worker string, lease time.Duration) ([]Job, error)
	extend(ctx context.Context, j Job, worker string, lease time.Duration) (bool, error)
	complete(ctx context.Context, j Job, worker string) error
	fail(ctx context.Context, j Job, worker, msg string, delay time.Duration, dead bool) error
	release(ctx context.Context, j Job, worker string) error
	reap(ctx context.Context) error
	stats(ctx context.Context) ([]Depth, error)
	dead(ctx context.Context, limit int) ([]Job, error)
	retry(ctx context.Context, id int64) (bool, error)
}

type waker interface {
	wakeups(ctx context.Context) <-chan struct{}
}

type engine struct {
	cfg         Config
	be          backend
	worker      string
	mu          sync.Mutex
	handlers    map[string]Handler
	started     bool
	wake        chan struct{}
	slot        chan struct{}
	wg          sync.WaitGroup
	m           *metrics
	noHeartbeat bool
}

func newEngine(cfg Config, be backend) *engine {
	host, _ := os.Hostname()
	var b [4]byte
	_, _ = rand.Read(b[:])
	return &engine{
		cfg: cfg.withDefaults(), be: be, handlers: map[string]Handler{},
		worker: fmt.Sprintf("%s-%d-%s", host, os.Getpid(), hex.EncodeToString(b[:])),
		wake:   make(chan struct{}, 1), slot: make(chan struct{}, 1), m: newMetrics(),
	}
}

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

func (e *engine) Enqueue(ctx context.Context, s Spec) (bool, error) {
	s, err := s.normalized(e.cfg)
	if err != nil {
		return false, err
	}
	ok, err := e.be.insert(ctx, s)
	if ok {
		poke(e.wake)
	}
	return ok, err
}

func (e *engine) Handle(kind string, h Handler) error {
	if kind == "" || h == nil {
		return fmt.Errorf("%w: handler needs a kind and a function", ErrInvalidSpec)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.started {
		return ErrRunning
	}
	e.handlers[kind] = h
	return nil
}

func (e *engine) Stats(ctx context.Context) ([]Depth, error) { return e.be.stats(ctx) }

func (e *engine) Dead(ctx context.Context, limit int) ([]Job, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	return e.be.dead(ctx, limit)
}

func (e *engine) Retry(ctx context.Context, id int64) (bool, error) {
	ok, err := e.be.retry(ctx, id)
	if ok {
		poke(e.wake)
	}
	return ok, err
}

func (e *engine) Run(ctx context.Context) error {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return ErrRunning
	}
	e.started = true
	kinds := make([]string, 0, len(e.handlers))
	for k := range e.handlers {
		kinds = append(kinds, k)
	}
	e.mu.Unlock()
	sort.Strings(kinds)
	var external <-chan struct{}
	if w, ok := e.be.(waker); ok {
		external = w.wakeups(ctx)
	}
	tick := time.NewTicker(e.cfg.Poll)
	defer tick.Stop()
	sem := make(chan struct{}, e.cfg.Workers)
	var lastReap time.Time
	for ctx.Err() == nil {
		if now := time.Now(); now.Sub(lastReap) >= e.cfg.Poll {
			lastReap = now
			if err := e.be.reap(ctx); err != nil && ctx.Err() == nil {
				e.m.error()
			}
		}
		if free := cap(sem) - len(sem); free > 0 && len(kinds) > 0 {
			jobs, err := e.be.claim(ctx, kinds, free, e.worker, e.cfg.Lease)
			if err != nil && ctx.Err() == nil {
				e.m.error()
			}
			for _, j := range jobs {
				sem <- struct{}{}
				e.wg.Add(1)
				go e.work(ctx, j, sem)
			}
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		case <-e.wake:
		case <-e.slot:
		case _, ok := <-external:
			if !ok {
				external = nil
			}
		}
	}
	e.wg.Wait()
	return nil
}

func (e *engine) invoke(ctx context.Context, j Job) (err error) {
	e.mu.Lock()
	h := e.handlers[j.Kind]
	e.mu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("queue: handler panic: %v", r)
		}
	}()
	if j.Tenant != SystemTenant {
		ctx = store.WithTenant(ctx, j.Tenant)
	}
	return h(ctx, j)
}

func (e *engine) heartbeat(ctx context.Context, cancel context.CancelFunc, j Job, done chan<- struct{}) {
	defer close(done)
	t := time.NewTicker(max(e.cfg.Lease/3, time.Millisecond))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if ok, err := e.be.extend(ctx, j, e.worker, e.cfg.Lease); err == nil && !ok {
				cancel()
				return
			}
		}
	}
}

func (e *engine) work(parent context.Context, j Job, sem chan struct{}) {
	defer func() {
		<-sem
		e.wg.Done()
		poke(e.slot)
	}()
	ctx, cancel := context.WithCancel(parent)
	hb := make(chan struct{})
	if e.noHeartbeat {
		close(hb)
	} else {
		go e.heartbeat(ctx, cancel, j, hb)
	}
	start := time.Now()
	err := e.invoke(ctx, j)
	cancel()
	<-hb
	e.m.observe(j.Kind, time.Since(start))
	bk, stop := context.WithTimeout(context.WithoutCancel(parent), bookkeepingTimeout)
	defer stop()
	switch {
	case err == nil:
		_ = e.be.complete(bk, j, e.worker)
	case parent.Err() != nil:
		_ = e.be.release(bk, j, e.worker)
	default:
		dead := IsPermanent(err) || j.Attempt >= j.MaxAttempts
		if dead {
			e.m.died(j.Kind)
		}
		_ = e.be.fail(bk, j, e.worker, clip(err.Error()), e.cfg.backoff(j.Attempt), dead)
	}
}

func (e *engine) WriteMetrics(w io.Writer) {
	depths, err := func() ([]Depth, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return e.be.stats(ctx)
	}()
	fmt.Fprintln(w, "# HELP mitoshi_queue_depth Stored jobs by queue and state.")
	fmt.Fprintln(w, "# TYPE mitoshi_queue_depth gauge")
	if err == nil {
		for _, d := range depths {
			fmt.Fprintf(w, "mitoshi_queue_depth{queue=%q,state=%q} %d\n", d.Queue, d.State, d.Count)
		}
	}
	e.m.write(w)
}
