package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/trail"
)

const keptPrefix = "kept|"

// kept describes a value that is not the body of one address: its name, how often GitHub is asked for it and how.
// A poller asks every time unless young is set, slower lengthens every for a value read at the given time, and a value that does not hold is waited for once it is old.
type kept[T any] struct {
	key, repo string
	every     time.Duration
	slower    func(at time.Time) time.Duration
	young     bool
	ask       func(ctx context.Context) (T, error)
	holds     func(v T) bool
}

// keep answers k as the client answers an address: from what is held when the mode of ctx allows it, asking GitHub behind the answer once every k.every.
func keep[T any](ctx context.Context, c *Client, k kept[T]) (T, error) {
	key, mode, checks := keptPrefix+k.key, c.modeOf(ctx), c.behind.ended.Load()
	e, v, hit := heldValue[T](ctx, c, key)
	if hit && k.slower != nil {
		k.every = k.slower(e.at)
	}
	outdated := hit && c.behind.outdated(k.repo, e.at)
	young := hit && !outdated && c.now().Sub(e.at) < k.every
	switch {
	case mode == modeWait && young && k.young, mode == modeHeld && hit && !outdated:
		trail.Used(ctx, key, e.at)
		return v, nil
	case mode == modeStale && hit && (young || k.holds == nil || k.holds(v)):
		c.check(ctx, question{key: key, repo: k.repo, at: e.at, gap: k.every, ask: func(ctx context.Context) trail.Outcome {
			res, _ := c.together(ctx, key, func() (readResult, error) { return askKept(ctx, c, key, k) })
			return res.outcome()
		}})
		if c.behind.ended.Load() != checks {
			if newer, nv, held := heldValue[T](ctx, c, key); held {
				e, v = newer, nv
			}
		}
		trail.Used(ctx, key, e.at)
		return v, nil
	}
	res, err := c.together(ctx, key, func() (readResult, error) { return askKept(ctx, c, key, k) })
	trail.Used(ctx, key, c.now())
	if res.firstToTell() {
		c.tell(ctx, k.repo, key, trail.Changed)
	}
	var out T
	if err != nil {
		return out, err
	}
	if json.Unmarshal(res.body, &out) != nil {
		return out, errors.New("github: decoding kept value failed")
	}
	return out, nil
}

func heldValue[T any](ctx context.Context, c *Client, key string) (cacheEntry, T, bool) {
	var v T
	e, hit := c.lookup(ctx, key)
	if !hit || json.Unmarshal(e.body, &v) != nil {
		var zero T
		return cacheEntry{}, zero, false
	}
	return e, v, true
}

func askKept[T any](ctx context.Context, c *Client, key string, k kept[T]) (readResult, error) {
	before, hit := c.lookup(ctx, key)
	inner := trail.Without(ctx)
	if c.modeOf(ctx) != modeAsk {
		inner = Waiting(ctx)
	}
	v, err := k.ask(inner)
	if err != nil {
		return readResult{found: trail.Failed}, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return readResult{found: trail.Failed}, errors.New("github: encoding kept value failed")
	}
	c.save(ctx, key, cacheEntry{body: raw})
	res := readResult{body: raw, found: trail.Changed}
	switch {
	case hit && bytes.Equal(before.body, raw):
		res.found = trail.Same
	case hit:
		res.news = new(atomic.Bool)
	}
	return res, nil
}
