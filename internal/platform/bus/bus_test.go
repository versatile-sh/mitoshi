package bus

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/versatile-sh/mitoshi/internal/platform/pg"
)

type fixture struct {
	bus  Bus
	pool *pg.Pool
}

func localFixture(t *testing.T) fixture {
	t.Helper()
	return fixture{bus: NewLocal()}
}

func postgresFixture(t *testing.T) fixture {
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
	return fixture{bus: NewPostgres(pool, 50*time.Millisecond), pool: pool}
}

func runBus(t *testing.T, b Bus) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = b.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

func receive(t *testing.T, ch <-chan Event) Event {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("channel closed")
		}
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
	return Event{}
}

func publishUntilHeard(t *testing.T, b Bus, ch <-chan Event, ev Event) Event {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := b.Publish(context.Background(), nil, ev); err != nil {
			t.Fatal(err)
		}
		for wait := time.After(50 * time.Millisecond); wait != nil; {
			select {
			case got := <-ch:
				if !got.Resync {
					return got
				}
			case <-wait:
				wait = nil
			}
		}
	}
	t.Fatal("event never heard")
	return Event{}
}

func TestContract(t *testing.T) {
	fixtures := map[string]func(*testing.T) fixture{"local": localFixture, "postgres": postgresFixture}
	cases := map[string]func(*testing.T, fixture){
		"delivers an event to a matching subscriber":      contractDelivers,
		"filters by kind and always passes a resync":      contractFilters,
		"closes the channel when the context ends":        contractCloses,
		"turns an overflow into a single resync":          contractOverflow,
		"refuses an oversized or kindless event":          contractRefuses,
		"counts notifications and resyncs in the metrics": contractMetrics,
	}
	for fn, newFixture := range fixtures {
		for cn, run := range cases {
			t.Run(fn+"/"+cn, func(t *testing.T) { run(t, newFixture(t)) })
		}
	}
}

func contractDelivers(t *testing.T, f fixture) {
	runBus(t, f.bus)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := f.bus.Subscribe(ctx, "run")
	want := Event{Kind: "run", Tenant: "acme", Repo: "acme/app", RunID: "7", Rev: 3}
	if got := publishUntilHeard(t, f.bus, ch, want); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func contractFilters(t *testing.T, f fixture) {
	runBus(t, f.bus)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runs := f.bus.Subscribe(ctx, "run")
	all := f.bus.Subscribe(ctx)
	publishUntilHeard(t, f.bus, runs, Event{Kind: "run", ID: "1"})
	if err := f.bus.Publish(ctx, nil, Event{Kind: "perm", ID: "2"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for sawPerm := false; !sawPerm; {
		select {
		case ev := <-all:
			sawPerm = ev.Kind == "perm"
		case <-deadline:
			t.Fatal("the unfiltered subscriber never saw perm")
		}
	}
	select {
	case ev := <-runs:
		if ev.Kind == "perm" {
			t.Fatalf("filtered subscriber got %+v", ev)
		}
	case <-time.After(100 * time.Millisecond):
	}
}

func contractCloses(t *testing.T, f fixture) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := f.bus.Subscribe(ctx, "run")
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("event after cancel")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("channel not closed")
	}
}

func contractOverflow(t *testing.T, f fixture) {
	runBus(t, f.bus)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := f.bus.Subscribe(ctx, "run")
	publishUntilHeard(t, f.bus, ch, Event{Kind: "run"})
	for range 2 * bufferSize {
		if err := f.bus.Publish(ctx, nil, Event{Kind: "run"}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case ev := <-ch:
			if ev.Resync {
				return
			}
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Fatal("no resync after a slow subscriber overflowed")
}

func contractRefuses(t *testing.T, f fixture) {
	ctx := context.Background()
	if err := f.bus.Publish(ctx, nil, Event{Kind: "run", ID: strings.Repeat("x", MaxPayload)}); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("oversized: %v", err)
	}
	if err := f.bus.Publish(ctx, nil, Event{}); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("kindless: %v", err)
	}
}

func contractMetrics(t *testing.T, f fixture) {
	runBus(t, f.bus)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := f.bus.Subscribe(ctx, "run")
	publishUntilHeard(t, f.bus, ch, Event{Kind: "run"})
	var out strings.Builder
	f.bus.WriteMetrics(&out)
	if !strings.Contains(out.String(), `mitoshi_bus_notifications_total{kind="run"}`) || !strings.Contains(out.String(), "mitoshi_bus_resyncs_total") {
		t.Fatalf("metrics:\n%s", out.String())
	}
}

func TestEncodedEventStaysFarBelowTheNotifyLimit(t *testing.T) {
	t.Parallel()
	full := Event{
		Kind: strings.Repeat("k", 64), Tenant: strings.Repeat("t", 100), Repo: strings.Repeat("r", 200),
		RunID: strings.Repeat("9", 20), Rev: 1 << 62, ID: strings.Repeat("i", 200),
	}
	raw, err := encode(full)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > MaxPayload || MaxPayload >= 8000 {
		t.Fatalf("payload %d, cap %d", len(raw), MaxPayload)
	}
}

func TestPostgresPublishInARolledBackTransactionIsNotDelivered(t *testing.T) {
	f := postgresFixture(t)
	runBus(t, f.bus)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := f.bus.Subscribe(ctx, "run", "marker")
	publishUntilHeard(t, f.bus, ch, Event{Kind: "marker"})
	rollback := errors.New("rollback")
	err := pgx.BeginFunc(ctx, f.pool.Raw(), func(tx pgx.Tx) error {
		if err := f.bus.Publish(ctx, tx, Event{Kind: "run", ID: "rolled-back"}); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, f.pool.Raw(), func(tx pgx.Tx) error {
		return f.bus.Publish(ctx, tx, Event{Kind: "run", ID: "committed"})
	}); err != nil {
		t.Fatal(err)
	}
	for {
		ev := receive(t, ch)
		if ev.Kind == "marker" {
			continue
		}
		if ev.ID != "committed" {
			t.Fatalf("heard %+v before the committed event", ev)
		}
		return
	}
}

func TestPostgresTellsWhoWaitedToReadAgainOnceItListens(t *testing.T) {
	f := postgresFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := f.bus.Subscribe(ctx, "run")
	if err := f.bus.Publish(ctx, nil, Event{Kind: "run", ID: "before anybody listens"}); err != nil {
		t.Fatal(err)
	}
	runBus(t, f.bus)
	if ev := receive(t, ch); !ev.Resync {
		t.Fatalf("the first event is %+v", ev)
	}
}

func TestPostgresListenerReconnectSendsResync(t *testing.T) {
	f := postgresFixture(t)
	runBus(t, f.bus)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := f.bus.Subscribe(ctx, "run")
	publishUntilHeard(t, f.bus, ch, Event{Kind: "run"})
	if _, err := f.pool.Raw().Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE query = 'LISTEN mitoshi_bus' AND pid <> pg_backend_pid()`); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(10 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev.Resync {
				return
			}
		case <-deadline:
			t.Fatal("no resync after the listener connection dropped")
		}
	}
}
