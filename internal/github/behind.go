package github

import (
	"context"
	"maps"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	checksAtOnce  = 4
	checksWaiting = 256
	checkWait     = 30 * time.Second
	checkGap      = 10 * time.Second
	maxTried      = 1024
	maxOutdated   = 512
	maxMarks      = 4096
	marksLast     = 10 * time.Minute
)

type question struct {
	key, group, repo string
	at               time.Time
	gap              time.Duration
	ask              func(ctx context.Context) trail.Outcome
}

type behind struct {
	mu      sync.Mutex
	base    context.Context
	queued  map[string]bool
	waiting []question
	running int
	tried   map[string]time.Time
	changed map[string]time.Time
	pieces  map[string]time.Time
	renewed map[string]bool
	ended   atomic.Uint64
}

// Bind ends the questions asked behind answers together with ctx, the life of the server.
func (c *Client) Bind(ctx context.Context) {
	c.behind.mu.Lock()
	defer c.behind.mu.Unlock()
	c.behind.base = ctx
}

// OnChecked registers fn, called when the question about a piece of repo is answered and when a reader who waited found that a held piece changed.
func (c *Client) OnChecked(fn func(ctx context.Context, repo, piece string, found trail.Outcome)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onChecked = fn
}

func (c *Client) tell(ctx context.Context, repo, piece string, found trail.Outcome) {
	c.mu.Lock()
	fn := c.onChecked
	c.mu.Unlock()
	if fn != nil {
		fn(ctx, repo, piece, found)
	}
}

// Outdated says that something of repo changed at GitHub, as a webhook or an action of a person tells: what is held of it is asked for again at its next use.
func (c *Client) Outdated(repo string) {
	b := &c.behind
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.changed == nil || len(b.changed) >= maxOutdated {
		b.changed = map[string]time.Time{}
	}
	b.changed[strings.ToLower(repo)] = c.now()
}

func (b *behind) outdated(repo, key, group string, at time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.outdatedLocked(repo, key, group, at)
}

func (b *behind) outdatedLocked(repo, key, group string, at time.Time) bool {
	changed, ok := b.changed[strings.ToLower(repo)]
	return ok && !at.After(changed) || b.markedLocked(key, at) || b.markedLocked(group, at)
}

func (b *behind) markedLocked(key string, at time.Time) bool {
	if len(b.pieces) == 0 {
		return false
	}
	changed, ok := b.pieces[strings.ToLower(key)]
	return ok && at.Before(changed)
}

func (b *behind) marked(key string, at time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.markedLocked(key, at)
}

func (b *behind) mark(key string, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pieces == nil {
		b.pieces = map[string]time.Time{}
	}
	if len(b.pieces) >= maxMarks {
		maps.DeleteFunc(b.pieces, func(_ string, at time.Time) bool { return now.Sub(at) >= marksLast })
		if len(b.pieces) >= maxMarks {
			clear(b.pieces)
		}
	}
	b.pieces[strings.ToLower(key)] = now
}

func (b *behind) inherit(old *behind) {
	old.mu.Lock()
	changed, pieces := maps.Clone(old.changed), maps.Clone(old.pieces)
	old.mu.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.changed, b.pieces = changed, pieces
}

func (c *Client) check(ctx context.Context, q question) {
	g := c.budget()
	paused := g != nil && g.Pace().Paused
	b := &c.behind
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.queued[q.key] {
		over := b.base != nil && b.base.Err() != nil
		if paused || over || len(b.waiting) >= checksWaiting || !b.dueLocked(q, c.now()) {
			return
		}
		if b.queued == nil {
			b.queued = map[string]bool{}
		}
		b.queued[q.key] = true
		b.waiting = append(b.waiting, q)
		if b.running < checksAtOnce {
			b.running++
			go c.answerBehind()
		}
	}
	trail.Checking(ctx, pieceOf(ctx, q.key))
}

func (b *behind) dueLocked(q question, now time.Time) bool {
	last := q.at
	if t := b.tried[q.key]; t.After(last) {
		last = t
	}
	return now.Sub(last) >= q.gap || b.outdatedLocked(q.repo, q.key, q.group, last)
}

func (c *Client) answerBehind() {
	b := &c.behind
	for {
		b.mu.Lock()
		base := b.base
		if base == nil {
			base = context.Background()
		}
		if len(b.waiting) == 0 || base.Err() != nil {
			b.running--
			if b.running == 0 && base.Err() != nil {
				b.waiting, b.queued = nil, nil
			}
			b.mu.Unlock()
			return
		}
		q := b.waiting[0]
		b.waiting = b.waiting[1:]
		b.mu.Unlock()
		ctx, cancel := context.WithTimeout(base, checkWait)
		began := c.now()
		found := q.ask(ctx)
		cancel()
		b.mu.Lock()
		b.triedLocked(q.key, began)
		delete(b.queued, q.key)
		b.ended.Add(1)
		b.mu.Unlock()
		c.tell(context.Background(), q.repo, q.key, found)
		c.endsChecked(q, found)
		c.tellOvertaken(q.repo, q.key, q.group, began)
	}
}

func (c *Client) tellOvertaken(repo, key, group string, asked time.Time) {
	for _, piece := range []string{key, group, endsOf(key)} {
		if piece != "" && !asked.IsZero() && c.behind.marked(piece, asked) {
			c.tell(context.Background(), repo, piece, trail.Changed)
		}
	}
}

func (b *behind) triedLocked(key string, now time.Time) {
	if b.tried == nil {
		b.tried = map[string]time.Time{}
	}
	if len(b.tried) >= maxTried {
		maps.DeleteFunc(b.tried, func(_ string, at time.Time) bool { return now.Sub(at) >= checkGap })
		if len(b.tried) >= maxTried {
			clear(b.tried)
		}
	}
	b.tried[key] = now
}
