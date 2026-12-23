package live

import (
	"context"
	"reflect"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type memRow struct {
	run model.Run
	rev int64
}

type memRuns struct {
	mu     sync.Mutex
	rows   map[model.RunRef]memRow
	claims map[model.RunRef]bool
}

func (m *memRuns) Claim(_ context.Context, ref model.RunRef) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.claims[ref] {
		return false, nil
	}
	m.claims[ref] = true
	return true, nil
}

func newMemRuns() *memRuns {
	return &memRuns{rows: map[model.RunRef]memRow{}, claims: map[model.RunRef]bool{}}
}

func comparable(r model.Run) model.Run {
	r.ObservedAt = time.Time{}
	return r
}

func (m *memRuns) UpsertRun(_ context.Context, r model.Run) (model.RunWrite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old, ok := m.rows[r.RunRef]
	if !ok {
		m.rows[r.RunRef] = memRow{run: r, rev: 1}
		return model.RunWrite{Rev: 1, Applied: true}, nil
	}
	if r.UpdatedAt.Before(old.run.UpdatedAt) {
		return model.RunWrite{}, nil
	}
	if len(r.Jobs) == 0 {
		r.Jobs = old.run.Jobs
	}
	if reflect.DeepEqual(comparable(r), comparable(old.run)) {
		return model.RunWrite{}, nil
	}
	m.rows[r.RunRef] = memRow{run: r, rev: old.rev + 1}
	return model.RunWrite{Rev: old.rev + 1, Applied: true}, nil
}

func (m *memRuns) GetRunRev(_ context.Context, ref model.RunRef) (model.Run, int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var best memRow
	found := false
	for k, row := range m.rows {
		if k.Provider != ref.Provider || k.Repo != ref.Repo || k.ID != ref.ID || (ref.Attempt != 0 && k.Attempt != ref.Attempt) {
			continue
		}
		if !found || k.Attempt > best.run.Attempt {
			best, found = row, true
		}
	}
	return best.run, best.rev, found, nil
}

func (m *memRuns) ListRuns(_ context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []model.Run
	for k, row := range m.rows {
		if k.Repo == repo {
			out = append(out, row.run)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if opt.Limit > 0 && len(out) > opt.Limit {
		out = out[:opt.Limit]
	}
	return out, nil
}

type pod struct {
	p       *Poller
	sh      *Shared
	src     *fakeSource
	leading atomic.Bool
}

type subscribedBus struct {
	bus.Bus
	subs atomic.Int32
}

func (b *subscribedBus) Subscribe(ctx context.Context, kinds ...string) <-chan bus.Event {
	ch := b.Bus.Subscribe(ctx, kinds...)
	b.subs.Add(1)
	return ch
}

func newPod(t *testing.T, runs model.RevisionedRuns, inner bus.Bus, lead bool) *pod {
	t.Helper()
	b := &subscribedBus{Bus: inner}
	d := &pod{src: newFakeSource()}
	d.leading.Store(lead)
	d.sh = NewShared(runs, b, d.leading.Load)
	d.p = New(Options{
		Repos: []string{repo}, Source: d.sh.Source(d.src, store.NewSource(runs, "fake")),
		Fast: 2 * time.Millisecond, Slow: 4 * time.Millisecond, Shared: d.sh,
	})
	d.p.v = fakeViewer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = d.sh.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	waitFor(t, func() bool { return b.subs.Load() > 0 })
	return d
}

func (d *pod) poll(t *testing.T) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = d.p.Run(ctx)
		close(done)
	}()
	stop := func() {
		cancel()
		<-done
	}
	t.Cleanup(stop)
	return stop
}

