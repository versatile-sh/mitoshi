package memo

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

// APICacheTTL is the default lifetime of an API response cache entry.
const APICacheTTL = 30 * time.Second

const apiCacheEntries = 512

type cacheEntry[V any] struct {
	v     V
	until time.Time
	made  trail.Made
	size  int
}

// Cache is a string-keyed map whose entries expire after a TTL and which holds at most 512 entries.
type Cache[V any] struct {
	mu    sync.Mutex
	ttl   time.Duration
	now   func() time.Time
	m     map[string]cacheEntry[V]
	limit int
	size  func(V) int
}

// NewCache returns an empty Cache whose entries expire after ttl, timed by now.
func NewCache[V any](ttl time.Duration, now func() time.Time) *Cache[V] {
	return &Cache[V]{ttl: ttl, now: now, m: map[string]cacheEntry[V]{}}
}

// Within limits the bytes the entries hold together, as size estimates them: the oldest make room, and a value larger than the limit is not kept.
func (c *Cache[V]) Within(limit int, size func(V) int) *Cache[V] {
	c.limit, c.size = limit, size
	return c
}

// Get returns the value stored under key and whether it is present and unexpired.
func (c *Cache[V]) Get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok || !c.now().Before(e.until) {
		var zero V
		return zero, false
	}
	return e.v, true
}

// Held returns the value under key for the answer under ctx, and records what it was made from there.
// It is false for a value made from something that changed since, and for a person who asked GitHub for a fresh one.
func (c *Cache[V]) Held(ctx context.Context, key string) (V, bool) {
	e, ok := c.held(ctx, key)
	return e.v, ok
}

func (c *Cache[V]) held(ctx context.Context, key string) (cacheEntry[V], bool) {
	c.mu.Lock()
	e, ok := c.m[key]
	ok = ok && c.now().Before(e.until)
	c.mu.Unlock()
	if !ok || !e.made.Take(ctx) || github.Asked(ctx) {
		return cacheEntry[V]{}, false
	}
	return e, true
}

// Note records for the answer under ctx what the value under key was made from; its reader is told to read again when something of that changed since.
func (c *Cache[V]) Note(ctx context.Context, key string) {
	c.mu.Lock()
	made := c.m[key].made
	c.mu.Unlock()
	made.Note(ctx)
}

// Of returns the value that Held returns, or else what read makes, which is kept unless it failed, ctx ended meanwhile or it belongs to a read ahead:
// the click after that one looks whether what is held is current.
func (c *Cache[V]) Of(ctx context.Context, key string, read func(ctx context.Context) (V, error)) (V, error) {
	if v, ok := c.Held(ctx, key); ok {
		return v, nil
	}
	if ahead.Is(ctx) {
		return read(ctx)
	}
	inner, made := trail.Making(ctx)
	v, err := read(inner)
	if err = cmp.Or(err, ctx.Err()); err == nil {
		c.put(key, v, made())
	}
	return v, err
}

// DropWhere deletes every entry whose key satisfies match.
func (c *Cache[V]) DropWhere(match func(key string) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.m {
		if match(k) {
			delete(c.m, k)
		}
	}
}

// Put stores v under key for the TTL, evicting the expired entries and, when the cache is still full, an arbitrary one.
func (c *Cache[V]) Put(key string, v V) { c.put(key, v, trail.Made{}) }

func (c *Cache[V]) put(key string, v V, made trail.Made) cacheEntry[V] {
	e := cacheEntry[V]{v: v, made: made}
	if c.size != nil {
		e.size = c.size(v)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	e.until = now.Add(c.ttl)
	maps.DeleteFunc(c.m, func(k string, e cacheEntry[V]) bool { return k == key || !now.Before(e.until) })
	for k := range c.m {
		if len(c.m) < apiCacheEntries {
			break
		}
		delete(c.m, k)
	}
	if c.size == nil || c.makeRoom(e.size) {
		c.m[key] = e
	}
	return e
}

func (c *Cache[V]) makeRoom(size int) bool {
	if size > c.limit {
		return false
	}
	for _, e := range c.m {
		size += e.size
	}
	if size <= c.limit {
		return true
	}
	for _, k := range slices.SortedFunc(maps.Keys(c.m), func(a, b string) int { return c.m[a].until.Compare(c.m[b].until) }) {
		if size <= c.limit {
			break
		}
		size -= c.m[k].size
		delete(c.m, k)
	}
	return true
}

// Size returns the number of stored entries, expired ones included.
func (c *Cache[V]) Size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.m)
}

// Clear removes every entry.
func (c *Cache[V]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.m)
}
