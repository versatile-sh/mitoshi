package live

import (
	"context"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func hookRun(run model.Run) github.Hook {
	return github.Hook{Event: "workflow_run", Repo: repo, Ref: run.RunRef, Run: &run}
}

func hookJob(ref model.RunRef, job model.Job) github.Hook {
	return github.Hook{Event: "workflow_job", Repo: repo, Ref: ref, Job: &job}
}

func rowsOf(t *testing.T, ch <-chan model.Event) []model.RunSummary {
	t.Helper()
	e := next(t, ch)
	rows, ok := e.Data.([]model.RunSummary)
	if e.Type != model.EventRuns || !ok {
		t.Fatalf("event = %+v", e)
	}
	return rows
}

func TestHookRunPushesRowWithoutPolling(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(1, model.StatusCompleted, 0))
		p := start(t, src, time.Hour, time.Hour)
		ch, cancel := p.Subscribe(repo, 0)
		defer cancel()
		if rows := rowsOf(t, ch); len(rows) != 1 {
			t.Fatalf("first rows = %d", len(rows))
		}
		waitFor(t, func() bool { return src.getN.Load() >= 1 })
		time.Sleep(30 * time.Millisecond)
		listed, gets := src.listN.Load(), src.getN.Load()
		run := mkRun(2, model.StatusInProgress, 0)
		run.CreatedAt = time.Now()
		p.ApplyHook(hookRun(run))
		rows := rowsOf(t, ch)
		if len(rows) != 2 || rows[0].ID != 2 || rows[0].Status != model.StatusInProgress {
			t.Fatalf("rows = %+v", rows)
		}
		done := run
		done.Status, done.Conclusion = model.StatusCompleted, model.ConclusionSuccess
		p.ApplyHook(hookRun(done))
		if rows := rowsOf(t, ch); rows[0].Status != model.StatusCompleted {
			t.Fatalf("rows = %+v", rows)
		}
		time.Sleep(30 * time.Millisecond)
		if src.listN.Load() != listed || src.getN.Load() != gets {
			t.Fatalf("hook caused calls: list %d -> %d, get %d -> %d", listed, src.listN.Load(), gets, src.getN.Load())
		}
		info := p.Sources()
		if len(info) != 1 || info[0].Source != SourceWebhook || info[0].LastDelivery.IsZero() {
			t.Fatalf("sources = %+v", info)
		}
	})
}

func TestHookJobUpdatesJobCountsAndWatchedView(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setList(mkRun(7, model.StatusInProgress, 0))
	src.setRun(mkRun(7, model.StatusInProgress, 1))
	p := New(Options{Repos: []string{repo}, Source: src, Fast: time.Hour, Slow: time.Hour})
	p.v = fakeViewer{}
	r := p.repo(repo)
	ch, cancel := p.Subscribe(repo, 7)
	defer cancel()
	p.cycle(context.Background(), r, modeFull)
	first := next(t, ch)
	if first.Type != model.EventRunView || first.Rev != 1 {
		t.Fatalf("snapshot = %s rev %d", first.Type, first.Rev)
	}
	gets := src.getN.Load()
	p.ApplyHook(hookRun(mkRun(7, model.StatusInProgress, 1)))
	ref := mkRun(7, model.StatusInProgress, 0).RunRef
	p.ApplyHook(hookJob(ref, model.Job{ID: 2, Name: "extra", Status: model.StatusInProgress}))
	p.cycle(context.Background(), r, p.touchMode(r))
	for v, ok := (model.RunView{}), false; !ok || len(v.Run.Jobs) != 2; {
		v, ok = next(t, ch).Data.(model.RunView)
	}
	if src.getN.Load() != gets {
		t.Fatalf("job hook refetched the run: %d -> %d", gets, src.getN.Load())
	}
}

