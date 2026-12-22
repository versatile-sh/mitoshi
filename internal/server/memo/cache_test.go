package memo

import (
	"strconv"
	"testing"
	"time"
)

func TestACacheHoldsNoExpiredEntry(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	c := NewCache[int](time.Minute, func() time.Time { return now })
	for i := range 3 {
		c.Put(strconv.Itoa(i), i)
		now = now.Add(30 * time.Second)
	}
	if _, ok := c.Get("0"); ok || c.Size() != 2 {
		t.Errorf("%d entries, the first one expired", c.Size())
	}
	if v, ok := c.Get("2"); !ok || v != 2 {
		t.Errorf("newest = %d, %v", v, ok)
	}
}

func TestACacheKeepsAtMostItsNumberOfEntries(t *testing.T) {
	t.Parallel()
	c := NewCache[int](time.Hour, time.Now)
	for i := range apiCacheEntries + 10 {
		c.Put(strconv.Itoa(i), i)
	}
	if _, ok := c.Get(strconv.Itoa(apiCacheEntries + 9)); !ok || c.Size() != apiCacheEntries {
		t.Errorf("%d entries, the newest kept: %v", c.Size(), ok)
	}
}

func TestACacheWithinALimitDropsTheOldestFirst(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	c := NewCache[string](time.Hour, func() time.Time { return now }).Within(10, func(s string) int { return len(s) })
	put := func(key, value string) {
		c.Put(key, value)
		now = now.Add(time.Second)
	}
	held := func(keys ...string) {
		t.Helper()
		for _, k := range keys {
			if _, ok := c.Get(k); !ok {
				t.Errorf("%s was dropped", k)
			}
		}
		if c.Size() != len(keys) {
			t.Errorf("%d entries, want %v", c.Size(), keys)
		}
	}
	put("a", "1234")
	put("b", "1234")
	put("c", "12")
	held("a", "b", "c")
	put("a", "123")
	held("a", "b", "c")
	put("d", "12345")
	held("a", "c", "d")
	put("e", "12345678901")
	held("a", "c", "d")
	put("c", "12345678901")
	held("a", "d")
}
