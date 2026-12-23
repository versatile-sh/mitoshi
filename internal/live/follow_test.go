package live

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func startPoller(t *testing.T, p *Poller) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = p.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func waitCond(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFollowStartsPollingARunningPoller(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		p := New(Options{Source: src, Fast: time.Millisecond, Slow: time.Millisecond})
		startPoller(t, p)
		if !p.Follow("o/new") {
			t.Fatal("Follow returned false for a new repository")
		}
		if p.Follow("o/new") {
			t.Fatal("Follow returned true twice")
		}
		waitCond(t, func() bool { return src.listN.Load() > 0 })
		if got := p.Followed(); len(got) != 1 || got[0] != "o/new" {
			t.Fatalf("Followed = %v", got)
		}
	})
}

func TestUnfollowStopsPollingAndForgetsTheRepository(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		p := New(Options{Repos: []string{"o/a"}, Source: src, Fast: time.Millisecond, Slow: time.Millisecond})
		startPoller(t, p)
		waitCond(t, func() bool { return src.listN.Load() > 0 })
		if !p.Unfollow("o/a") {
			t.Fatal("Unfollow returned false")
		}
		if p.Unfollow("o/a") {
			t.Fatal("Unfollow returned true twice")
		}
		if len(p.Followed()) != 0 {
			t.Fatalf("Followed = %v", p.Followed())
		}
		if p.Runs("o/a") != nil {
			t.Fatal("runs kept after unfollow")
		}
	})
}

func TestSetIntervalsKeepsZeroValues(t *testing.T) {
	t.Parallel()
	p := New(Options{Source: newFakeSource(), Fast: 2 * time.Second, Slow: 9 * time.Second})
	p.SetIntervals(0, 30*time.Second)
	fast, slow := p.Intervals()
	if fast != 2*time.Second || slow != 30*time.Second {
		t.Fatalf("intervals = %v %v", fast, slow)
	}
}
