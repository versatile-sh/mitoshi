package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type attemptSource struct {
	mu     sync.Mutex
	runs   map[watchKey]model.Run
	latest map[int64]int
	list   []model.Run
	asked  []string
	err    error
	gate   chan struct{}
	busy   int
	most   int
}

func newAttemptSource(runs ...model.Run) *attemptSource {
	s := &attemptSource{runs: map[watchKey]model.Run{}, latest: map[int64]int{}}
	for _, r := range runs {
		s.set(r)
	}
	return s
}

func (s *attemptSource) Provider() string { return "fake" }

func (s *attemptSource) ask(ctx context.Context, what string) error {
	s.mu.Lock()
	if github.Asked(ctx) {
		what += " for a person"
	}
	s.asked = append(s.asked, what)
	s.busy++
	s.most = max(s.most, s.busy)
	gate, err := s.gate, s.err
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.busy--; s.mu.Unlock() }()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func (s *attemptSource) ListRuns(ctx context.Context, _ string, _ model.ListOptions) ([]model.Run, error) {
	if err := s.ask(ctx, "list"); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.list), nil
}

func (s *attemptSource) GetRun(ctx context.Context, _ string, id int64, attempt int) (model.Run, error) {
	if err := s.ask(ctx, fmt.Sprintf("run %d/%d", id, attempt)); err != nil {
		return model.Run{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if attempt == 0 {
		attempt = s.latest[id]
	}
	r, ok := s.runs[watchKey{id, attempt}]
	if !ok {
		return model.Run{}, &github.APIError{Status: 404, Message: "Not Found"}
	}
	return r, nil
}

func (s *attemptSource) History(context.Context, model.Run, int) ([]model.Run, error) {
	return nil, nil
}

func (s *attemptSource) set(r model.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[watchKey{r.ID, r.Attempt}] = r
	s.latest[r.ID] = max(s.latest[r.ID], r.Attempt)
}

func (s *attemptSource) lists(runs ...model.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = runs
}

func (s *attemptSource) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *attemptSource) hold() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gate = make(chan struct{})
}

func (s *attemptSource) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gate != nil {
		close(s.gate)
		s.gate = nil
	}
}

func (s *attemptSource) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.asked
	s.asked = nil
	return out
}

func attemptOf(id int64, attempt int, status model.Status, updated time.Time) model.Run {
	r := mkRun(id, status, attempt)
	r.Attempt, r.UpdatedAt = attempt, updated
	if status == model.StatusCompleted {
		r.Conclusion, r.CompletedAt = model.ConclusionSuccess, &updated
	}
	return r
}

type finding struct {
	piece string
	found trail.Outcome
}

type behindPoller struct {
	*Poller
	src   *attemptSource
	clock *fakeClock
	told  chan finding
	stop  func()
}

func newBehindPoller(t *testing.T, src *attemptSource, clock *fakeClock, cache model.Cache, tweak ...func(*Options)) behindPoller {
	t.Helper()
	return newBehindPollerWith(t, fakeViewer{}, src, clock, cache, tweak...)
}

func newBehindPollerWith(t *testing.T, v viewer, src *attemptSource, clock *fakeClock, cache model.Cache, tweak ...func(*Options)) behindPoller {
	t.Helper()
	b := behindPoller{src: src, clock: clock, told: make(chan finding, 256)}
	opt := Options{Repos: []string{repo}, Source: src, Cache: cache, OnDemand: func(string) bool { return true }, OnChecked: func(_ context.Context, _, piece string, found trail.Outcome) {
		if !strings.Contains(piece, "-ends|") && !strings.Contains(piece, "-moves|") {
			b.told <- finding{piece, found}
		}
	}}
	for _, f := range tweak {
		f(&opt)
	}
	b.Poller = New(opt)
	b.v, b.now, b.patience = v, clock.Now, 20*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = b.Run(ctx); close(done) }()
	waitCond(t, func() bool { return b.life() != nil })
	b.stop = sync.OnceFunc(func() { cancel(); src.release(); <-done })
	t.Cleanup(b.stop)
	return b
}

func (b behindPoller) next(t *testing.T) finding {
	t.Helper()
	select {
	case f := <-b.told:
		return f
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was told")
		return finding{}
	}
}

func (b behindPoller) view(t *testing.T, id int64, attempt int) model.Run {
	t.Helper()
	ctx, cancel := context.WithTimeout(github.WithStale(context.Background()), 10*time.Second)
	defer cancel()
	v, err := b.View(ctx, repo, id, attempt)
	if err != nil {
		t.Fatal(err)
	}
	return v.Run
}