func TestHookCompletedRunMarksWatchDoneWithoutFetch(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setList(mkRun(8, model.StatusInProgress, 0))
	src.setRun(mkRun(8, model.StatusInProgress, 1))
	p := New(Options{Repos: []string{repo}, Source: src, Fast: time.Hour, Slow: time.Hour})
	p.v = fakeViewer{}
	r := p.repo(repo)
	ch, cancel := p.Subscribe(repo, 8)
	defer cancel()
	p.cycle(context.Background(), r, modeFull)
	next(t, ch)
	gets := src.getN.Load()
	p.ApplyHook(hookRun(mkRun(8, model.StatusCompleted, 1)))
	p.cycle(context.Background(), r, p.touchMode(r))
	var types []string
	for len(types) < 2 {
		types = append(types, next(t, ch).Type)
	}
	if types[0] != model.EventRunView || types[1] != model.EventRunCompleted {
		t.Fatalf("types = %v", types)
	}
	if src.getN.Load() != gets {
		t.Fatalf("completion refetched: %d -> %d", gets, src.getN.Load())
	}
}

func TestHookCompletedRunWithOpenJobsReconciles(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setRun(mkRun(9, model.StatusInProgress, 1))
	p := start(t, src, time.Hour, time.Hour)
	ch, cancel := p.Subscribe(repo, 9)
	defer cancel()
	next(t, ch)
	gets := src.getN.Load()
	run := mkRun(9, model.StatusCompleted, 1)
	run.Jobs[0].Status = model.StatusInProgress
	src.setRun(mkRun(9, model.StatusCompleted, 1))
	p.ApplyHook(hookRun(run))
	waitFor(t, func() bool { return src.getN.Load() > gets })
}

type latchedSource struct {
	*fakeSource
	latch atomic.Pointer[chan struct{}]
}

func (s *latchedSource) GetRun(ctx context.Context, repoName string, id int64, attempt int) (model.Run, error) {
	run, err := s.fakeSource.GetRun(ctx, repoName, id, attempt)
	if latch := s.latch.Load(); latch != nil {
		<-*latch
	}
	return run, err
}

func TestADeliveryWhileTheRunIsReadLeavesNoJobOpen(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := &latchedSource{fakeSource: newFakeSource()}
		src.setRun(mkRun(9, model.StatusInProgress, 1))
		p := New(Options{Repos: []string{repo}, Source: src, Fast: time.Hour, Slow: time.Hour})
		p.v = fakeViewer{}
		startPoller(t, p)
		ch, cancel := p.Subscribe(repo, 9)
		defer cancel()
		next(t, ch)
		synctest.Wait()

		src.setRun(mkRun(9, model.StatusCompleted, 1))
		latch := make(chan struct{})
		src.latch.Store(&latch)
		p.wantList(p.repo(repo))
		synctest.Wait()
		late := mkRun(9, model.StatusCompleted, 1)
		late.Jobs[0].Status = model.StatusInProgress
		p.ApplyHook(hookRun(late))
		src.latch.Store(nil)
		close(latch)
		synctest.Wait()

		v, err := p.View(context.Background(), repo, 9, 1)
		if err != nil {
			t.Fatal(err)
		}
		if got := v.Run.Jobs[0].Status; got != model.StatusCompleted {
			t.Errorf("the run ended and GitHub said that its job did too, and the page still says %q", got)
		}
	})
}

func TestHookJobOfUnknownRunAsksForListRefresh(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(1, model.StatusCompleted, 0))
		p := start(t, src, time.Hour, time.Hour)
		waitFor(t, func() bool { return src.listN.Load() == 1 })
		p.ApplyHook(hookJob(model.RunRef{Provider: "github", Repo: repo, ID: 99, Attempt: 1}, model.Job{ID: 1, Status: model.StatusQueued}))
		waitFor(t, func() bool { return src.listN.Load() == 2 })
	})
}

func TestHookedRepoReconcilesSlowly(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(1, model.StatusInProgress, 0))
		p := New(Options{Repos: []string{repo}, Source: src, Fast: time.Millisecond, Slow: time.Millisecond, Reconcile: time.Hour})
		p.v = fakeViewer{}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() { _ = p.Run(ctx) }()
		waitFor(t, func() bool { return src.listN.Load() >= 2 })
		p.ApplyHook(github.Hook{Event: "pull_request", Repo: repo})
		time.Sleep(20 * time.Millisecond)
		n := src.listN.Load()
		time.Sleep(60 * time.Millisecond)
		if got := src.listN.Load(); got > n+1 {
			t.Fatalf("polled while webhook healthy: %d -> %d", n, got)
		}
	})
}

