package api

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type loaderHub struct {
	calls   atomic.Int32
	release chan struct{}
	err     error
	status  model.Status
	piece   string
}

func (h *loaderHub) Runs(string) []model.RunSummary { return nil }
func (h *loaderHub) View(context.Context, string, int64, int) (model.RunView, error) {
	return model.RunView{}, errors.New("a light read must not build a view")
}
func (h *loaderHub) Subscribe(string, int64) (<-chan model.Event, func()) { return nil, func() {} }
func (h *loaderHub) Ingest(model.RunRef, []model.Sample) error            { return nil }
func (h *loaderHub) Touch(string, int64)                                  {}

func (h *loaderHub) RunJobs(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	h.calls.Add(1)
	if h.piece != "" {
		trail.Used(ctx, h.piece, time.Unix(1_700_000_000, 0))
	}
	if h.release != nil {
		select {
		case <-h.release:
		case <-ctx.Done():
			return model.Run{}, ctx.Err()
		}
	}
	if h.err != nil {
		return model.Run{}, h.err
	}
	return model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: attempt}, Status: h.status, Jobs: []model.Job{{ID: id, Name: "j", Status: model.StatusCompleted}}}, nil
}

func lightHandlers(h *loaderHub, wait time.Duration) *Handlers {
	s := New(Config{Hub: h, Now: time.Now})
	s.lightWait = wait
	return s
}

func lightRefs(n int) []scanRef {
	refs := make([]scanRef, n)
	for i := range refs {
		refs[i] = scanRef{repo: "o/r", rs: model.RunSummary{RunRef: model.RunRef{Repo: "o/r", ID: int64(i + 1), Attempt: 1}}}
	}
	return refs
}

func TestLightRunsReturnsWhatIsReadyAndCountsTheRestAsPending(t *testing.T) {
	t.Parallel()
	h := &loaderHub{release: make(chan struct{}), status: model.StatusCompleted}
	s := lightHandlers(h, 20*time.Millisecond)
	views, failed, pending := s.lightRuns(context.Background(), lightRefs(3))
	if len(views) != 0 || failed != 0 || pending != 3 {
		t.Fatalf("views=%d failed=%d pending=%d, want 0 0 3", len(views), failed, pending)
	}
	close(h.release)
	s.lightWait = time.Second
	views, failed, pending = s.lightRuns(context.Background(), lightRefs(3))
	if len(views) != 3 || failed != 0 || pending != 0 {
		t.Fatalf("views=%d failed=%d pending=%d, want 3 0 0", len(views), failed, pending)
	}
	if len(views[0].Jobs) != 1 {
		t.Fatalf("jobs = %+v", views[0].Jobs)
	}
}

type newestOnlyHub struct{ loaderHub }

func (h *newestOnlyHub) RunJobs(ctx context.Context, repo string, id int64, _ int) (model.Run, error) {
	return h.loaderHub.RunJobs(ctx, repo, id, 2)
}

func TestAnAnswerForAnotherAttemptIsNotTakenForTheOneBefore(t *testing.T) {
	t.Parallel()
	refs := lightRefs(1)
	refs[0].rs.Attempt = 2
	count := func(h core.Hub) int {
		s := New(Config{Hub: h, Now: time.Now})
		s.lightWait = time.Second
		views, failed, pending := s.lightRuns(t.Context(), refs)
		if len(views) != 1 || failed != 0 || pending != 0 {
			t.Fatalf("views=%d failed=%d pending=%d", len(views), failed, pending)
		}
		return len(withJobs(views[0]).Executions())
	}
	if got := count(&loaderHub{status: model.StatusCompleted}); got != 2 {
		t.Errorf("a job that ran in both attempts is there %d times", got)
	}
	if got := count(&newestOnlyHub{loaderHub{status: model.StatusCompleted}}); got != 1 {
		t.Errorf("a job of the only attempt that is known is there %d times", got)
	}
}