func TestAViewReadBeforeIsAnsweredAtOnceAndLookedAtBehindTheAnswer(t *testing.T) {
	t.Parallel()
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart %v", restart), func(t *testing.T) {
			t.Parallel()
			clock, cache := newFakeClock(), &memCache{}
			src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
			b := newBehindPoller(t, src, clock, cache)
			if got := b.view(t, 7, 1); got.Status != model.StatusInProgress {
				t.Fatalf("first view = %+v", got)
			}
			if restart {
				b.stop()
				b = newBehindPoller(t, src, clock, cache)
			}
			clock.Advance(time.Hour)
			src.set(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-30*time.Minute)))
			src.take()
			src.hold()
			for range 20 {
				if got := b.view(t, 7, 1); got.Status != model.StatusInProgress {
					t.Fatalf("view while GitHub is asked = %+v", got)
				}
			}
			src.release()
			if got, want := b.next(t), (finding{"view|o/r#7#1", trail.Changed}); got != want {
				t.Fatalf("told %+v, want %+v", got, want)
			}
			if asked := src.take(); !slices.Equal(asked, []string{"run 7/1"}) {
				t.Fatalf("asked %v for 20 openings, want one question", asked)
			}
			if got := b.view(t, 7, 1); got.Status != model.StatusCompleted {
				t.Fatalf("view after the look = %+v", got)
			}
		})
	}
}

func TestAFinishedAttemptIsReadOnceForever(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)))
	b := newBehindPoller(t, src, clock, cache)
	b.view(t, 7, 1)
	if asked := src.take(); !slices.Equal(asked, []string{"run 7/1"}) {
		t.Fatalf("the first view asked %v", asked)
	}
	for range 3 {
		clock.Advance(24 * time.Hour)
		b.view(t, 7, 1)
	}
	b.stop()
	b = newBehindPoller(t, src, clock, cache)
	b.view(t, 7, 1)
	if asked := src.take(); len(asked) != 0 || len(b.told) != 0 {
		t.Fatalf("a finished attempt was asked for again: %v", asked)
	}
}

func TestARunThatWaitsForAnApprovalIsLookedAtAgain(t *testing.T) {
	t.Parallel()
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart %v", restart), func(t *testing.T) {
			t.Parallel()
			clock, cache := newFakeClock(), &memCache{}
			waits := attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour))
			waits.Conclusion, waits.Jobs = model.ConclusionActionRequired, nil
			src := newAttemptSource(waits)
			b := newBehindPoller(t, src, clock, cache)
			if got := b.view(t, 7, 1); got.Conclusion != model.ConclusionActionRequired {
				t.Fatalf("first view = %+v", got)
			}
			if _, ok := b.finishedView(repo, watchKey{7, 1}); ok {
				t.Error("the store has it as a finished run")
			}
			if restart {
				b.stop()
				b = newBehindPoller(t, src, clock, cache)
				src.take()
				if got := b.view(t, 7, 1); got.Conclusion != model.ConclusionActionRequired || len(src.take()) != 0 {
					t.Fatalf("after a restart the page waited for GitHub, or shows %+v", got)
				}
			}
			clock.Advance(time.Hour)
			src.set(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
			b.view(t, 7, 1)
			if got, want := b.next(t), (finding{"view|o/r#7#1", trail.Changed}); got != want {
				t.Fatalf("told %+v after the approval, want %+v", got, want)
			}
			if got := b.view(t, 7, 1); got.Status != model.StatusInProgress || len(got.Jobs) == 0 {
				t.Fatalf("after the approval the page shows %s %s with %d jobs", got.Status, got.Conclusion, len(got.Jobs))
			}
		})
	}
}

func TestTheJobsOfARunThatWaitsForAnApprovalAreCountedAgainOnlyOnceItGoesOn(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	run := attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour))
	run.Conclusion, run.Jobs = model.ConclusionActionRequired, nil
	src := newAttemptSource(run)
	src.lists(run)
	started := func() *Poller {
		p := New(Options{Repos: []string{repo}, Source: src, Cache: cache})
		p.v, p.now = fakeViewer{}, clock.Now
		p.warm(p.repo(repo))
		return p
	}
	listed := func(p *Poller, want ...string) {
		t.Helper()
		clock.Advance(time.Hour)
		p.refreshList(t.Context(), p.repo(repo), func() {})
		if asked := src.take(); !slices.Equal(asked, want) {
			t.Fatalf("asked %v, want %v", asked, want)
		}
	}
	p := started()
	listed(p, "list", "run 7/1")
	listed(p, "list")
	p = started()
	listed(p, "list")
	goesOn := attemptOf(7, 1, model.StatusInProgress, clock.Now())
	src.set(goesOn)
	goesOn.Jobs = nil
	src.lists(goesOn)
	listed(p, "list", "run 7/1")
}

