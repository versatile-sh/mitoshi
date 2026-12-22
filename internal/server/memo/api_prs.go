package memo

import (
	"maps"
	"slices"
	"sync"
	"time"
)

// APICacheTTL is the default lifetime of an API response cache entry.
const APICacheTTL = 30 * time.Second

const apiCacheEntries = 512

type cacheEntry[V any] struct {
	v     V
	until time.Time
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
func (c *Cache[V]) Put(key string, v V) {
	e := cacheEntry[V]{v: v}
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