func TestOnlyTheLeaderPollsAndTheFollowerSeesItsRuns(t *testing.T) {
	t.Parallel()
	runs, local := newMemRuns(), bus.NewLocal()
	a, b := newPod(t, runs, local, true), newPod(t, runs, local, false)
	run := mkRun(1, model.StatusCompleted, 1)
	run.CreatedAt, run.UpdatedAt = time.Now(), time.Now()
	a.src.setList(run)
	a.src.setRun(run)
	b.src.setList(run)
	b.src.setRun(run)
	a.poll(t)
	waitFor(t, func() bool { return len(b.p.Runs(repo)) == 1 })
	if b.src.listN.Load() != 0 || b.src.getN.Load() != 0 {
		t.Fatalf("the follower called GitHub: list %d get %d", b.src.listN.Load(), b.src.getN.Load())
	}
	if a.src.listN.Load() == 0 {
		t.Fatal("the leader never polled")
	}
}

func TestAFollowerReadsAgainWhenItBeginsToHear(t *testing.T) {
	runs := newMemRuns()
	d := &pod{src: newFakeSource()}
	d.sh = NewShared(runs, bus.NewLocal(), d.leading.Load)
	d.p = New(Options{Repos: []string{repo}, Source: d.sh.Source(d.src, store.NewSource(runs, "fake")), Fast: time.Hour, Slow: time.Hour, Shared: d.sh})
	d.p.v = fakeViewer{}
	d.p.reload(t.Context(), d.p.repo(repo))
	run := mkRun(1, model.StatusCompleted, 1)
	run.CreatedAt, run.UpdatedAt = time.Now(), time.Now()
	if _, err := runs.UpsertRun(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if n := len(d.p.Runs(repo)); n != 0 {
		t.Fatalf("%d runs before the hint", n)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		_ = d.sh.Run(ctx)
		close(done)
	}()
	waitFor(t, func() bool { return len(d.p.Runs(repo)) == 1 })
	cancel()
	<-done
}

func TestWebhookOnTheFollowerReachesASubscriberOfTheLeader(t *testing.T) {
	t.Parallel()
	runs, local := newMemRuns(), bus.NewLocal()
	a, b := newPod(t, runs, local, true), newPod(t, runs, local, false)
	ch, cancel := a.p.Subscribe(repo, 0)
	defer cancel()
	run := mkRun(2, model.StatusInProgress, 0)
	run.CreatedAt, run.UpdatedAt = time.Now(), time.Now()
	b.p.ApplyHook(hookRun(run))
	rows := rowsOf(t, ch)
	if len(rows) != 1 || rows[0].ID != 2 || rows[0].Status != model.StatusInProgress {
		t.Fatalf("rows = %+v", rows)
	}
	if _, rev, ok, _ := runs.GetRunRev(context.Background(), run.RunRef); !ok || rev != 1 {
		t.Fatalf("the webhook did not persist the run: ok=%v rev=%d", ok, rev)
	}
}

func TestFollowerViewReadsTheStoreAndCarriesThePersistedRevision(t *testing.T) {
	t.Parallel()
	runs, local := newMemRuns(), bus.NewLocal()
	a, b := newPod(t, runs, local, true), newPod(t, runs, local, false)
	run := mkRun(7, model.StatusInProgress, 1)
	run.CreatedAt, run.UpdatedAt = time.Now(), time.Now()
	if _, err := a.sh.Put(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	v, err := b.p.View(context.Background(), repo, 7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if v.Run.ID != 7 || v.Rev != 1 || b.src.getN.Load() != 0 {
		t.Fatalf("view id=%d rev=%d github reads=%d", v.Run.ID, v.Rev, b.src.getN.Load())
	}
}

func TestOlderWebhookNeverMovesARunBackwards(t *testing.T) {
	t.Parallel()
	runs, local := newMemRuns(), bus.NewLocal()
	a, b := newPod(t, runs, local, true), newPod(t, runs, local, false)
	now := time.Now()
	done := mkRun(3, model.StatusCompleted, 1)
	done.Conclusion, done.CreatedAt, done.UpdatedAt = model.ConclusionSuccess, now, now
	a.p.ApplyHook(hookRun(done))
	stale := done
	stale.Status, stale.Conclusion, stale.UpdatedAt = model.StatusInProgress, "", now.Add(-time.Minute)
	b.p.ApplyHook(hookRun(stale))
	waitFor(t, func() bool {
		rows := b.p.Runs(repo)
		return len(rows) == 1 && rows[0].Status == model.StatusCompleted
	})
	got, rev, _, _ := runs.GetRunRev(context.Background(), done.RunRef)
	if got.Status != model.StatusCompleted || rev != 1 {
		t.Fatalf("stored status=%s rev=%d", got.Status, rev)
	}
}

func TestPollingMovesToTheNewLeader(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		runs, local := newMemRuns(), bus.NewLocal()
		a, b := newPod(t, runs, local, true), newPod(t, runs, local, false)
		run := mkRun(1, model.StatusCompleted, 0)
		run.CreatedAt, run.UpdatedAt = time.Now(), time.Now()
		a.src.setList(run)
		b.src.setList(run)
		stopA := a.poll(t)
		waitFor(t, func() bool { return a.src.listN.Load() > 0 })
		stopA()
		a.leading.Store(false)
		b.leading.Store(true)
		b.sh.Elected(context.Background())
		b.poll(t)
		waitFor(t, func() bool { return b.src.listN.Load() > 0 })
		calls := a.src.listN.Load()
		time.Sleep(30 * time.Millisecond)
		if a.src.listN.Load() != calls {
			t.Fatal("the deposed leader kept polling")
		}
	})
}

func TestCompletionNotifiesOnceAcrossPods(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		runs, local := newMemRuns(), bus.NewLocal()
		var notified atomic.Int32
		count := func(model.RunView) { notified.Add(1) }
		a, b := newPod(t, runs, local, true), newPod(t, runs, local, false)
		a.p.opt.OnCompleted, b.p.opt.OnCompleted = count, count
		now := time.Now()
		run := mkRun(4, model.StatusInProgress, 1)
		run.CreatedAt, run.UpdatedAt = now, now
		a.src.setRun(run)
		if _, err := a.sh.Put(context.Background(), run); err != nil {
			t.Fatal(err)
		}
		for _, d := range []*pod{a, b} {
			if _, err := d.p.View(context.Background(), repo, 4, 0); err != nil {
				t.Fatal(err)
			}
		}
		done := run
		done.Status, done.Conclusion, done.UpdatedAt = model.StatusCompleted, model.ConclusionSuccess, now.Add(time.Minute)
		done.Jobs = slices.Clone(run.Jobs)
		done.Jobs[0].Status = model.StatusCompleted
		a.src.setRun(done)
		a.src.setList(done)
		a.poll(t)
		waitFor(t, func() bool { return notified.Load() >= 1 })
		time.Sleep(50 * time.Millisecond)
		if n := notified.Load(); n != 1 {
			t.Fatalf("completion notified %d times", n)
		}
	})
}

func TestTakeoverSweepNotifiesACompletionNobodyClaimed(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		runs, local := newMemRuns(), bus.NewLocal()
		var notified atomic.Int32
		a := newPod(t, runs, local, true)
		a.p.opt.OnCompleted = func(model.RunView) { notified.Add(1) }
		done := mkRun(8, model.StatusCompleted, 1)
		done.Conclusion, done.CreatedAt, done.UpdatedAt = model.ConclusionSuccess, time.Now(), time.Now()
		if _, err := a.sh.Put(context.Background(), done); err != nil {
			t.Fatal(err)
		}
		a.p.sweepCompleted(context.Background(), time.Hour)
		a.p.sweepCompleted(context.Background(), time.Hour)
		runSettler(t, a.p.settler)
		waitFor(t, func() bool { return notified.Load() > 0 })
		time.Sleep(20 * time.Millisecond)
		if n := notified.Load(); n != 1 {
			t.Fatalf("sweep notified %d times", n)
		}
	})
}