func TestAnOpenPageOfARunThatWaitsForAnApprovalDoesNotHurryThePoller(t *testing.T) {
	t.Parallel()
	for conclusion, hurry := range map[model.Conclusion]bool{model.ConclusionActionRequired: false, "": true} {
		clock := newFakeClock()
		run := attemptOf(7, 1, model.StatusInProgress, clock.Now())
		if conclusion != "" {
			run.Status, run.Conclusion = model.StatusCompleted, conclusion
		}
		p := New(Options{Repos: []string{repo}, Source: newAttemptSource(run)})
		p.v, p.now = fakeViewer{}, clock.Now
		r := p.repo(repo)
		_, leave := p.Subscribe(repo, 7)
		defer leave()
		if _, err := p.View(t.Context(), repo, 7, 1); err != nil {
			t.Fatal(err)
		}
		active := p.cycle(t.Context(), r, modeFull)
		r.mu.Lock()
		live := r.viewedRunLiveLocked()
		r.mu.Unlock()
		if active != hurry || live != hurry {
			t.Errorf("conclusion %q: active %v, viewed live %v, want %v", conclusion, active, live, hurry)
		}
	}
}

func TestAStoredViewThatWaitsForAnApprovalIsNotTakenForAFinishedOne(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	waits := attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour))
	waits.Conclusion = model.ConclusionActionRequired
	older := New(Options{Repos: []string{repo}, Cache: cache})
	older.now = clock.Now
	older.storeView(repo, model.RunView{Run: waits})
	clock.Advance(time.Hour)
	src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
	b := newBehindPoller(t, src, clock, cache)
	b.view(t, 7, 1)
	if got, want := b.next(t), (finding{"view|o/r#7#1", trail.Changed}); got != want {
		t.Fatalf("told %+v, want %+v: an older version stored the view", got, want)
	}
}

func TestADiagnosisComesBackFromTheStoreUnlessItMissesAJob(t *testing.T) {
	t.Parallel()
	for _, partial := range []bool{false, true} {
		clock, cache := newFakeClock(), &memCache{}
		v := model.RunView{Run: attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour))}
		v.Diagnosis = &model.Diagnosis{Failures: []model.Failure{{JobID: 1, Test: "TestCheckout"}}, Partial: partial}
		New(Options{Repos: []string{repo}, Cache: cache}).storeView(repo, v)
		b := newBehindPoller(t, newAttemptSource(), clock, cache)
		held, _ := b.Held(repo, 7, 1)
		shown, err := b.View(github.WithStale(t.Context()), repo, 7, 1)
		if err != nil || held.Run.ID != 7 || shown.Run.ID != 7 {
			t.Fatalf("partial %v: held %+v, shown %+v, %v", partial, held.Run, shown.Run, err)
		}
		for _, d := range []*model.Diagnosis{held.Diagnosis, shown.Diagnosis} {
			if partial && d != nil || !partial && (d == nil || len(d.Failures) != 1 || d.Failures[0].Test != "TestCheckout") {
				t.Errorf("partial %v: the view came back with %+v", partial, d)
			}
		}
	}
}

type countedViewer struct {
	fakeViewer
	mu sync.Mutex
	n  int
}

func (c *countedViewer) View(ctx context.Context, run model.Run) (model.RunView, error) {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
	return c.fakeViewer.View(ctx, run)
}

func (c *countedViewer) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

