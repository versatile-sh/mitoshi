package leader

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

const retry = 50 * time.Millisecond

func postgresPool(t *testing.T) *pg.Pool {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	pool, err := pg.Open(context.Background(), dsn, pg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func spawn(t *testing.T, e Elector, role Role, fn func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = e.Run(ctx, role, fn)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

type newElector func(onErr func(Role, error)) Elector

func uniqueRole(t *testing.T) Role {
	t.Helper()
	return Role(fmt.Sprintf("test-%d", time.Now().UnixNano()))
}

func TestContract(t *testing.T) {
	adapters := map[string]func(*testing.T) newElector{
		"always": func(*testing.T) newElector {
			return func(onErr func(Role, error)) Elector { return NewAlways(retry, onErr) }
		},
		"postgres": func(t *testing.T) newElector {
			pool := postgresPool(t)
			return func(onErr func(Role, error)) Elector { return NewPostgres(pool, retry, onErr) }
		},
	}
	cases := map[string]func(*testing.T, newElector){
		"runs the duty and reports leadership":   contractRuns,
		"ends the duty when the context ends":    contractStops,
		"leads again after the duty returns":     contractReruns,
		"rejects a run without a role or a duty": contractInvalid,
		"exports the leadership gauge":           contractMetrics,
	}
	for an, newFor := range adapters {
		for cn, run := range cases {
			t.Run(an+"/"+cn, func(t *testing.T) { run(t, newFor(t)) })
		}
	}
}

func contractRuns(t *testing.T, mk newElector) {
	e, role := mk(nil), uniqueRole(t)
	started := make(chan struct{}, 1)
	spawn(t, e, role, func(ctx context.Context) error {
		started <- struct{}{}
		<-ctx.Done()
		return nil
	})
	<-started
	if !e.Leading(role) {
		t.Fatal("not leading while the duty runs")
	}
}

func contractStops(t *testing.T, mk newElector) {
	e, role := mk(nil), uniqueRole(t)
	started := make(chan struct{}, 1)
	ended := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = e.Run(ctx, role, func(c context.Context) error {
			started <- struct{}{}
			<-c.Done()
			close(ended)
			return nil
		})
	}()
	<-started
	cancel()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("duty kept running after the context ended")
	}
	<-done
	if e.Leading(role) {
		t.Fatal("still leading after Run returned")
	}
}

func contractReruns(t *testing.T, mk newElector) {
	var errs atomic.Int32
	e, role := mk(func(Role, error) { errs.Add(1) }), uniqueRole(t)
	var runs atomic.Int32
	spawn(t, e, role, func(ctx context.Context) error {
		if runs.Add(1) == 1 {
			return errors.New("first term fails")
		}
		<-ctx.Done()
		return nil
	})
	eventually(t, "a second term", func() bool { return runs.Load() >= 2 })
	if errs.Load() != 1 {
		t.Fatalf("onError called %d times, want 1", errs.Load())
	}
}

func contractInvalid(t *testing.T, mk newElector) {
	e := mk(nil)
	if err := e.Run(context.Background(), "", func(context.Context) error { return nil }); !errors.Is(err, ErrInvalidRun) {
		t.Fatalf("no role: %v", err)
	}
	if err := e.Run(context.Background(), Poller, nil); !errors.Is(err, ErrInvalidRun) {
		t.Fatalf("no duty: %v", err)
	}
}

func contractMetrics(t *testing.T, mk newElector) {
	e, role := mk(nil), uniqueRole(t)
	started := make(chan struct{}, 1)
	spawn(t, e, role, func(ctx context.Context) error {
		started <- struct{}{}
		<-ctx.Done()
		return nil
	})
	<-started
	var out strings.Builder
	e.WriteMetrics(&out)
	if !strings.Contains(out.String(), fmt.Sprintf("mitoshi_leader{role=%q} 1", string(role))) {
		t.Fatalf("metrics:\n%s", out.String())
	}
}

func TestKeysDifferPerRole(t *testing.T) {
	t.Parallel()
	seen := map[int64]Role{}
	for _, r := range []Role{Poller, Sweeper, Partitions, Reconciler} {
		k := Key(r)
		if other, dup := seen[k]; dup {
			t.Fatalf("%s and %s share a lock key", r, other)
		}
		seen[k] = r
	}
}

func holderPID(t *testing.T, pool *pg.Pool, role Role) (int32, bool) {
	t.Helper()
	var pid int32
	err := pool.Raw().QueryRow(context.Background(), `SELECT pid FROM pg_locks
		WHERE locktype = 'advisory' AND granted AND objsubid = 1
		AND ((classid::bigint << 32) | objid::bigint) = $1`, Key(role)).Scan(&pid)
	return pid, err == nil
}

func TestPostgresOnlyOneElectorRunsARole(t *testing.T) {
	pool := postgresPool(t)
	role := uniqueRole(t)
	var mu sync.Mutex
	active, peak := 0, 0
	duty := func(ctx context.Context) error {
		mu.Lock()
		active++
		peak = max(peak, active)
		mu.Unlock()
		<-ctx.Done()
		mu.Lock()
		active--
		mu.Unlock()
		return nil
	}
	a, b := NewPostgres(pool, retry, nil), NewPostgres(pool, retry, nil)
	spawn(t, a, role, duty)
	spawn(t, b, role, duty)
	eventually(t, "one leader", func() bool { return a.Leading(role) != b.Leading(role) })
	time.Sleep(5 * retry)
	mu.Lock()
	defer mu.Unlock()
	if peak != 1 || active != 1 {
		t.Fatalf("peak %d active %d, want 1 and 1", peak, active)
	}
}

func TestPostgresKillingTheLeaderConnectionHandsTheRoleOver(t *testing.T) {
	pool := postgresPool(t)
	role := uniqueRole(t)
	duty := func(ctx context.Context) error { <-ctx.Done(); return nil }
	stopped := make(chan struct{}, 1)
	a, b := NewPostgres(pool, retry, nil), NewPostgres(pool, retry, nil)
	spawn(t, a, role, func(ctx context.Context) error {
		<-ctx.Done()
		select {
		case stopped <- struct{}{}:
		default:
		}
		return nil
	})
	eventually(t, "a leads", func() bool { return a.Leading(role) })
	spawn(t, b, role, duty)
	pid, ok := holderPID(t, pool, role)
	if !ok {
		t.Fatal("no session holds the lock")
	}
	if _, err := pool.Raw().Exec(context.Background(), "SELECT pg_terminate_backend($1)", pid); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("the duty of the leader that lost its connection goes on")
	}
	eventually(t, "one of the two leads on another session", func() bool {
		now, held := holderPID(t, pool, role)
		return held && now != pid && a.Leading(role) != b.Leading(role)
	})
}

func TestPostgresReleasingFreesTheRole(t *testing.T) {
	pool := postgresPool(t)
	role := uniqueRole(t)
	a := NewPostgres(pool, retry, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = a.Run(ctx, role, func(c context.Context) error { <-c.Done(); return nil })
	}()
	eventually(t, "a leads", func() bool { return a.Leading(role) })
	cancel()
	<-done
	if _, held := holderPID(t, pool, role); held {
		t.Fatal("the lock outlived Run")
	}
}
