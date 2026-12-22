package memo

import (
	"sync"
	"time"
)

// APICacheTTL is the default lifetime of an API response cache entry.
const APICacheTTL = 30 * time.Second

const apiCacheEntries = 512

type cacheEntry[V any] struct {
	v     V
	until time.Time
}

// Cache is a string-keyed map whose entries expire after a TTL and which holds at most 512 entries.
type Cache[V any] struct {
	mu  sync.Mutex
	ttl time.Duration
	now func() time.Time
	m   map[string]cacheEntry[V]

	sweep time.Time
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

// Put stores v under key for the TTL. It drops expired entries once per TTL and when the cache is full, then arbitrary ones.
func (c *Cache[V]) Put(key string, v V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if len(c.m) >= apiCacheEntries || !now.Before(c.sweep) {
		c.sweep = now.Add(c.ttl)
		for k, e := range c.m {
			if !now.Before(e.until) {
				delete(c.m, k)
			}
		}
		for k := range c.m {
			if len(c.m) < apiCacheEntries {
				break
			}
			delete(c.m, k)
		}
	}
	c.m[key] = cacheEntry[V]{v: v, until: now.Add(c.ttl)}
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