func TestTheLatestAttemptIsLookedAtForANewOne(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)))
	b := newBehindPoller(t, src, clock, cache)
	viewer := &countedViewer{}
	b.v = viewer
	b.view(t, 7, 0)
	clock.Advance(time.Minute)
	src.take()
	if got := b.view(t, 7, 0); got.Attempt != 1 {
		t.Fatalf("view = %+v", got)
	}
	if got, want := b.next(t), (finding{"view|o/r#7#0", trail.Same}); got != want {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	if asked := src.take(); !slices.Equal(asked, []string{"run 7/0"}) || viewer.count() != 1 {
		t.Fatalf("asked %v and built the view %d times, want one question and no new view", asked, viewer.count())
	}
	b.stop()

	b = newBehindPoller(t, src, clock, cache)
	clock.Advance(time.Minute)
	src.set(attemptOf(7, 2, model.StatusInProgress, clock.Now()))
	src.hold()
	if got := b.view(t, 7, 0); got.Attempt != 1 {
		t.Fatalf("view after a restart = %+v", got)
	}
	src.release()
	if got, want := b.next(t), (finding{"view|o/r#7#0", trail.Changed}); got != want {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	if got := b.view(t, 7, 0); got.Attempt != 2 {
		t.Fatalf("view after the look = %+v, want the new attempt", got)
	}
}

func TestAnOlderAttemptIsNeverServedAsTheLatestOne(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	ended := clock.Now().Add(-time.Hour)
	src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, ended), attemptOf(7, 2, model.StatusCompleted, ended))
	src.lists(attemptOf(7, 2, model.StatusCompleted, ended))
	b := newBehindPoller(t, src, clock, &memCache{})
	b.view(t, 7, 1)
	b.Refresh(context.Background(), repo)
	if got := b.view(t, 7, 0); got.Attempt != 2 {
		t.Fatalf("the latest attempt = %d, want 2: the run list shows it", got.Attempt)
	}
	if got := b.view(t, 7, 1); got.Attempt != 1 {
		t.Fatalf("attempt 1 = %d", got.Attempt)
	}
}

func TestTheAttemptAtHandIsShownWhileANewerOneIsRead(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	ended := clock.Now().Add(-time.Hour)
	src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, ended))
	b := newBehindPoller(t, src, clock, cache)
	b.view(t, 7, 0)
	again := attemptOf(7, 2, model.StatusCompleted, ended)
	src.set(again)
	src.lists(again)
	b.Refresh(context.Background(), repo)
	b.next(t)
	b.stop()
	b = newBehindPoller(t, src, clock, cache)
	clock.Advance(time.Minute)
	src.hold()
	if got := b.view(t, 7, 0); got.Attempt != 1 {
		t.Fatalf("view = attempt %d, want the one at hand", got.Attempt)
	}
	src.release()
	if got, want := b.next(t), (finding{"view|o/r#7#0", trail.Changed}); got != want {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	if got := b.view(t, 7, 0); got.Attempt != 2 {
		t.Fatalf("view after the look = attempt %d, want 2", got.Attempt)
	}
}

func TestAFinishedAttemptIsNotLookedAtWhenTheLatestOneAnswersForIt(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)))
	b := newBehindPoller(t, src, clock, nil)
	b.view(t, 7, 0)
	src.take()
	clock.Advance(time.Hour)
	b.view(t, 7, 1)
	if asked := src.take(); len(asked) != 0 {
		t.Fatalf("asked %v for a finished attempt", asked)
	}
}

func TestAnOpenPageOfAStoredRunAsksForNothingAfterARestart(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	run := attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour))
	src := newAttemptSource(run)
	src.lists(run)
	b := newBehindPoller(t, src, clock, cache)
	b.Refresh(context.Background(), repo)
	b.view(t, 7, 1)
	b.stop()
	b = newBehindPoller(t, src, clock, cache)
	src.take()
	events, stop := b.Subscribe(repo, 7)
	defer stop()
	if e := next(t, events); e.Type != model.EventRunView || e.Run.Attempt != 1 {
		t.Fatalf("the first event = %+v, want the stored view", e)
	}
	b.view(t, 7, 1)
	r := b.repo(repo)
	waitCond(t, func() bool { return len(r.touch) == 0 })
	if asked := src.take(); len(asked) != 0 {
		t.Fatalf("asked %v for a page of what is stored", asked)
	}
}