func TestLightRunsReadsAFinishedRunOnceAcrossRequests(t *testing.T) {
	t.Parallel()
	h := &loaderHub{status: model.StatusCompleted}
	s := lightHandlers(h, time.Second)
	for range 4 {
		if views, _, pending := s.lightRuns(context.Background(), lightRefs(5)); len(views) != 5 || pending != 0 {
			t.Fatalf("views=%d pending=%d", len(views), pending)
		}
	}
	if got := h.calls.Load(); got != 5 {
		t.Fatalf("source reads = %d, want 5 (one per finished run)", got)
	}
}

func TestARunThatWaitedForAnApprovalIsReadAgainOnceItEnded(t *testing.T) {
	t.Parallel()
	h := &loaderHub{status: model.StatusCompleted}
	s := lightHandlers(h, time.Second)
	refs := lightRefs(1)
	for i, conclusion := range []model.Conclusion{model.ConclusionActionRequired, model.ConclusionActionRequired, model.ConclusionSuccess, model.ConclusionSuccess} {
		refs[0].rs.Conclusion = conclusion
		s.lightRuns(t.Context(), refs)
		if got, want := h.calls.Load(), int32(1+i/2); got != want {
			t.Fatalf("%d reads after report %d, want %d", got, i+1, want)
		}
	}
}

func TestALoadedRunIsReadAgainOnceSomethingItWasMadeFromChanged(t *testing.T) {
	t.Parallel()
	h := &loaderHub{status: model.StatusCompleted, piece: "run"}
	s, board := lightHandlers(h, time.Second), trail.New(time.Now)
	read := func(path string, calls int32) {
		t.Helper()
		ctx, open := board.Open(context.Background(), "", path)
		defer open.Close()
		if views, _, _ := s.lightRuns(ctx, lightRefs(1)); len(views) != 1 || h.calls.Load() != calls {
			t.Fatalf("%s: %d views after %d reads, want 1 after %d", path, len(views), h.calls.Load(), calls)
		}
		if at, _ := trail.Age(ctx); at.IsZero() {
			t.Fatalf("%s: the answer does not know what the run was made from", path)
		}
	}
	read("stats", 1)
	read("queue", 1)
	sub := board.Subscribe("")
	defer sub.Close()
	board.Checked(context.Background(), "o/r", "run", trail.Changed)
	if got := sub.Take(); len(got) != 2 || !got[0].Changed || !got[1].Changed {
		t.Fatalf("told %+v, want both pages to be read again", got)
	}
	read("stats", 2)
	read("queue", 2)
}

func TestLightRunsRereadsARunStillInProgressAfterItsTTL(t *testing.T) {
	t.Parallel()
	h := &loaderHub{status: model.StatusInProgress}
	clock := time.Unix(1_700_000_000, 0)
	var mu sync.Mutex
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	s := New(Config{Hub: h, Now: now})
	s.lightWait = time.Second
	s.lightRuns(context.Background(), lightRefs(1))
	s.lightRuns(context.Background(), lightRefs(1))
	if h.calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 inside the TTL", h.calls.Load())
	}
	mu.Lock()
	clock = clock.Add(loaderLiveTTL + time.Second)
	mu.Unlock()
	s.lightRuns(context.Background(), lightRefs(1))
	if h.calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 after the TTL", h.calls.Load())
	}
}

func TestLightRunsCountsAFailedReadOnceAndBacksOff(t *testing.T) {
	t.Parallel()
	h := &loaderHub{err: errors.New("boom")}
	s := lightHandlers(h, time.Second)
	for range 3 {
		if _, failed, pending := s.lightRuns(context.Background(), lightRefs(2)); failed != 2 || pending != 0 {
			t.Fatalf("failed=%d pending=%d", failed, pending)
		}
	}
	if h.calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2: a failure is remembered briefly", h.calls.Load())
	}
}

