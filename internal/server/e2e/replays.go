package e2e

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/replay"
)

const (
	openReplays = 4
	replaySlots = 2
	maxOpenings = 16
	replayIdle  = 3 * time.Minute
)

// ErrOpening means the recording is still being fetched; the same request answers a moment later.
var ErrOpening = errors.New("e2e: the recording is still being fetched")

// Replay is the recording of one attempt, open and shared by all who step through it. Release must be called once, and the reader not used after it.
type Replay struct {
	*replay.Reader
	Media model.E2EMedia
	Retry int

	key   string
	home  *replays
	stop  context.CancelFunc
	idle  *time.Timer
	users int
	gone  bool
}

// Release gives the recording back; it is closed once nobody used it for a while.
func (r *Replay) Release() {
	r.home.mu.Lock()
	defer r.home.mu.Unlock()
	switch r.users--; {
	case r.users > 0:
	case r.gone:
		r.shut()
	default:
		r.idle.Reset(replayIdle)
	}
}

func (r *Replay) shut() {
	r.idle.Stop()
	r.stop()
	_ = r.Close()
}

type opening struct {
	done chan struct{}
	err  error
}

type openFunc func(ctx context.Context) (*Replay, error)

type replays struct {
	log   *slog.Logger
	slots chan struct{}

	mu      sync.Mutex
	open    []*Replay
	opening map[string]*opening
	closed  bool
}

func newReplays(log *slog.Logger) *replays {
	return &replays{log: log, slots: make(chan struct{}, replaySlots), opening: map[string]*opening{}}
}

func (c *replays) held(key string) *Replay {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lend(key)
}

func (c *replays) lend(key string) *Replay {
	i := slices.IndexFunc(c.open, func(r *Replay) bool { return r.key == key })
	if i < 0 {
		return nil
	}
	r := c.open[i]
	c.open = slices.Insert(slices.Delete(c.open, i, i+1), 0, r)
	r.users++
	r.idle.Stop()
	return r
}

func (c *replays) get(ctx context.Context, key string, open openFunc) (*Replay, error) {
	for range 3 {
		r, wait := c.join(ctx, key, open)
		if r != nil {
			return r, nil
		}
		if wait == nil {
			break
		}
		select {
		case <-wait.done:
			if wait.err != nil {
				return nil, wait.err
			}
		case <-ctx.Done():
			return nil, ErrOpening
		}
	}
	return nil, ErrOpening
}

func (c *replays) join(ctx context.Context, key string, open openFunc) (*Replay, *opening) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r := c.lend(key); r != nil {
		return r, nil
	}
	if ahead.Miss(ctx) {
		return nil, nil
	}
	if o := c.opening[key]; o != nil {
		return nil, o
	}
	if c.closed || len(c.opening) >= maxOpenings {
		return nil, nil
	}
	o := &opening{done: make(chan struct{})}
	c.opening[key] = o
	go c.run(context.WithoutCancel(ctx), key, o, open)
	return nil, o
}

func (c *replays) run(ctx context.Context, key string, o *opening, open openFunc) {
	ctx, stop := context.WithCancel(ctx)
	late := time.AfterFunc(extractTimeout, stop)
	r, err := c.call(ctx, open)
	if !late.Stop() {
		if r != nil {
			_ = r.Close()
		}
		r, err = nil, context.DeadlineExceeded
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.opening, key)
	o.err = err
	close(o.done)
	if r == nil {
		stop()
		return
	}
	r.key, r.home, r.stop = key, c, stop
	r.idle = time.AfterFunc(replayIdle, func() { c.expire(r) })
	if c.closed {
		r.shut()
		return
	}
	c.open = slices.Insert(c.open, 0, r)
	for len(c.open) > openReplays {
		c.drop(len(c.open) - 1)
	}
}

func (c *replays) call(ctx context.Context, open openFunc) (r *Replay, err error) {
	defer func() {
		if recover() != nil {
			c.log.Error("reading a recording panicked")
			r, err = nil, replay.ErrDamaged
		}
	}()
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
		return open(ctx)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *replays) drop(i int) {
	r := c.open[i]
	c.open = slices.Delete(c.open, i, i+1)
	if r.gone = true; r.users == 0 {
		r.shut()
	}
}

func (c *replays) expire(r *Replay) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if i := slices.Index(c.open, r); i >= 0 && r.users == 0 {
		c.drop(i)
	}
}

func (c *replays) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	for len(c.open) > 0 {
		c.drop(0)
	}
}