func TestThePollersOfAProcessShareThePlacesForLooks(t *testing.T) {
	t.Parallel()
	const pollers = 3 * looksAtOnce
	clock, looks := newFakeClock(), NewLooks()
	run := attemptOf(1, 1, model.StatusCompleted, clock.Now())
	src := newAttemptSource(run)
	src.lists(run)
	all := make([]behindPoller, pollers)
	for i := range all {
		all[i] = newBehindPoller(t, src, clock, nil, func(o *Options) { o.Looks = looks })
		all[i].Refresh(context.Background(), repo)
		all[i].next(t)
	}
	clock.Advance(time.Hour)
	src.hold()
	src.mu.Lock()
	src.most = 0
	src.mu.Unlock()
	for _, b := range all {
		b.List(context.Background(), repo)
	}
	busy := func(n int) func() bool {
		return func() bool { src.mu.Lock(); defer src.mu.Unlock(); return src.busy == n }
	}
	waitCond(t, busy(looksAtOnce))
	var waiting *behindPoller
	for i := range all {
		r := all[i].repo(repo)
		r.mu.Lock()
		glance := r.glance
		r.mu.Unlock()
		if !glance {
			waiting = &all[i]
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); waiting.Refresh(context.Background(), repo) }()
	waitCond(t, busy(looksAtOnce+1))
	src.release()
	<-done
	for _, b := range all {
		if got := b.next(t); got.piece != "runs|o/r" || got.found != trail.Same {
			t.Fatalf("told %+v", got)
		}
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if src.most > looksAtOnce+1 {
		t.Fatalf("%d questions at once, want %d looks and the refresh of a person", src.most, looksAtOnce)
	}
}

func TestTheReaderOfAnAnswerIsToldWhatItsLooksFound(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	run := attemptOf(7, 1, model.StatusInProgress, clock.Now())
	src := newAttemptSource(run)
	src.lists(run)
	board := trail.New(clock.Now)
	b := newBehindPoller(t, src, clock, nil, func(o *Options) { o.OnChecked = board.Checked })
	b.Refresh(context.Background(), repo)
	b.view(t, 7, 1)
	read := clock.Now()
	clock.Advance(time.Hour)
	src.hold()
	answer := func(path string, read func(ctx context.Context)) (time.Time, int) {
		ctx, tr := board.Open(github.WithStale(context.Background()), "", path)
		defer tr.Close()
		read(ctx)
		return trail.Age(ctx)
	}
	view := func(ctx context.Context) { _, _ = b.View(ctx, repo, 7, 1) }
	list := func(ctx context.Context) { b.List(ctx, repo) }
	for path, from := range map[string]func(context.Context){"view": view, "list": list} {
		if at, checks := answer(path, from); !at.Equal(read) || checks != 1 {
			t.Errorf("%s: at %v, %d checks; want %v and one check", path, at, checks, read)
		}
	}
	sub := board.Subscribe("")
	defer sub.Close()
	run.Jobs = []model.Job{{ID: 1, Name: "j", Status: model.StatusInProgress, Steps: []model.Step{{Number: 1, Name: "build", Status: model.StatusInProgress}}}}
	src.set(run)
	src.release()
	got := map[string]bool{}
	for len(got) < 2 {
		select {
		case <-sub.Ready():
			for _, e := range sub.Take() {
				got[e.Path] = e.Changed
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("told %v, want both answers", got)
		}
	}
	if !got["view"] || got["list"] {
		t.Fatalf("changed = %v, want the view and not the list", got)
	}
	src.set(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Minute*2)))
	clock.Advance(time.Hour)
	waitCond(t, func() bool { return b.view(t, 7, 1).Status == model.StatusCompleted })
	if at, checks := answer("view", view); !at.IsZero() || checks != 0 {
		t.Fatalf("a finished attempt: at %v, %d checks; want neither", at, checks)
	}
}