func TestHookExpiresBackToPolling(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	p := New(Options{Repos: []string{repo}, HookTTL: 15 * time.Minute})
	p.now = func() time.Time { return now }
	p.ApplyHook(github.Hook{Event: "push", Repo: repo})
	if got := p.Sources()[0].Source; got != SourceWebhook {
		t.Fatalf("source = %s", got)
	}
	now = now.Add(16 * time.Minute)
	if got := p.Sources()[0].Source; got != SourcePolling {
		t.Fatalf("source after ttl = %s", got)
	}
}

func TestHookWindowBacksPollingOffAndResumes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	p := New(Options{Repos: []string{repo}, Fast: 3 * time.Second, Slow: 15 * time.Second, Reconcile: 10 * time.Minute, HookTTL: 2 * time.Minute})
	p.now = func() time.Time { return now }
	r := p.repo(repo)
	r.reconciled = now
	p.ApplyHook(github.Hook{Event: "push", Repo: repo})
	if w := p.nextWait(r, false); w != 10*time.Minute {
		t.Fatalf("healthy wait = %v, want the reconcile cadence", w)
	}
	if p.timerMode(r) != modeWatch {
		t.Fatal("healthy webhook must not list runs")
	}
	now = now.Add(119 * time.Second)
	if got := p.Sources()[0].Source; got != SourceWebhook {
		t.Fatalf("inside the window source = %s", got)
	}
	now = now.Add(2 * time.Second)
	if got := p.Sources()[0].Source; got != SourcePolling {
		t.Fatalf("after the window source = %s", got)
	}
	if w := p.nextWait(r, false); w != 15*time.Second {
		t.Fatalf("resumed wait = %v, want the slow poll", w)
	}
	if p.timerMode(r) != modeFull {
		t.Fatal("polling must resume after the window")
	}
}

func TestIdleBackoffDoublesToCeilingAndResets(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}, Slow: 10 * time.Second, IdleMax: 80 * time.Second})
	r := p.repo(repo)
	var got []time.Duration
	for i := 0; i < 6; i++ {
		got = append(got, p.nextWait(r, false))
	}
	want := []time.Duration{10, 20, 40, 80, 80, 80}
	for i, w := range want {
		if got[i] != w*time.Second {
			t.Fatalf("waits = %v", got)
		}
	}
	if w := p.nextWait(r, true); w != 3*time.Second {
		t.Fatalf("active wait = %v", w)
	}
	if w := p.nextWait(r, false); w != 10*time.Second {
		t.Fatalf("wait after activity = %v", w)
	}
}

func TestSetTuningChangesTheNextWait(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	p := New(Options{Repos: []string{repo}, Slow: 10 * time.Second, IdleMax: 80 * time.Second, Reconcile: 10 * time.Minute, HookTTL: time.Hour})
	p.now = func() time.Time { return now }
	r := p.repo(repo)
	for range 5 {
		p.nextWait(r, false)
	}
	p.SetTuning(Tuning{IdleMax: 20 * time.Second, Reconcile: 5 * time.Minute, HookTTL: 2 * time.Minute})
	if w := p.nextWait(r, false); w != 20*time.Second {
		t.Fatalf("idle wait = %v, want the new ceiling", w)
	}
	r.reconciled = now
	p.ApplyHook(github.Hook{Event: "push", Repo: repo})
	if w := p.nextWait(r, false); w != 5*time.Minute {
		t.Fatalf("wait of a repository with a webhook = %v", w)
	}
	now = now.Add(3 * time.Minute)
	if got := p.Sources()[0].Source; got != SourcePolling {
		t.Fatalf("source after the new window = %s", got)
	}
	p.SetTuning(Tuning{})
	if got := *p.tuning.Load(); got.Reconcile != defaultReconcile || got.HookTTL != defaultHookTTL {
		t.Fatalf("defaults = %+v", got)
	}
}

func TestIdleBackoffCappedWhileWatchedByBrowser(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}, Slow: 10 * time.Second, IdleMax: 10 * time.Minute})
	_, cancel := p.Subscribe(repo, 0)
	defer cancel()
	r := p.repo(repo)
	var last time.Duration
	for i := 0; i < 12; i++ {
		last = p.nextWait(r, false)
	}
	if last != liveIdleMax {
		t.Fatalf("wait = %v", last)
	}
}

