package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

type factory func(cfg Config) *engine

var schemaSeq atomic.Int64

func localFactory(t *testing.T) factory {
	t.Helper()
	be := newMem(Config{}.withDefaults())
	return func(cfg Config) *engine { return newEngine(cfg, be) }
}

func postgresFactory(t *testing.T) factory {
	t.Helper()
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	ctx := context.Background()
	name := fmt.Sprintf("queuetest_%d_%d", time.Now().UnixNano(), schemaSeq.Add(1))
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE")
		_ = admin.Close(context.Background())
	})
	for _, stmt := range []string{
		"CREATE SCHEMA " + name,
		`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'mitoshi_app') THEN CREATE ROLE mitoshi_app NOLOGIN; END IF; END $$`,
		"GRANT USAGE ON SCHEMA " + name + " TO mitoshi_app",
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	scoped := dsn + sep + "search_path=" + name
	body, err := os.ReadFile("../../store/migrations/0011_jobs.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Migrate(ctx, scoped, fstest.MapFS{"0011_jobs.sql": &fstest.MapFile{Data: body}}); err != nil {
		t.Fatal(err)
	}
	pool, err := pg.Open(ctx, scoped+"&mitoshi_role=mitoshi_app", pg.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return func(cfg Config) *engine { return NewPostgres(pool, cfg, nil).engine }
}

func fast() Config {
	return Config{
		Workers: 4, Lease: 300 * time.Millisecond, Poll: 20 * time.Millisecond,
		MaxAttempts: 3, BaseBackoff: time.Millisecond, MaxBackoff: 5 * time.Millisecond,
	}
}

func start(t *testing.T, e *engine) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = e.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return cancel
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

func count(t *testing.T, e *engine, state State) int {
	t.Helper()
	ds, err := e.Stats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range ds {
		if d.State == state {
			n += d.Count
		}
	}
	return n
}

func mustEnqueue(t *testing.T, e *engine, s Spec) bool {
	t.Helper()
	ok, err := e.Enqueue(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func mustHandle(t *testing.T, e *engine, kind string, h Handler) {
	t.Helper()
	if err := e.Handle(kind, h); err != nil {
		t.Fatal(err)
	}
}

func TestContract(t *testing.T) {
	adapters := map[string]func(*testing.T) factory{"local": localFactory, "postgres": postgresFactory}
	cases := map[string]func(*testing.T, factory){
		"runs a job once and deletes it":                        contractRunsOnce,
		"ignores a duplicate dedupe key while the job lives":    contractDedupe,
		"two workers never run the same job":                    contractNoDoubleRun,
		"retries a failing job and then dead-letters it":        contractRetryThenDead,
		"a permanent error dead-letters at once":                contractPermanent,
		"runs lower priority numbers first":                     contractPriority,
		"holds a job until its run_at":                          contractRunAt,
		"refuses an oversized or invalid payload":               contractPayload,
		"gives a job back on shutdown without using an attempt": contractShutdown,
		"reruns a job whose worker lost its lease":              contractLeaseExpiry,
		"recovers a panicking handler as a failure":             contractPanic,
		"retry resurrects a dead job":                           contractRetryDead,
	}
	for an, newFactory := range adapters {
		for cn, run := range cases {
			t.Run(an+"/"+cn, func(t *testing.T) { run(t, newFactory(t)) })
		}
	}
}

func contractRunsOnce(t *testing.T, f factory) {
	e := f(fast())
	var runs atomic.Int32
	got := make(chan Job, 1)
	mustHandle(t, e, "echo", func(_ context.Context, j Job) error {
		runs.Add(1)
		got <- j
		return nil
	})
	mustEnqueue(t, e, Spec{Kind: "echo", Tenant: "Acme", Payload: json.RawMessage(`{"a":1}`)})
	start(t, e)
	j := <-got
	var p struct{ A int }
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.A != 1 || j.Tenant != "acme" || j.Attempt != 1 {
		t.Fatalf("job = %+v", j)
	}
	eventually(t, "job deleted", func() bool { return count(t, e, Running)+count(t, e, Queued) == 0 })
	time.Sleep(100 * time.Millisecond)
	if runs.Load() != 1 {
		t.Fatalf("ran %d times", runs.Load())
	}
}

func contractDedupe(t *testing.T, f factory) {
	e := f(fast())
	if !mustEnqueue(t, e, Spec{Kind: "k", DedupeKey: "same"}) {
		t.Fatal("first enqueue refused")
	}
	if mustEnqueue(t, e, Spec{Kind: "k", DedupeKey: "same"}) {
		t.Fatal("duplicate accepted")
	}
	if !mustEnqueue(t, e, Spec{Kind: "k", DedupeKey: "same", Queue: "other"}) {
		t.Fatal("same key on another queue refused")
	}
	var runs atomic.Int32
	mustHandle(t, e, "k", func(context.Context, Job) error { runs.Add(1); return nil })
	start(t, e)
	eventually(t, "both jobs run", func() bool { return runs.Load() == 2 })
	eventually(t, "queue empty", func() bool { return count(t, e, Queued)+count(t, e, Running) == 0 })
	if !mustEnqueue(t, e, Spec{Kind: "k", DedupeKey: "same"}) {
		t.Fatal("key not reusable after the job finished")
	}
}

func contractNoDoubleRun(t *testing.T, f factory) {
	a, b := f(fast()), f(fast())
	var mu sync.Mutex
	seen := map[int64]int{}
	h := func(_ context.Context, j Job) error {
		mu.Lock()
		seen[j.ID]++
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		return nil
	}
	mustHandle(t, a, "k", h)
	mustHandle(t, b, "k", h)
	const total = 40
	for i := range total {
		mustEnqueue(t, a, Spec{Kind: "k", Payload: json.RawMessage(fmt.Sprintf(`{"i":%d}`, i))})
	}
	start(t, a)
	start(t, b)
	eventually(t, "all jobs run", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(seen) == total
	})
	eventually(t, "queue empty", func() bool { return count(t, a, Queued)+count(t, a, Running) == 0 })
	mu.Lock()
	defer mu.Unlock()
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("job %d ran %d times", id, n)
		}
	}
}