func TestLooksAreFewAndNeverPileUp(t *testing.T) {
	t.Parallel()
	const runs = 200
	clock := newFakeClock()
	src := newAttemptSource()
	for id := range int64(runs) {
		src.set(attemptOf(id+1, 1, model.StatusInProgress, clock.Now()))
	}
	b := newBehindPoller(t, src, clock, nil)
	for id := range int64(runs) {
		b.view(t, id+1, 1)
	}
	clock.Advance(time.Minute)
	src.take()
	src.hold()
	src.mu.Lock()
	src.most = 0
	src.mu.Unlock()
	for range 3 {
		for id := range int64(runs) {
			b.view(t, id+1, 1)
		}
	}
	b.lookMu.Lock()
	waiting := len(b.behind.waiting) + len(b.soon.waiting)
	b.lookMu.Unlock()
	if waiting > looksWaiting {
		t.Fatalf("%d looks wait, want at most %d", waiting, looksWaiting)
	}
	waitCond(t, func() bool { src.mu.Lock(); defer src.mu.Unlock(); return src.busy == looksAtOnce })
	src.release()
	for range waiting {
		b.next(t)
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if src.most > looksAtOnce || len(src.asked) > looksWaiting+looksAtOnce {
		t.Fatalf("%d questions, %d at once; want at most %d and %d", len(src.asked), src.most, looksWaiting+looksAtOnce, looksAtOnce)
	}
}

func TestNothingIsLookedAtWithoutBudgetOrAfterTheEnd(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
	var mu sync.Mutex
	pace := github.Pace{Stretch: 1}
	set := func(p github.Pace) { mu.Lock(); defer mu.Unlock(); pace = p }
	b := newBehindPoller(t, src, clock, nil, func(o *Options) {
		o.Budget = pacerFunc(func() github.Pace { mu.Lock(); defer mu.Unlock(); return pace })
	})
	b.view(t, 7, 1)
	src.take()
	step := func(what string, want int) {
		t.Helper()
		if got := b.view(t, 7, 1); got.Status != model.StatusInProgress {
			t.Fatalf("%s: view = %+v", what, got)
		}
		for range want {
			b.next(t)
		}
		if asked := src.take(); len(asked) != want {
			t.Fatalf("%s: asked %v, want %d questions", what, asked, want)
		}
	}
	step("within the gap", 0)
	clock.Advance(time.Hour)
	set(github.Pace{Stretch: 1, Paused: true})
	step("while the budget is paused", 0)
	set(github.Pace{Stretch: 1})
	step("with budget", 1)
	clock.Advance(defaultMinGap * 3)
	set(github.Pace{Stretch: 4})
	step("three gaps later with most of the budget spent", 0)
	set(github.Pace{Stretch: 1})
	b.stop()
	clock.Advance(time.Hour)
	step("after the end of the poller", 0)
}

func TestAViewThatGoesOnIsTakenFromTheStoreOnlyWhenItCanBeLookedAt(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
	b := newBehindPoller(t, src, clock, cache)
	b.view(t, 7, 1)
	b.stop()
	src.set(attemptOf(7, 1, model.StatusCompleted, clock.Now()))
	idle := New(Options{Repos: []string{repo}, Source: src, Cache: cache})
	idle.v, idle.now = fakeViewer{}, clock.Now
	v, err := idle.View(github.WithStale(context.Background()), repo, 7, 1)
	if err != nil || v.Run.Status != model.StatusCompleted {
		t.Fatalf("view of a poller that does not run = %+v, %v; want what GitHub says", v.Run, err)
	}
	if _, held := idle.Held(repo, 7, 1); !held {
		t.Fatal("the finished view is not held")
	}
}

func TestAReaderWhoTakesNoOldAnswerIsNotGivenAStoredViewThatMayHaveChanged(t *testing.T) {
	t.Parallel()
	for _, pageFirst := range []bool{false, true} {
		clock, cache := newFakeClock(), &memCache{}
		long := clock.Now().Add(-time.Hour)
		src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()), attemptOf(8, 1, model.StatusCompleted, long))
		b := newBehindPoller(t, src, clock, cache)
		b.view(t, 7, 1)
		b.view(t, 8, 0)
		b.stop()
		src.set(attemptOf(7, 1, model.StatusCompleted, clock.Now()))
		src.set(attemptOf(8, 2, model.StatusInProgress, clock.Now()))
		clock.Advance(time.Minute)

		b = newBehindPoller(t, src, clock, cache)
		if pageFirst {
			src.hold()
			if run, latest := b.view(t, 7, 1), b.view(t, 8, 0); run.Status != model.StatusInProgress || latest.Attempt != 1 {
				t.Fatalf("a page got %+v and %+v, want what the store has", run, latest)
			}
		}
		r := b.repo(repo)
		for _, k := range []watchKey{{7, 1}, {8, 0}} {
			if v, held := b.heldView(r, b.viewWatch(r, k.id, k.attempt), k.attempt, false); held {
				t.Errorf("page first %v: %+v answers without a question", pageFirst, v.Run)
			}
		}
		if _, held := b.heldView(r, b.viewWatch(r, 8, 1), 1, false); !held {
			t.Errorf("page first %v: a finished attempt has to be answered from the store", pageFirst)
		}
		src.release()
		for k, status := range map[watchKey]model.Status{{7, 1}: model.StatusCompleted, {8, 0}: model.StatusInProgress} {
			v, err := b.View(context.Background(), repo, k.id, k.attempt)
			if err != nil || v.Run.Status != status {
				t.Errorf("page first %v: run %d = %+v, %v; want it %s", pageFirst, k.id, v.Run, err, status)
			}
		}
	}
}

