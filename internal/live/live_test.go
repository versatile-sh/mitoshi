package live

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const repo = "o/r"

type fakeSource struct {
	mu      sync.Mutex
	list    []model.Run
	runs    map[int64]model.Run
	listErr error
	getErr  error
	listN   atomic.Int32
	getN    atomic.Int32
}

func newFakeSource() *fakeSource {
	return &fakeSource{runs: map[int64]model.Run{}}
}

func (f *fakeSource) Provider() string { return "fake" }

func (f *fakeSource) ListRuns(_ context.Context, _ string, _ model.ListOptions) ([]model.Run, error) {
	f.listN.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]model.Run(nil), f.list...), nil
}

func (f *fakeSource) GetRun(_ context.Context, _ string, id int64, _ int) (model.Run, error) {
	f.getN.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return model.Run{}, f.getErr
	}
	r, ok := f.runs[id]
	if !ok {
		return model.Run{}, errors.New("not found")
	}
	r.ObservedAt = time.Now()
	return r, nil
}

func (f *fakeSource) History(context.Context, model.Run, int) ([]model.Run, error) { return nil, nil }

func (f *fakeSource) setList(runs ...model.Run) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = runs
	for _, r := range runs {
		if _, ok := f.runs[r.ID]; !ok {
			f.runs[r.ID] = r
		}
	}
}

func (f *fakeSource) setRun(r model.Run) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs[r.ID] = r
}

func (f *fakeSource) setListErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listErr = err
}

type fakeViewer struct{}

func (fakeViewer) View(_ context.Context, run model.Run) (model.RunView, error) {
	return model.RunView{Run: run, ElapsedS: float64(len(run.Jobs)), At: time.Now(), Analysis: model.Analysis{At: time.Now()}}, nil
}

func (fakeViewer) Summary(run model.Run) model.RunSummary {
	row := model.RunSummary{RunRef: run.RunRef, Workflow: run.Workflow, Status: run.Status, Conclusion: run.Conclusion, CreatedAt: run.CreatedAt, JobsTotal: len(run.Jobs)}
	if n := float64(len(run.Jobs)); n > 0 {
		row.MaxQueueS = &n
	}
	for _, j := range run.Jobs {
		if j.Status == model.StatusCompleted {
			row.JobsDone++
		}
	}
	return row
}

func mkRun(id int64, status model.Status, jobs int) model.Run {
	r := model.Run{RunRef: model.RunRef{Provider: "fake", Repo: repo, ID: id, Attempt: 1}, Workflow: "ci", Status: status}
	for i := 0; i < jobs; i++ {
		r.Jobs = append(r.Jobs, model.Job{ID: int64(i + 1), Name: "j", Status: status})
	}
	return r
}

func start(t *testing.T, src *fakeSource, fast, slow time.Duration, tweak ...func(*Poller)) *Poller {
	t.Helper()
	p := New(Options{Repos: []string{repo}, Source: src, Fast: fast, Slow: slow})
	p.v = fakeViewer{}
	for _, f := range tweak {
		f(p)
	}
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
	return p
}

func next(t *testing.T, ch <-chan model.Event) model.Event {
	t.Helper()
	select {
	case e, ok := <-ch:
		if !ok {
			t.Fatal("channel closed")
		}
		return e
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for event")
		return model.Event{}
	}
}