func TestLegacyIdleStaysFixedWithoutIdleMax(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}, Slow: 10 * time.Second})
	r := p.repo(repo)
	for i := 0; i < 5; i++ {
		if w := p.nextWait(r, false); w != 10*time.Second {
			t.Fatalf("wait = %v", w)
		}
	}
}

func TestLowRateLimitPausesPolling(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setList(mkRun(1, model.StatusInProgress, 0))
	remaining := 50
	p := New(Options{Repos: []string{repo}, Source: src, Fast: time.Millisecond, Slow: time.Millisecond, RateFloor: 100, Remaining: func() int { return remaining }})
	p.v = fakeViewer{}
	if w := p.nextWait(p.repo(repo), true); w < rateBackoff {
		t.Fatalf("wait = %v", w)
	}
	if got := p.Sources()[0]; !got.RateLimitLow {
		t.Fatalf("info = %+v", got)
	}
	p.cycle(context.Background(), p.repo(repo), modeFull)
	if src.listN.Load() != 0 {
		t.Fatal("polled below the rate floor")
	}
	remaining = 4000
	p.cycle(context.Background(), p.repo(repo), modeFull)
	if src.listN.Load() != 1 {
		t.Fatal("did not poll above the rate floor")
	}
}

func TestCallsPerHourCountsSourceCalls(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setList(mkRun(1, model.StatusCompleted, 0))
	p := New(Options{Repos: []string{repo}, Source: src})
	for i := 0; i < 6; i++ {
		_, _ = p.opt.Source.ListRuns(context.Background(), repo, model.ListOptions{})
	}
	if got := p.Sources()[0].CallsPerHour; got != 6 {
		t.Fatalf("calls in the last hour = %d, 6 were made", got)
	}
}

func TestAMinuteAfterTheStartTheRequestsOfTheLastHourAreTheOnesThatWereSent(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	var c hourCounter
	for i := range 33 {
		c.add(start.Add(time.Duration(i) * 2 * time.Second))
	}
	for after, want := range map[time.Duration]int{90 * time.Second: 33, 10 * time.Minute: 33, 59 * time.Minute: 33, 62 * time.Minute: 0} {
		if got := c.lastHour(start.Add(after)); got != want {
			t.Errorf("%s after the start %d requests in the last hour, want %d", after, got, want)
		}
	}
}

func TestHourCounterForgetsOldBuckets(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	var c hourCounter
	c.add(start)
	c.add(start.Add(time.Minute))
	if got := c.lastHour(start.Add(2 * time.Hour)); got != 0 {
		t.Fatalf("lastHour = %d", got)
	}
	if got := c.lastHour(start.Add(time.Hour)); got != 1 {
		t.Fatalf("lastHour = %d", got)
	}
}

func TestHistoryIsCachedAcrossViews(t *testing.T) {
	t.Parallel()
	src := &historySource{fakeSource: newFakeSource()}
	p := New(Options{Repos: []string{repo}, Source: src})
	c := cacheHistory(src, p)
	run := mkRun(1, model.StatusInProgress, 0)
	for i := 0; i < 4; i++ {
		if _, err := c.History(context.Background(), run, 5); err != nil {
			t.Fatal(err)
		}
	}
	if src.histN.Load() != 1 {
		t.Fatalf("history calls = %d", src.histN.Load())
	}
}

type historySource struct {
	*fakeSource
	histN atomic.Int32
}

func (h *historySource) History(context.Context, model.Run, int) ([]model.Run, error) {
	h.histN.Add(1)
	return nil, nil
}