func TestARefreshOfAnAttemptNeverAnswersWithANewerOne(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	src := newAttemptSource(attemptOf(7, 1, model.StatusInProgress, clock.Now()))
	b := newBehindPoller(t, src, clock, nil)
	b.view(t, 7, 0)
	src.set(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)))
	src.set(attemptOf(7, 2, model.StatusInProgress, clock.Now()))
	v, err := b.RefreshRun(context.Background(), repo, 7, 1)
	if err != nil || v.Run.Attempt != 1 || v.Run.Status != model.StatusCompleted {
		t.Fatalf("refresh of attempt 1 = %+v, %v", v.Run, err)
	}
	if got := b.view(t, 7, 0); got.Attempt != 2 {
		t.Fatalf("latest attempt = %+v", got)
	}
}

func TestAPersonWhoRefreshesARunWaitsForGitHubAndOnlyForThatRun(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	src := newAttemptSource(attemptOf(7, 1, model.StatusCompleted, clock.Now().Add(-time.Hour)), attemptOf(8, 1, model.StatusInProgress, clock.Now()))
	b := newBehindPoller(t, src, clock, nil)
	b.view(t, 7, 1)
	b.view(t, 8, 1)
	src.take()
	refresh := func() (model.Run, error) {
		v, err := b.RefreshRun(github.WithAsk(context.Background()), repo, 8, 1)
		return v.Run, err
	}
	src.set(attemptOf(8, 1, model.StatusCompleted, clock.Now().Add(-2*settledAfter)))
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if got, err := refresh(); err != nil || got.Status != model.StatusCompleted {
				t.Errorf("refresh = %+v, %v", got, err)
			}
		})
	}
	wg.Wait()
	if asked := src.take(); !slices.Equal(asked, []string{"run 8/1 for a person"}) {
		t.Fatalf("ten clicks at once asked %v, want one question about that run", asked)
	}
	clock.Advance(defaultMinGap)
	if _, err := refresh(); err != nil {
		t.Fatal(err)
	}
	if asked := src.take(); len(asked) != 1 {
		t.Fatalf("a later click asked %v, want one question", asked)
	}
	clock.Advance(defaultMinGap)
	src.fail(errors.New("no network"))
	if got, err := refresh(); err != nil || got.ID != 8 {
		t.Fatalf("a refresh without a network = %+v, %v; want what is held", got, err)
	}
	if _, err := b.RefreshRun(context.Background(), repo, 9, 1); err == nil {
		t.Fatal("a run that was never read must report the failure")
	}
}

func TestTheRunsAreLookedAtBehindTheListOnDemand(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	one, two := attemptOf(1, 1, model.StatusCompleted, clock.Now()), attemptOf(2, 1, model.StatusCompleted, clock.Now())
	src := newAttemptSource(one, two)
	src.lists(withoutJobs(one))
	b := newBehindPoller(t, src, clock, cache)
	b.Refresh(context.Background(), repo)
	b.stop()
	b = newBehindPoller(t, src, clock, cache)
	src.take()
	open := func(ctx context.Context, want int) {
		t.Helper()
		if rows := b.List(ctx, repo); len(rows) != want {
			t.Fatalf("%d runs, want %d", len(rows), want)
		}
	}
	list := finding{piece: "runs|o/r"}
	open(context.Background(), 1)
	if asked := src.take(); len(asked) != 0 {
		t.Fatalf("a list of a moment ago was asked for again: %v", asked)
	}
	clock.Advance(time.Hour)
	open(github.WithHeld(context.Background()), 1)
	src.lists(withoutJobs(two), withoutJobs(one))
	src.hold()
	for range 20 {
		open(context.Background(), 1)
	}
	src.release()
	list.found = trail.Changed
	if got := b.next(t); got != list {
		t.Fatalf("told %+v, want %+v", got, list)
	}
	if asked := src.take(); !slices.Equal(asked, []string{"list"}) {
		t.Fatalf("asked %v for 20 openings, want one list and no jobs", asked)
	}
	open(context.Background(), 2)

	clock.Advance(time.Hour)
	_, stop := b.Subscribe(repo, 0)
	defer stop()
	open(context.Background(), 2)
	b.next(t)
	if asked := src.take(); !slices.Equal(asked, []string{"list", "run 2/1"}) {
		t.Fatalf("asked %v with the list on screen, want the jobs of the new run too", asked)
	}

	clock.Advance(time.Hour)
	src.fail(errors.New("no network"))
	open(context.Background(), 2)
	list.found = trail.Failed
	if got := b.next(t); got != list {
		t.Fatalf("told %+v, want %+v", got, list)
	}
}

