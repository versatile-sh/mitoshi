package live

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform"
	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type pgInstance struct {
	pod
	rt     *platform.Runtime
	cancel context.CancelFunc
	done   sync.WaitGroup
}

func openInstance(t *testing.T, dsn, owner string) *pgInstance {
	t.Helper()
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	runs, ok := st.(model.RevisionedRuns)
	if !ok {
		t.Fatal("not a postgres store")
	}
	pool, _ := store.PostgresPool(st)
	rt := platform.Open(pool, platform.Config{Leader: true, LeaderRetry: 50 * time.Millisecond, Bus: true})
	ctx, cancel := context.WithCancel(context.Background())
	in := &pgInstance{rt: rt, cancel: cancel}
	in.src = newFakeSource()
	in.sh = NewShared(runs, rt.Bus, func() bool { return rt.Elector.Leading(leader.Poller) })
	in.p = New(Options{
		Repos: []string{owner + "/app"}, Source: in.sh.Source(in.src, store.NewSource(runs, "fake")),
		Fast: 2 * time.Millisecond, Slow: 4 * time.Millisecond, Shared: in.sh,
	})
	in.p.v = fakeViewer{}
	rt.Start(ctx)
	in.done.Go(func() { _ = in.sh.Run(ctx) })
	in.done.Go(func() {
		_ = rt.Elector.Run(ctx, leader.Poller, func(lctx context.Context) error {
			in.sh.Elected(lctx)
			return in.p.Run(lctx)
		})
	})
	t.Cleanup(in.stop)
	return in
}

func (in *pgInstance) stop() {
	in.cancel()
	in.done.Wait()
	in.rt.Close()
}

func TestPostgresTwoInstancesOnlyTheLeaderPollsAndFailoverMovesPolling(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	owner := fmt.Sprintf("live%d", time.Now().UnixNano())
	name := owner + "/app"
	a, b := openInstance(t, dsn, owner), openInstance(t, dsn, owner)
	run := mkRun(1, model.StatusCompleted, 1)
	run.Repo, run.CreatedAt, run.UpdatedAt = name, time.Now(), time.Now()
	for _, in := range []*pgInstance{a, b} {
		in.src.setList(run)
		in.src.setRun(run)
	}
	waitFor(t, func() bool { return a.src.listN.Load() > 0 || b.src.listN.Load() > 0 })
	time.Sleep(100 * time.Millisecond)
	leaderIn, other := a, b
	if b.src.listN.Load() > 0 {
		leaderIn, other = b, a
	}
	if other.src.listN.Load() != 0 {
		t.Fatalf("both instances polled: %d and %d", leaderIn.src.listN.Load(), other.src.listN.Load())
	}
	waitFor(t, func() bool { return len(other.p.Runs(name)) == 1 })
	leaderIn.stop()
	deadline := time.Now().Add(10 * time.Second)
	for other.src.listN.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if other.src.listN.Load() == 0 {
		t.Fatal("polling did not move to the surviving instance")
	}
}

func TestPostgresWebhookOnInstanceBReachesSubscriberOnInstanceA(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	owner := fmt.Sprintf("live%d", time.Now().UnixNano())
	name := owner + "/app"
	a, b := openInstance(t, dsn, owner), openInstance(t, dsn, owner)
	ch, cancel := a.p.Subscribe(name, 0)
	defer cancel()
	run := mkRun(5, model.StatusInProgress, 0)
	run.Repo, run.CreatedAt, run.UpdatedAt = name, time.Now(), time.Now()
	b.p.ApplyHook(hookRunOf(name, run))
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-ch:
			if rows, ok := e.Data.([]model.RunSummary); ok && len(rows) == 1 && rows[0].ID == 5 {
				return
			}
		case <-deadline:
			t.Fatal("the subscriber of instance A never saw the run delivered to instance B")
		}
	}
}

func TestPostgresOlderUpdateNeverOverwritesANewerOne(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	owner := fmt.Sprintf("live%d", time.Now().UnixNano())
	name := owner + "/app"
	a := openInstance(t, dsn, owner)
	now := time.Now()
	done := mkRun(9, model.StatusCompleted, 1)
	done.Repo, done.Conclusion, done.CreatedAt, done.UpdatedAt = name, model.ConclusionSuccess, now, now
	if w, err := a.sh.Put(context.Background(), done); err != nil || !w.Applied {
		t.Fatalf("first write: %+v %v", w, err)
	}
	stale := done
	stale.Status, stale.Conclusion, stale.UpdatedAt = model.StatusInProgress, "", now.Add(-time.Minute)
	w, err := a.sh.Put(context.Background(), stale)
	if err != nil || w.Applied {
		t.Fatalf("stale write: %+v %v", w, err)
	}
	got, _, ok, err := a.sh.Load(context.Background(), done.RunRef)
	if err != nil || !ok || got.Status != model.StatusCompleted {
		t.Fatalf("stored run = %+v ok=%v err=%v", got.Status, ok, err)
	}
}

func hookRunOf(repoName string, run model.Run) github.Hook {
	return github.Hook{Event: "workflow_run", Repo: repoName, Ref: run.RunRef, Run: &run}
}
