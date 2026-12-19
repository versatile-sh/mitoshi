package state

import (
	"context"
	"testing"
	"time"
)

func TestEvictSoonestRemovesOnlyTheEarliestExpiry(t *testing.T) {
	t.Parallel()
	base := time.Unix(1700000000, 0)
	m := map[string]time.Time{"a": base.Add(3 * time.Hour), "b": base.Add(time.Hour), "c": base.Add(2 * time.Hour)}
	evictSoonest(m, func(v time.Time) time.Time { return v })
	if _, present := m["b"]; present || len(m) != 2 {
		t.Fatalf("map after eviction = %v", m)
	}
}

func TestMemoryDeliveriesBoundedAndRecency(t *testing.T) {
	t.Parallel()
	d := newBoundedDeliveries(2)
	ctx := context.Background()
	claim := func(id string) bool {
		fresh, _ := d.Claim(ctx, id, time.Time{})
		return fresh
	}
	if !claim("a") || !claim("b") {
		t.Fatal("fresh keys reported seen")
	}
	if claim("a") {
		t.Fatal("a not remembered")
	}
	claim("c")
	if claim("a") {
		t.Fatal("recent key evicted")
	}
	if !claim("b") {
		t.Fatal("least recent key kept")
	}
}