func TestThePageThatSaysHowOldTheRunsAreHearsOfEveryLook(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	run := withoutJobs(attemptOf(1, 1, model.StatusCompleted, clock.Now()))
	src := newAttemptSource(run)
	src.lists(run)
	board := trail.New(clock.Now)
	b := newBehindPoller(t, src, clock, nil, func(o *Options) { o.OnChecked = board.Checked })
	b.Refresh(context.Background(), repo)
	sub := board.Subscribe("")
	defer sub.Close()
	age := func() time.Time {
		ctx, tr := board.Open(github.WithStale(context.Background()), "", "sync")
		defer tr.Close()
		st, ok := b.SyncFor(ctx, repo)
		if !ok || st.SyncedAt == nil {
			t.Fatalf("no age of the runs: %+v", st)
		}
		return *st.SyncedAt
	}
	before := age()
	clock.Advance(time.Hour)
	b.List(context.Background(), repo)
	select {
	case <-sub.Ready():
	case <-time.After(10 * time.Second):
		t.Fatal("the page was not told that the runs were looked at")
	}
	if got := sub.Take(); len(got) != 1 || !got[0].Changed {
		t.Fatalf("told %+v, want to read again though no run is new", got)
	}
	if after := age(); after.Sub(before) != time.Hour {
		t.Fatalf("the runs are %v newer, want an hour", after.Sub(before))
	}
}

func TestARefreshDuringALookAsksForThePerson(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	run := attemptOf(1, 1, model.StatusCompleted, clock.Now())
	src := newAttemptSource(run)
	src.lists(run)
	b := newBehindPoller(t, src, clock, nil)
	b.Refresh(context.Background(), repo)
	b.next(t)
	clock.Advance(time.Hour)
	src.take()
	src.hold()
	b.List(context.Background(), repo)
	waitCond(t, func() bool { src.mu.Lock(); defer src.mu.Unlock(); return src.busy == 1 })
	done := make(chan struct{})
	go func() { defer close(done); b.Refresh(context.Background(), repo) }()
	r := b.repo(repo)
	waitCond(t, func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.force })
	src.release()
	<-done
	if asked := src.take(); !slices.Equal(asked, []string{"list", "list for a person"}) {
		t.Fatalf("asked %v, want the look and then the question of the person", asked)
	}
}

func TestAPollerWithATimerDoesNotLookAtItsList(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	run := attemptOf(1, 1, model.StatusCompleted, clock.Now())
	src := newAttemptSource(run)
	src.lists(run)
	b := newBehindPoller(t, src, clock, nil, func(o *Options) { o.OnDemand, o.Slow = nil, time.Hour })
	waitCond(t, func() bool { return len(b.Runs(repo)) == 1 })
	src.take()
	clock.Advance(time.Hour)
	b.List(context.Background(), repo)
	if asked := src.take(); len(asked) != 0 {
		t.Fatalf("asked %v, want nothing beside the timer", asked)
	}
}

type slowViews struct {
	memCache
	asked, answer chan struct{}
}

func (c *slowViews) GetCache(ctx context.Context, kind, key string) (model.CacheEntry, bool, error) {
	if kind == kindView {
		close(c.asked)
		<-c.answer
	}
	return c.memCache.GetCache(ctx, kind, key)
}

func TestAReaderHearsOfTheRunBeforeItHearsOfItsEnd(t *testing.T) {
	t.Parallel()
	done := mkRun(5, model.StatusCompleted, 1)
	cache := &slowViews{asked: make(chan struct{}), answer: make(chan struct{})}
	raw, err := json.Marshal([]model.RunSummary{fakeViewer{}.Summary(done)})
	if err != nil {
		t.Fatal(err)
	}
	_ = cache.PutCache(t.Context(), kindRuns, repo, model.CacheEntry{Body: raw})
	src := newFakeSource()
	src.setRun(done)
	p := New(Options{Repos: []string{repo}, Source: src, Cache: cache})
	p.v = fakeViewer{}
	subscribed := make(chan (<-chan model.Event))
	go func() {
		ch, cancel := p.Subscribe(repo, 5)
		t.Cleanup(cancel)
		subscribed <- ch
	}()
	<-cache.asked
	r := p.repo(repo)
	r.mu.Lock()
	w := r.watches[watchKey{id: 5}]
	r.mu.Unlock()
	if err := p.refreshWatch(t.Context(), r, w, modeFull); err != nil {
		t.Fatal(err)
	}
	close(cache.answer)
	ch := <-subscribed
	if first, then := next(t, ch).Type, next(t, ch).Type; first != model.EventRunView || then != model.EventRunCompleted {
		t.Errorf("events = %s, %s", first, then)
	}
	quiet(t, ch, 20*time.Millisecond)
}
