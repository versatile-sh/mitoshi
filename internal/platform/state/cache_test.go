package state_test

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestRevocationReachesAnotherReplicaWithinTheCacheBound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	shared := state.NewMemorySessions()
	clk := &clock{t: epoch}
	a := state.NewCachedSessions(shared, state.NewLocalNotifier(), state.SessionCacheTTL, clk.now)
	b := state.NewCachedSessions(shared, state.NewLocalNotifier(), state.SessionCacheTTL, clk.now)
	id := uid("sid")
	if err := a.Put(ctx, session(id)); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := b.Get(ctx, id, clk.now()); !ok {
		t.Fatal("replica B does not see the session created on A")
	}
	if _, ok, _ := a.Delete(ctx, id); !ok {
		t.Fatal("delete failed")
	}
	if _, ok, _ := a.Get(ctx, id, clk.now()); ok {
		t.Fatal("replica A still serves a session it revoked")
	}
	clk.t = clk.t.Add(state.SessionCacheTTL + time.Millisecond)
	if _, ok, _ := b.Get(ctx, id, clk.now()); ok {
		t.Fatal("replica B still serves the revoked session after the cache bound")
	}
}

func TestRevocationNotificationDropsTheOtherReplicaAtOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	shared := state.NewMemorySessions()
	bus := state.NewLocalNotifier()
	clk := &clock{t: epoch}
	a := state.NewCachedSessions(shared, bus, state.SessionCacheTTL, clk.now)
	b := state.NewCachedSessions(shared, bus, state.SessionCacheTTL, clk.now)
	id := uid("sid")
	_ = a.Put(ctx, session(id))
	_, _, _ = b.Get(ctx, id, clk.now())
	if _, err := a.DeleteBy(ctx, state.Selector{Login: session(id).Login}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := b.Get(ctx, id, clk.now()); ok {
		t.Fatal("replica B served a revoked session inside the cache bound despite the notification")
	}
}
