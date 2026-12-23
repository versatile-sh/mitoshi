package github

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	keptPrefix = "kept|"
	askSoon    = 3 * time.Second
)

type kept[T any] struct {
	key, group, repo string
	every            time.Duration
	slower           func(at time.Time) time.Duration
	young            bool
	ask              func(ctx context.Context) (T, error)
	holds            func(v T) bool
	soon             func(v T) bool
}

func (k kept[T]) pieces() (key, group string) {
	if k.group != "" {
		group = keptPrefix + k.group
	}
	return keptPrefix + k.key, group
}

func (k kept[T]) used(ctx context.Context, at time.Time) {
	key, group := k.pieces()
	trail.Used(ctx, key, at)
	if group != "" {
		trail.Used(ctx, group, at)
	}
}

func keep[T any](ctx context.Context, c *Client, k kept[T]) (T, error) {
	mode, checks := c.modeOf(ctx), c.behind.ended.Load()
	key, group := k.pieces()
	e, v, hit := heldValue[T](ctx, c, key)
	if hit && k.slower != nil {
		k.every = k.slower(e.at)
	}
	if hit && k.soon != nil && k.soon(v) {
		k.every = min(k.every, askSoon)
	}
	outdated := hit && c.behind.outdated(k.repo, key, group, e.at)
	young := hit && !outdated && c.now().Sub(e.at) < k.every
	switch {
	case mode == modeWait && young && k.young, mode.held() && hit && !outdated:
		k.used(ctx, e.at)
		return v, nil
	case mode == modeStale && hit && (young || k.holds == nil || k.holds(v)):
		c.check(ctx, question{key: key, group: group, repo: k.repo, at: e.at, gap: k.every, ask: func(ctx context.Context) trail.Outcome {
			res, _ := together(ctx, &c.reads, key, func() (readResult, error) { return askKept(ctx, c, key, k) })
			return res.outcome()
		}})
		if c.behind.ended.Load() != checks {
			if newer, nv, held := heldValue[T](ctx, c, key); held {
				e, v = newer, nv
			}
		}
		k.used(ctx, e.at)
		return v, nil
	}
	var out T
	if ahead.Miss(ctx) {
		return out, ahead.ErrNotHeld
	}
	res, err := together(ctx, &c.reads, key, func() (readResult, error) { return askKept(ctx, c, key, k) })
	k.used(ctx, cmp.Or(res.at, c.now()))
	if res.firstToTell() {
		c.tell(ctx, k.repo, key, trail.Changed)
	}
	c.tellOvertaken(k.repo, key, group, res.at)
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
	began := c.now()
	before, hit := c.lookup(ctx, key)
	inner := trail.Without(ctx)
	if c.modeOf(ctx) != modeAsk {
		inner = Waiting(ctx)
	}
	v, err := k.ask(inner)
	if err = cmp.Or(err, ctx.Err()); err != nil {
		return readResult{found: trail.Failed}, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return readResult{found: trail.Failed}, errors.New("github: encoding kept value failed")
	}
	c.save(ctx, key, cacheEntry{body: raw}, began)
	res := readResult{body: raw, at: began, found: trail.Changed}
	switch {
	case hit && bytes.Equal(before.body, raw):
		res.found = trail.Same
	case hit:
		res.news = new(atomic.Bool)
	}
	return res, nil
}