func quiet(t *testing.T, ch <-chan model.Event, d time.Duration) {
	t.Helper()
	select {
	case e := <-ch:
		t.Fatalf("unexpected event %s rev %d", e.Type, e.Rev)
	case <-time.After(d):
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition not met")
}

func TestRunsEventOnlyWhenContentChanges(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(1, model.StatusCompleted, 0))
		p := start(t, src, 2*time.Millisecond, 4*time.Millisecond)
		ch, cancel := p.Subscribe(repo, 0)
		defer cancel()
		e1 := next(t, ch)
		rows, ok := e1.Data.([]model.RunSummary)
		if e1.Type != model.EventRuns || !ok || len(rows) != 1 {
			t.Fatalf("first event = %+v", e1)
		}
		quiet(t, ch, 40*time.Millisecond)
		src.setList(mkRun(2, model.StatusCompleted, 0), mkRun(1, model.StatusCompleted, 0))
		e2 := next(t, ch)
		if e2.Seq <= e1.Seq || e2.Rev <= e1.Rev || len(e2.Data.([]model.RunSummary)) != 2 {
			t.Fatalf("second event = %+v after %+v", e2, e1)
		}
		if got := p.Runs(repo); len(got) != 2 {
			t.Fatalf("Runs = %d", len(got))
		}
	})
}

func TestIntervalAdaptsToActiveRuns(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		idle := newFakeSource()
		idle.setList(mkRun(1, model.StatusCompleted, 0))
		start(t, idle, 2*time.Millisecond, time.Hour)
		busy := newFakeSource()
		busy.setList(mkRun(1, model.StatusInProgress, 0))
		start(t, busy, 2*time.Millisecond, time.Hour)
		waitFor(t, func() bool { return busy.listN.Load() >= 5 })
		if idle.listN.Load() != 1 {
			t.Fatalf("idle polled %d times", idle.listN.Load())
		}
	})
}

func TestViewRevAndCompletedOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(7, model.StatusInProgress, 1))
		src.setRun(mkRun(7, model.StatusInProgress, 1))
		p := start(t, src, 2*time.Millisecond, 4*time.Millisecond)
		v, err := p.View(context.Background(), repo, 7, 0)
		if err != nil || v.Rev != 1 {
			t.Fatalf("view rev=%d err=%v", v.Rev, err)
		}
		ch, cancel := p.Subscribe(repo, 7)
		defer cancel()
		first := next(t, ch)
		if first.Type != model.EventRunView || first.Rev != 1 {
			t.Fatalf("snapshot = %s rev %d", first.Type, first.Rev)
		}
		quiet(t, ch, 40*time.Millisecond)
		if v2, _ := p.View(context.Background(), repo, 7, 0); v2.Rev != 1 {
			t.Fatalf("rev moved without change: %d", v2.Rev)
		}
		src.setRun(mkRun(7, model.StatusInProgress, 2))
		if e := next(t, ch); e.Type != model.EventRunView || e.Rev != 2 {
			t.Fatalf("event = %s rev %d", e.Type, e.Rev)
		}
		done := mkRun(7, model.StatusCompleted, 2)
		done.Conclusion = model.ConclusionSuccess
		src.setRun(done)
		var types []string
		for len(types) < 2 {
			types = append(types, next(t, ch).Type)
		}
		if types[0] != model.EventRunView || types[1] != model.EventRunCompleted {
			t.Fatalf("types = %v", types)
		}
		waitFor(t, func() bool {
			n := src.getN.Load()
			time.Sleep(20 * time.Millisecond)
			return src.getN.Load() == n
		})
		quiet(t, ch, 30*time.Millisecond)
		if v3, _ := p.View(context.Background(), repo, 7, 0); v3.Run.Status != model.StatusCompleted {
			t.Fatalf("cached view status = %s", v3.Run.Status)
		}
	})
}

func TestTouchRefreshesImmediately(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(1, model.StatusCompleted, 0))
		p := start(t, src, time.Hour, time.Hour)
		waitFor(t, func() bool { return src.listN.Load() == 1 })
		src.setList(mkRun(1, model.StatusCompleted, 0), mkRun(2, model.StatusQueued, 0))
		p.Touch(repo, 0)
		waitFor(t, func() bool { return len(p.Runs(repo)) == 2 })
	})
}

type limitErr struct{ reset time.Time }

func (e limitErr) Error() string             { return "limited" }
func (e limitErr) RateLimitReset() time.Time { return e.reset }