func TestHookedRepoRefreshesAViewedRunningRunFromWebhooksWithoutFetching(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		src := newFakeSource()
		src.setList(mkRun(7, model.StatusInProgress, 1))
		src.setRun(mkRun(7, model.StatusInProgress, 1))
		p := New(Options{Repos: []string{repo}, Source: src, Fast: 2 * time.Millisecond, Slow: time.Hour, Reconcile: time.Hour})
		p.v = fakeViewer{}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() { _ = p.Run(ctx) }()
		ch, stop := p.Subscribe(repo, 7)
		defer stop()
		if e := next(t, ch); e.Type != model.EventRunView || e.Rev != 1 {
			t.Fatalf("snapshot = %s rev %d", e.Type, e.Rev)
		}
		p.ApplyHook(github.Hook{Event: "pull_request", Repo: repo})
		waitFor(t, func() bool { return len(p.Sources()) == 1 && p.Sources()[0].Source == SourceWebhook })
		time.Sleep(30 * time.Millisecond)
		listed, gets := src.listN.Load(), src.getN.Load()
		p.ApplyHook(hookJob(model.RunRef{Provider: "github", Repo: repo, ID: 7, Attempt: 1}, model.Job{ID: 2, Status: model.StatusInProgress}))
		if e := next(t, ch); e.Type != model.EventRunView || len(e.Data.(model.RunView).Run.Jobs) != 2 {
			t.Fatalf("event = %+v", e)
		}
		if src.listN.Load() != listed {
			t.Fatalf("list polled: %d -> %d", listed, src.listN.Load())
		}
		time.Sleep(30 * time.Millisecond)
		if src.getN.Load() != gets {
			t.Fatalf("viewed run refetched while webhooks arrive: %d -> %d", gets, src.getN.Load())
		}
	})
}

func TestPushedSamplesReplaceTheInnerReadOfARunningRun(t *testing.T) {
	t.Parallel()
	inner := &countingSamples{}
	st := newSampleStore()
	m := &mergedSamples{pushed: st, inner: inner}
	ref := model.RunRef{Repo: repo, ID: 4}
	run := model.Run{RunRef: ref, Status: model.StatusInProgress}
	if _, err := m.Samples(context.Background(), run); err != nil || inner.n.Load() != 1 {
		t.Fatalf("without pushed samples the inner source is read: n=%d err=%v", inner.n.Load(), err)
	}
	st.add(ref, []model.Sample{{JobID: 1, Seq: 1}})
	got, _ := m.Samples(context.Background(), run)
	if inner.n.Load() != 1 || len(got[1]) != 1 {
		t.Fatalf("inner read while pushing: n=%d got=%+v", inner.n.Load(), got)
	}
	run.Status = model.StatusCompleted
	_, _ = m.Samples(context.Background(), run)
	if inner.n.Load() != 2 {
		t.Fatalf("completed run must read the inner source: n=%d", inner.n.Load())
	}
}

type countingSamples struct{ n atomic.Int32 }

func (c *countingSamples) Samples(context.Context, model.Run) (map[int64][]model.Sample, error) {
	c.n.Add(1)
	return nil, nil
}

func TestTheRowsALendGaveStayAsTheyWere(t *testing.T) {
	t.Parallel()
	clock, src := newFakeClock(), newAttemptSource()
	for id := range int64(defaultLimit) {
		src.list = append(src.list, withoutJobs(attemptOf(id+1, 1, model.StatusInProgress, clock.Now())))
	}
	p := newBehindPoller(t, src, clock, &memCache{})
	p.Refresh(context.Background(), repo)
	lent, full := p.Lend(context.Background(), repo)
	before := slices.Clone(lent)
	if len(lent) != defaultLimit || !full {
		t.Fatalf("%d rows, full %v; want all that are kept", len(lent), full)
	}
	done := withoutJobs(attemptOf(3, 1, model.StatusCompleted, clock.Now()))
	p.ApplyHook(hookRun(done))
	p.ApplyHook(hookRun(withoutJobs(attemptOf(99, 1, model.StatusQueued, clock.Now().Add(time.Minute)))))
	now, _ := p.Lend(context.Background(), repo)
	if !reflect.DeepEqual(lent, before) || reflect.DeepEqual(now, before) || len(now) != defaultLimit {
		t.Fatal("the rows a reader holds have to stay while the poller goes on")
	}
	listed := p.List(context.Background(), repo)
	listed[0].Title = "changed by its reader"
	if again, _ := p.Lend(context.Background(), repo); again[0].Title == listed[0].Title {
		t.Fatal("a list has to be a copy")
	}
	if rows, full := p.Lend(context.Background(), "o/unknown"); rows != nil || full {
		t.Fatalf("a repository nobody follows: %v, %v", rows, full)
	}
}