func contractRetryThenDead(t *testing.T, f factory) {
	e := f(fast())
	var runs atomic.Int32
	mustHandle(t, e, "bad", func(context.Context, Job) error {
		runs.Add(1)
		return errors.New("boom token=supersecretvalue123")
	})
	mustEnqueue(t, e, Spec{Kind: "bad"})
	start(t, e)
	eventually(t, "job dead", func() bool { return count(t, e, Dead) == 1 })
	if runs.Load() != 3 {
		t.Fatalf("ran %d times, want 3", runs.Load())
	}
	dead, err := e.Dead(context.Background(), 10)
	if err != nil || len(dead) != 1 {
		t.Fatalf("dead = %v, %v", dead, err)
	}
	if !strings.Contains(dead[0].LastError, "boom") || strings.Contains(dead[0].LastError, "supersecretvalue123") {
		t.Fatalf("last error = %q", dead[0].LastError)
	}
}

func contractPermanent(t *testing.T, f factory) {
	e := f(fast())
	var runs atomic.Int32
	mustHandle(t, e, "bad", func(context.Context, Job) error {
		runs.Add(1)
		return Permanent(errors.New("never"))
	})
	mustEnqueue(t, e, Spec{Kind: "bad"})
	start(t, e)
	eventually(t, "job dead", func() bool { return count(t, e, Dead) == 1 })
	if runs.Load() != 1 {
		t.Fatalf("ran %d times, want 1", runs.Load())
	}
}

func contractPriority(t *testing.T, f factory) {
	cfg := fast()
	cfg.Workers = 1
	e := f(cfg)
	var mu sync.Mutex
	var order []int
	mustHandle(t, e, "k", func(_ context.Context, j Job) error {
		var p struct{ P int }
		_ = json.Unmarshal(j.Payload, &p)
		mu.Lock()
		order = append(order, p.P)
		mu.Unlock()
		return nil
	})
	for _, p := range []int{2, 0, 1} {
		mustEnqueue(t, e, Spec{Kind: "k", Priority: p, Payload: json.RawMessage(fmt.Sprintf(`{"P":%d}`, p))})
	}
	start(t, e)
	eventually(t, "three jobs", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(order) == 3
	})
	mu.Lock()
	defer mu.Unlock()
	if order[0] != 0 || order[1] != 1 || order[2] != 2 {
		t.Fatalf("order = %v", order)
	}
}

func contractRunAt(t *testing.T, f factory) {
	e := f(fast())
	var runs atomic.Int32
	mustHandle(t, e, "k", func(context.Context, Job) error { runs.Add(1); return nil })
	mustEnqueue(t, e, Spec{Kind: "k", RunAt: time.Now().Add(time.Hour)})
	start(t, e)
	time.Sleep(200 * time.Millisecond)
	if runs.Load() != 0 || count(t, e, Queued) != 1 {
		t.Fatalf("runs %d queued %d", runs.Load(), count(t, e, Queued))
	}
}