func TestRateLimitBacksOffAndKeepsLastGood(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(1, model.StatusInProgress, 0))
		p := start(t, src, 2*time.Millisecond, 2*time.Millisecond)
		waitFor(t, func() bool { return len(p.Runs(repo)) == 1 })
		src.setListErr(limitErr{reset: time.Now().Add(150 * time.Millisecond)})
		waitFor(t, func() bool {
			r := p.repos[repo]
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.until.After(time.Now())
		})
		n := src.listN.Load()
		time.Sleep(100 * time.Millisecond)
		if src.listN.Load() != n {
			t.Fatalf("polled during backoff: %d -> %d", n, src.listN.Load())
		}
		if len(p.Runs(repo)) != 1 {
			t.Fatal("last good state lost")
		}
		src.setListErr(nil)
		waitFor(t, func() bool { return src.listN.Load() > n })
	})
}

func TestUnwatchAfterIdle(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setRun(mkRun(5, model.StatusCompleted, 0))
		p := start(t, src, 2*time.Millisecond, 2*time.Millisecond, func(p *Poller) { p.unwatchAfter = 20 * time.Millisecond })
		if _, err := p.View(context.Background(), repo, 5, 0); err != nil {
			t.Fatal(err)
		}
		count := func() int {
			r := p.repos[repo]
			r.mu.Lock()
			defer r.mu.Unlock()
			return len(r.watches)
		}
		if count() != 1 {
			t.Fatalf("watches = %d", count())
		}
		waitFor(t, func() bool { return count() == 0 })
	})
}

func TestSubscribedRunStaysWatched(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setRun(mkRun(5, model.StatusCompleted, 0))
		p := start(t, src, 2*time.Millisecond, 2*time.Millisecond, func(p *Poller) { p.unwatchAfter = 10 * time.Millisecond })
		ch, cancel := p.Subscribe(repo, 5)
		if e := next(t, ch); e.Type != model.EventRunView {
			t.Fatalf("event = %s", e.Type)
		}
		time.Sleep(50 * time.Millisecond)
		r := p.repos[repo]
		r.mu.Lock()
		n := len(r.watches)
		r.mu.Unlock()
		if n != 1 {
			t.Fatalf("watch dropped while subscribed: %d", n)
		}
		cancel()
	})
}

func TestSubscribeCancelIdempotentAndCloses(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}})
	ch, cancel := p.Subscribe(repo, 0)
	cancel()
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("unexpected event")
		}
	case <-time.After(time.Second):
		t.Fatal("channel not closed")
	}
	other, cancelOther := p.Subscribe("x/y", 0)
	cancelOther()
	if _, ok := <-other; ok {
		t.Fatal("unknown repo channel must be closed")
	}
}

func TestSlowSubscriberCoalescesToLatest(t *testing.T) {
	t.Parallel()
	s := newSub(repo, 0)
	defer s.close()
	const total = 500
	for i := 1; i <= total; i++ {
		s.push(model.Event{Seq: int64(i), Type: model.EventRuns})
	}
	var got []model.Event
	for {
		select {
		case e := <-s.out:
			got = append(got, e)
			continue
		case <-time.After(50 * time.Millisecond):
		}
		break
	}
	if len(got) == 0 || len(got) > outBuffer+2 {
		t.Fatalf("delivered %d of %d", len(got), total)
	}
	if got[len(got)-1].Seq != total {
		t.Fatalf("last seq = %d", got[len(got)-1].Seq)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Seq <= got[i-1].Seq {
			t.Fatalf("seq not monotonic: %v", got)
		}
	}
}

