package main

import (
	"testing"
	"time"
)

func TestWorkIsDeterministicAndDependsOnIters(t *testing.T) {
	t.Parallel()
	a, b := work(2, 20), work(2, 20)
	if a != b {
		t.Fatal("the same work must give the same digest")
	}
	if work(2, 21) == a {
		t.Fatal("different work must give a different digest")
	}
}

func TestMeasureRecordsOneWallPerRun(t *testing.T) {
	t.Parallel()
	tick := time.Unix(0, 0)
	now := func() time.Time { tick = tick.Add(250 * time.Millisecond); return tick }
	calls := 0
	m := measure("bare", 5, 7, now, func() { calls++ })
	if calls != 5 || len(m.WallMS) != 5 || m.Mode != "bare" || m.Iters != 7 {
		t.Fatalf("measurement = %+v, calls = %d", m, calls)
	}
	for _, ms := range m.WallMS {
		if ms != 250 {
			t.Fatalf("wall = %d ms, want 250", ms)
		}
	}
}