func TestLightRunsKeepsLoadingAfterTheRequestEnds(t *testing.T) {
	t.Parallel()
	h := &loaderHub{release: make(chan struct{}), status: model.StatusCompleted}
	s := lightHandlers(h, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, pending := s.lightRuns(ctx, lightRefs(2)); pending != 2 {
		t.Fatalf("pending = %d, want 2", pending)
	}
	close(h.release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if views, _, pending := s.lightRuns(context.Background(), lightRefs(2)); len(views) == 2 && pending == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("background loads were dropped with the request")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLightRunsBoundsConcurrentSourceReads(t *testing.T) {
	t.Parallel()
	var cur, peak atomic.Int32
	h := &concurrencyHub{cur: &cur, peak: &peak}
	s := New(Config{Hub: h, Now: time.Now})
	s.lightWait = 5 * time.Second
	if views, _, _ := s.lightRuns(context.Background(), lightRefs(20)); len(views) != 20 {
		t.Fatalf("views = %d", len(views))
	}
	if peak.Load() > loaderWorkers {
		t.Fatalf("peak concurrent reads = %d, cap %d", peak.Load(), loaderWorkers)
	}
}

type concurrencyHub struct {
	loaderHub
	cur, peak *atomic.Int32
}

func (h *concurrencyHub) RunJobs(_ context.Context, repo string, id int64, attempt int) (model.Run, error) {
	n := h.cur.Add(1)
	for {
		p := h.peak.Load()
		if n <= p || h.peak.CompareAndSwap(p, n) {
			break
		}
	}
	time.Sleep(5 * time.Millisecond)
	h.cur.Add(-1)
	return model.Run{RunRef: model.RunRef{Repo: repo, ID: id, Attempt: attempt}, Status: model.StatusCompleted}, nil
}

func TestLightRunsCountsARateLimitedReadAsPendingAndRetriesIt(t *testing.T) {
	t.Parallel()
	h := &loaderHub{err: &github.RateLimitError{Reset: time.Now().Add(time.Hour)}}
	s := lightHandlers(h, time.Second)
	if _, failed, pending := s.lightRuns(context.Background(), lightRefs(2)); failed != 0 || pending != 2 {
		t.Fatalf("failed=%d pending=%d, want 0 2", failed, pending)
	}
	h.err = nil
	h.status = model.StatusCompleted
	if views, failed, pending := s.lightRuns(context.Background(), lightRefs(2)); len(views) != 2 || failed != 0 || pending != 0 {
		t.Fatalf("after the limit lifted: views=%d failed=%d pending=%d", len(views), failed, pending)
	}
}

func TestALoaderWithinALimitAnswersMoreThanItKeeps(t *testing.T) {
	t.Parallel()
	var reads atomic.Int32
	l := newLoader(time.Now, func(_ context.Context, ref scanRef) (int, error) {
		reads.Add(1)
		return int(ref.rs.ID), nil
	}, func(int) time.Duration { return time.Hour }).within(9, func(v int) int { return v })
	for range 2 {
		if vals, failed, pending := l.gather(t.Context(), lightRefs(6), time.Minute); len(vals) != 6 || failed != 0 || pending != 0 {
			t.Fatalf("%v, %d failed, %d pending", vals, failed, pending)
		}
		l.mu.Lock()
		held := 0
		for _, e := range l.done {
			held += e.val
		}
		if held > 9 || held != l.held || len(l.done) != len(l.order) || len(l.inflight) != 0 {
			t.Errorf("%d kept, %d counted, %d values and %d keys", held, l.held, len(l.done), len(l.order))
		}
		l.mu.Unlock()
	}
	if n := reads.Load(); n <= 6 || n > 12 {
		t.Errorf("%d reads for two pages of six", n)
	}
}

func TestTheSizeOfAKeptPageGrowsWithItsText(t *testing.T) {
	t.Parallel()
	many := func(n int, name string) model.RunTests {
		return model.RunTests{Cases: slices.Repeat([]model.TestCase{{Suite: "shop", Name: name}}, n)}
	}
	if small, large := sizeOfRunTests(many(10, "a")), sizeOfRunTests(many(50_000, "adds the item to the cart")); small > 4<<10 || large < 8<<20 || large > keptBytes {
		t.Errorf("sizes are %d and %d bytes", small, large)
	}
	page := e2eOfRepo{tests: make([]model.E2ETestStat, 1000), errors: []model.E2EErrorStat{{Message: strings.Repeat("e", 1<<20)}}}
	if n := sizeOfRepoE2E(page); n < 1<<20+1000*sizeKeptRow {
		t.Errorf("a page of a repository is %d bytes", n)
	}
}