func TestPusherNeverBlocks(t *testing.T) {
	t.Parallel()
	s := newSub(repo, 0)
	defer s.close()
	done := make(chan struct{})
	go func() {
		for i := 0; i < 10000; i++ {
			s.push(model.Event{Seq: int64(i), Type: model.EventRuns})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("push blocked")
	}
}

type innerSamples struct{ m map[int64][]model.Sample }

func (i innerSamples) Samples(context.Context, model.Run) (map[int64][]model.Sample, error) {
	return i.m, nil
}

func TestIngestMergesWithInnerSource(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	inner := innerSamples{m: map[int64][]model.Sample{1: {{JobID: 1, Seq: 1, T: base}, {JobID: 1, Seq: 3, T: base.Add(2 * time.Second)}}}}
	st := newSampleStore()
	m := &mergedSamples{pushed: st, inner: inner}
	ref := model.RunRef{Repo: repo, ID: 9}
	st.add(ref, []model.Sample{
		{JobID: 1, Seq: 3, T: base.Add(2 * time.Second)},
		{JobID: 1, Seq: 2, T: base.Add(time.Second)},
		{JobID: 2, Seq: 1, T: base},
	})
	got, err := m.Samples(context.Background(), model.Run{RunRef: ref})
	if err != nil {
		t.Fatal(err)
	}
	if len(got[1]) != 3 || got[1][1].Seq != 2 || len(got[2]) != 1 {
		t.Fatalf("merged = %+v", got)
	}
	other, _ := m.Samples(context.Background(), model.Run{RunRef: model.RunRef{Repo: repo, ID: 10}})
	if len(other[1]) != 2 || len(other[2]) != 0 {
		t.Fatalf("leak across runs: %+v", other)
	}
}

func TestSampleStoreBounds(t *testing.T) {
	t.Parallel()
	st := newSampleStore()
	ref := model.RunRef{Repo: repo, ID: 1}
	batch := make([]model.Sample, maxSamplesPerJob+5)
	for i := range batch {
		batch[i] = model.Sample{JobID: 1, Seq: int64(i)}
	}
	st.add(ref, batch)
	got := st.get(ref)[1]
	if len(got) != maxSamplesPerJob || got[0].Seq != 5 {
		t.Fatalf("len=%d first=%d", len(got), got[0].Seq)
	}
	for i := 0; i < maxSampledRuns+3; i++ {
		st.add(model.RunRef{Repo: repo, ID: int64(100 + i)}, []model.Sample{{JobID: 1}})
	}
	if len(st.runs) != maxSampledRuns {
		t.Fatalf("runs = %d", len(st.runs))
	}
}

func TestIngestRefreshesWatchedView(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setRun(mkRun(3, model.StatusCompleted, 1))
	p := start(t, src, time.Hour, time.Hour)
	ch, cancel := p.Subscribe(repo, 3)
	defer cancel()
	if e := next(t, ch); e.Rev != 1 {
		t.Fatalf("rev = %d", e.Rev)
	}
	gets := src.getN.Load()
	p.Ingest(model.RunRef{Repo: repo, ID: 3}, []model.Sample{{JobID: 1}})
	waitFor(t, func() bool {
		r := p.repos[repo]
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, w := range r.watches {
			if w.dirty {
				return false
			}
		}
		return true
	})
	if src.getN.Load() != gets {
		t.Fatalf("ingest refetched a completed run: %d -> %d", gets, src.getN.Load())
	}
}

func TestViewErrors(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	p := New(Options{Repos: []string{repo}, Source: src})
	p.v = fakeViewer{}
	if _, err := p.View(context.Background(), "x/y", 1, 0); err == nil {
		t.Error("want unknown repo error")
	}
	if _, err := p.View(context.Background(), repo, 99, 0); err == nil {
		t.Error("want not found error")
	}
	if err := New(Options{}).Run(context.Background()); err == nil {
		t.Error("want no source error")
	}
}

func TestListRowsCarryJobCountsFetchedOnce(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setList(mkRun(1, model.StatusCompleted, 0), mkRun(2, model.StatusCompleted, 0))
	src.setRun(mkRun(1, model.StatusCompleted, 3))
	src.setRun(mkRun(2, model.StatusCompleted, 5))
	p := start(t, src, 2*time.Millisecond, 2*time.Millisecond)
	waitFor(t, func() bool {
		rows := p.Runs(repo)
		return len(rows) == 2 && rows[0].JobsTotal == 3 && rows[1].JobsTotal == 5 && rows[1].MaxQueueS != nil && *rows[1].MaxQueueS == 5
	})
	gets := src.getN.Load()
	n := src.listN.Load()
	waitFor(t, func() bool { return src.listN.Load() >= n+3 })
	if src.getN.Load() != gets {
		t.Fatalf("completed runs refetched: %d -> %d", gets, src.getN.Load())
	}
}

func TestListRowsKeepZeroCountsWhenRunIsUnavailable(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setList(mkRun(1, model.StatusCompleted, 0))
	p := start(t, src, 2*time.Millisecond, 2*time.Millisecond)
	waitFor(t, func() bool { return src.getN.Load() >= 1 })
	n := src.listN.Load()
	waitFor(t, func() bool { return src.listN.Load() >= n+3 })
	if got := src.getN.Load(); got != 1 {
		t.Fatalf("failed fetch retried %d times", got)
	}
	if rows := p.Runs(repo); len(rows) != 1 || rows[0].JobsTotal != 0 {
		t.Fatalf("rows %+v", rows)
	}
}

type memCache struct {
	mu sync.Mutex
	m  map[string]model.CacheEntry
}

func (c *memCache) GetCache(_ context.Context, kind, key string) (model.CacheEntry, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[kind+"|"+key]
	return e, ok, nil
}

func (c *memCache) PutCache(_ context.Context, kind, key string, e model.CacheEntry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]model.CacheEntry{}
	}
	c.m[kind+"|"+key] = e
	return nil
}

