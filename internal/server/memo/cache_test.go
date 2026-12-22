package memo

import (
	"testing"
	"time"
)

func TestExpiredEntriesDoNotStayInMemory(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	c := NewCache[int](time.Minute, func() time.Time { return now })
	c.Put("old", 1)
	now = now.Add(40 * time.Second)
	c.Put("live", 2)
	now = now.Add(40 * time.Second)
	c.Put("new", 3)
	if _, ok := c.Get("live"); !ok || c.Size() != 2 {
		t.Errorf("%d entries after a minute, the live one kept %v", c.Size(), ok)
	}
}
