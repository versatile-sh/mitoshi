package memo

import (
	"context"
	"maps"
	"sync"
	"time"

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
}

// Cache is a string-keyed map whose entries expire after a TTL and which holds at most 512 entries.
type Cache[V any] struct {
	mu  sync.Mutex
	ttl time.Duration
	now func() time.Time
	m   map[string]cacheEntry[V]
}

// NewCache returns an empty Cache whose entries expire after ttl, timed by now.
func NewCache[V any](ttl time.Duration, now func() time.Time) *Cache[V] {
	return &Cache[V]{ttl: ttl, now: now, m: map[string]cacheEntry[V]{}}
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
	c.mu.Lock()
	e, ok := c.m[key]
	ok = ok && c.now().Before(e.until)
	c.mu.Unlock()
	if !ok || !e.made.Take(ctx) || github.Asked(ctx) {
		var zero V
		return zero, false
	}
	return e.v, true
}

// Note records for the answer under ctx what the value under key was made from; its reader is told to read again when something of that changed since.
func (c *Cache[V]) Note(ctx context.Context, key string) {
	c.mu.Lock()
	made := c.m[key].made
	c.mu.Unlock()
	made.Note(ctx)
}

// Of returns the value that Held returns, or else what read makes, which is kept unless it failed.
func (c *Cache[V]) Of(ctx context.Context, key string, read func(ctx context.Context) (V, error)) (V, error) {
	if v, ok := c.Held(ctx, key); ok {
		return v, nil
	}
	inner, made := trail.Making(ctx)
	v, err := read(inner)
	if err == nil {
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

func (c *Cache[V]) put(key string, v V, made trail.Made) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	maps.DeleteFunc(c.m, func(_ string, e cacheEntry[V]) bool { return !now.Before(e.until) })
	for k := range c.m {
		if len(c.m) < apiCacheEntries {
			break
		}
		delete(c.m, k)
	}
	c.m[key] = cacheEntry[V]{v: v, until: now.Add(c.ttl), made: made}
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