func TestWarmStartServesRunsBeforeAnyCall(t *testing.T) {
	cache := &memCache{}
	rows := []model.RunSummary{{RunRef: model.RunRef{Provider: "fake", Repo: "o/r", ID: 1, Attempt: 1}, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, JobsDone: 2, JobsTotal: 2}}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	_ = cache.PutCache(context.Background(), kindRuns, "o/r", model.CacheEntry{Body: raw})
	src := newFakeSource()
	p := New(Options{Repos: []string{"o/r"}, Source: src, Cache: cache})
	got := p.Runs("o/r")
	if len(got) != 1 || got[0].ID != 1 || got[0].JobsTotal != 2 {
		t.Fatalf("Runs before any call = %+v", got)
	}
}

type ratioDetector struct{}

func (ratioDetector) ID() string      { return "TEST002" }
func (ratioDetector) Needs() []string { return nil }
func (ratioDetector) Detect(in model.Input) []model.Finding {
	out := make([]model.Finding, 0, int(in.Config.ShardRatio))
	for i := range int(in.Config.ShardRatio) {
		out = append(out, model.Finding{ID: "TEST002:" + string(rune('a'+i)), Detector: "TEST002", Title: "t", Severity: model.SeverityLow})
	}
	return out
}

func TestReconfigureRecomputesOpenViews(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	run := mkRun(7, model.StatusCompleted, 1)
	src.setList(run)
	src.setRun(run)
	eng := engine.New(nil, nil)
	eng.Detectors = []model.Detector{ratioDetector{}}
	eng.Config.ShardRatio = 1
	p := New(Options{Repos: []string{repo}, Source: src, Engine: eng, Fast: 2 * time.Millisecond, Slow: 4 * time.Millisecond})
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
	v, err := p.View(context.Background(), repo, 7, 0)
	if err != nil || len(v.Analysis.Findings) != 1 {
		t.Fatalf("view findings=%d err=%v", len(v.Analysis.Findings), err)
	}
	ch, stop := p.Subscribe(repo, 7)
	defer stop()
	cfg := eng.Config
	cfg.ShardRatio = 3
	eng.Reconfigure(eng.Detectors, cfg)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case e := <-ch:
			if rv, ok := e.Data.(model.RunView); ok && e.Type == model.EventRunView && len(rv.Analysis.Findings) == 3 {
				return
			}
		case <-deadline:
			t.Fatal("no recomputed run.view after Reconfigure")
		}
	}
}