func contractPayload(t *testing.T, f factory) {
	e := f(fast())
	big := json.RawMessage(`"` + strings.Repeat("x", MaxPayload) + `"`)
	if _, err := e.Enqueue(context.Background(), Spec{Kind: "k", Payload: big}); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("oversized: %v", err)
	}
	if _, err := e.Enqueue(context.Background(), Spec{Kind: "k", Payload: json.RawMessage(`{nope`)}); !errors.Is(err, ErrInvalidSpec) {
		t.Fatalf("invalid json: %v", err)
	}
	if _, err := e.Enqueue(context.Background(), Spec{}); !errors.Is(err, ErrInvalidSpec) {
		t.Fatalf("no kind: %v", err)
	}
}

func contractShutdown(t *testing.T, f factory) {
	e := f(fast())
	started := make(chan struct{}, 1)
	mustHandle(t, e, "slow", func(ctx context.Context, _ Job) error {
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	})
	mustEnqueue(t, e, Spec{Kind: "slow"})
	cancel := start(t, e)
	<-started
	cancel()
	eventually(t, "job queued again", func() bool { return count(t, e, Queued) == 1 })
	attempts := make(chan int, 1)
	next := f(fast())
	mustHandle(t, next, "slow", func(_ context.Context, j Job) error { attempts <- j.Attempt; return nil })
	start(t, next)
	if a := <-attempts; a != 1 {
		t.Fatalf("attempt after shutdown = %d, want 1", a)
	}
}

func contractLeaseExpiry(t *testing.T, f factory) {
	cfg := fast()
	cfg.Lease = 150 * time.Millisecond
	one := cfg
	one.Workers = 1
	a, b := f(one), f(cfg)
	a.noHeartbeat = true
	hold := make(chan struct{})
	var release sync.Once
	unblock := func() { release.Do(func() { close(hold) }) }
	entered := make(chan struct{}, 1)
	mustHandle(t, a, "k", func(context.Context, Job) error {
		entered <- struct{}{}
		<-hold
		return nil
	})
	attempts := make(chan int, 4)
	mustHandle(t, b, "k", func(_ context.Context, j Job) error { attempts <- j.Attempt; return nil })
	mustEnqueue(t, a, Spec{Kind: "k"})
	start(t, a)
	t.Cleanup(unblock)
	<-entered
	start(t, b)
	if got := <-attempts; got != 2 {
		t.Fatalf("rerun attempt = %d, want 2", got)
	}
	unblock()
	eventually(t, "queue empty", func() bool { return count(t, b, Queued)+count(t, b, Running)+count(t, b, Dead) == 0 })
	select {
	case extra := <-attempts:
		t.Fatalf("job ran a third time (attempt %d)", extra)
	case <-time.After(150 * time.Millisecond):
	}
}

func contractPanic(t *testing.T, f factory) {
	e := f(fast())
	var runs atomic.Int32
	mustHandle(t, e, "k", func(context.Context, Job) error {
		if runs.Add(1) == 1 {
			panic("kaboom")
		}
		return nil
	})
	mustEnqueue(t, e, Spec{Kind: "k"})
	start(t, e)
	eventually(t, "second attempt succeeds", func() bool { return runs.Load() == 2 && count(t, e, Queued)+count(t, e, Running) == 0 })
}

func contractRetryDead(t *testing.T, f factory) {
	e := f(fast())
	var fail atomic.Bool
	fail.Store(true)
	var done atomic.Int32
	mustHandle(t, e, "k", func(context.Context, Job) error {
		if fail.Load() {
			return Permanent(errors.New("no"))
		}
		done.Add(1)
		return nil
	})
	mustEnqueue(t, e, Spec{Kind: "k"})
	start(t, e)
	eventually(t, "dead", func() bool { return count(t, e, Dead) == 1 })
	dead, _ := e.Dead(context.Background(), 1)
	fail.Store(false)
	if ok, err := e.Retry(context.Background(), dead[0].ID); err != nil || !ok {
		t.Fatalf("retry = %v, %v", ok, err)
	}
	eventually(t, "job done", func() bool { return done.Load() == 1 })
	if ok, _ := e.Retry(context.Background(), dead[0].ID); ok {
		t.Fatal("retried a job that is not dead")
	}
}
