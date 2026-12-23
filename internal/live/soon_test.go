package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const tookS = 1120

type timedViewer struct {
	fakeViewer
	gate chan struct{}
}

func (v timedViewer) Summary(run model.Run) model.RunSummary {
	s := v.fakeViewer.Summary(run)
	s.JobsDone = jobsAt(run, func(j model.Job) bool { return !goes(j) })
	if run.CompletedAt != nil {
		s.DurationS = run.CompletedAt.Sub(run.CreatedAt).Seconds()
	}
	return s
}

func (v timedViewer) View(ctx context.Context, run model.Run) (model.RunView, error) {
	if v.gate != nil && run.Over() {
		select {
		case <-v.gate:
		case <-ctx.Done():
			return model.RunView{}, ctx.Err()
		}
	}
	return v.fakeViewer.View(ctx, run)
}

func goingOn(began time.Time) model.Run {
	started := began.Add(10 * time.Second)
	ended := began.Add(5 * time.Minute)
	r := attemptOf(7, 1, model.StatusInProgress, began.Add(12*time.Minute))
	r.CreatedAt = began
	r.Jobs = []model.Job{
		{ID: 1, Name: "lint", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: began, StartedAt: &started, CompletedAt: &ended},
		{ID: 2, Name: "test", Status: model.StatusInProgress, CreatedAt: began, StartedAt: &started, Steps: []model.Step{{Number: 1, Name: "set up", Status: model.StatusCompleted}, {Number: 2, Name: "run", Status: model.StatusInProgress}}},
		{ID: 3, Name: "deploy", Status: model.StatusQueued, CreatedAt: began},
	}
	return r
}

func pastItsEnd(run model.Run) model.Run {
	end := run.CreatedAt.Add(tookS * time.Second)
	run.Status, run.Conclusion, run.UpdatedAt, run.CompletedAt = model.StatusCompleted, model.ConclusionSuccess, end, &end
	run.Jobs = slices.Clone(run.Jobs)
	for i := range run.Jobs {
		run.Jobs[i].Status, run.Jobs[i].Conclusion, run.Jobs[i].StartedAt, run.Jobs[i].CompletedAt = model.StatusCompleted, model.ConclusionSuccess, &run.CreatedAt, &end
	}
	return run
}

func listed(run model.Run) model.Run {
	run.Jobs = nil
	return run
}

func twoHoursLater(t *testing.T, known bool, tweak ...func(*Options)) (behindPoller, model.Run) {
	t.Helper()
	return twoHoursLaterWith(t, timedViewer{}, known, tweak...)
}

func twoHoursLaterWith(t *testing.T, v viewer, known bool, tweak ...func(*Options)) (behindPoller, model.Run) {
	t.Helper()
	clock, cache := newFakeClock(), &memCache{}
	run := goingOn(clock.Now().Add(-12 * time.Minute))
	src := newAttemptSource(run)
	src.lists(listed(run))
	b := newBehindPollerWith(t, v, src, clock, cache, tweak...)
	b.view(t, 7, 1)
	b.stop()
	clock.Advance(2 * time.Hour)
	src.set(pastItsEnd(run))
	if known {
		src.lists(listed(pastItsEnd(run)))
	}
	b = newBehindPollerWith(t, v, src, clock, cache, tweak...)
	b.patience = 20 * time.Second
	if known {
		b.Refresh(context.Background(), repo)
		waitCond(t, func() bool { rows := b.Runs(repo); return len(rows) == 1 && rows[0].Status == model.StatusCompleted })
		if got := b.next(t); got.piece != listPiece(repo) {
			t.Fatalf("the list was read and %+v was told", got)
		}
	}
	src.take()
	return b, run
}

func jobsAt(run model.Run, is func(model.Job) bool) int {
	n := 0
	for _, j := range run.Jobs {
		if is(j) {
			n++
		}
	}
	return n
}

func goes(j model.Job) bool { return j.Status != model.StatusCompleted }

func TestARunThatWentOnWhenItWasReadIsAskedForBeforeItIsShown(t *testing.T) {
	t.Parallel()
	for _, known := range []bool{false, true} {
		for _, attempt := range []int{0, 1} {
			t.Run(fmt.Sprintf("the list knows its end %v, attempt %d", known, attempt), func(t *testing.T) {
				t.Parallel()
				b, _ := twoHoursLater(t, known)
				got := b.view(t, 7, attempt)
				if got.Status != model.StatusCompleted || jobsAt(got, goes) != 0 || got.Jobs[1].Conclusion != model.ConclusionSuccess {
					t.Fatalf("the first answer after two hours = %+v, want what GitHub says", got)
				}
				if known || attempt == 1 {
					b.next(t)
				}
				for range 5 {
					b.view(t, 7, attempt)
				}
				if asked := b.src.take(); !slices.Equal(asked, []string{fmt.Sprintf("run 7/%d", attempt)}) {
					t.Fatalf("asked %v, want one question for the run and none once it ended", asked)
				}
			})
		}
	}
}

func TestARunIsNeverShownAsGoingOnOnceItsEndIsKnown(t *testing.T) {
	t.Parallel()
	for name, trouble := range map[string]func(src *attemptSource, paused *atomic.Bool){
		"GitHub does not answer": func(src *attemptSource, _ *atomic.Bool) { src.hold() },
		"GitHub refuses":         func(src *attemptSource, _ *atomic.Bool) { src.fail(errors.New("no route to host")) },
		"the budget is spent":    func(_ *attemptSource, paused *atomic.Bool) { paused.Store(true) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var paused atomic.Bool
			b, run := twoHoursLater(t, true, func(o *Options) {
				o.Budget = pacerFunc(func() github.Pace { return github.Pace{Stretch: 1, Paused: paused.Load()} })
			})
			trouble(b.src, &paused)
			b.patience = 50 * time.Millisecond
			v, err := b.View(github.WithStale(context.Background()), repo, 7, 1)
			if err != nil {
				t.Fatal(err)
			}
			got := v.Run
			if got.Status != model.StatusCompleted || got.Conclusion != model.ConclusionSuccess || !got.CompletedAt.Equal(run.CreatedAt.Add(tookS*time.Second)) || v.ElapsedS != tookS {
				t.Errorf("the run = %s %s until %v after %.0f s, want the end the list tells", got.Status, got.Conclusion, got.CompletedAt, v.ElapsedS)
			}
			if jobsAt(got, goes) != 0 || len(v.Jobs) != 3 {
				t.Errorf("jobs = %+v, want none that goes on", got.Jobs)
			}
			if j := got.Jobs[0]; j.Conclusion != model.ConclusionSuccess || j.StartedAt == nil {
				t.Errorf("a job that had ended = %+v, want it as it was read", j)
			}
			if j := v.Jobs[1]; j.Conclusion != "" || j.StartedAt != nil || j.DurationS != 0 || len(j.Steps) != 1 {
				t.Errorf("a job whose end nobody read = %+v, want neither a result nor a time", j)
			}
			events, stop := b.Subscribe(repo, 7)
			defer stop()
			if e := next(t, events); e.Data.(model.RunView).Run.Status != model.StatusCompleted {
				t.Errorf("the live stream begins with %+v", e.Data.(model.RunView).Run)
			}
		})
	}
}

func TestAnAnswerComesInTimeAndTheLookGoesOnBehindIt(t *testing.T) {
	t.Parallel()
	b, _ := twoHoursLater(t, false)
	b.src.hold()
	b.patience = 50 * time.Millisecond
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if got := b.view(t, 7, 1); got.Status != model.StatusInProgress {
				t.Errorf("without an answer of GitHub = %+v, want what was read before", got)
			}
		})
	}
	wg.Wait()
	b.patience = time.Hour
	if got := b.view(t, 7, 1); got.Status != model.StatusInProgress {
		t.Errorf("a page that opens later = %+v, want no second wait for the same question", got)
	}
	b.src.release()
	if got, want := b.next(t), (finding{"view|o/r#7#1", trail.Changed}); got != want {
		t.Fatalf("told %+v, want %+v", got, want)
	}
	if asked := b.src.take(); !slices.Equal(asked, []string{"run 7/1"}) {
		t.Fatalf("asked %v for 21 pages, want one question", asked)
	}
}

func TestARunReadAMomentAgoIsShownAtOnce(t *testing.T) {
	t.Parallel()
	clock := newFakeClock()
	run := goingOn(clock.Now())
	src := newAttemptSource(run)
	b := newBehindPoller(t, src, clock, nil)
	b.view(t, 7, 1)
	b.patience = time.Hour
	src.hold()
	src.take()
	clock.Advance(goesOnFor - time.Second)
	if got := b.view(t, 7, 1); got.Status != model.StatusInProgress {
		t.Fatalf("view = %+v", got)
	}
	src.release()
	b.next(t)
	if asked := src.take(); len(asked) != 1 {
		t.Fatalf("asked %v behind the answer, want one question", asked)
	}
}

func TestAPageThatWasToldOfAChangeWaitsOnlyForAnEndItKnows(t *testing.T) {
	t.Parallel()
	for _, known := range []bool{false, true} {
		b, _ := twoHoursLater(t, known)
		want, questions := model.StatusInProgress, 0
		if known {
			want, questions = model.StatusCompleted, 1
		}
		v, err := b.View(github.WithHeld(context.Background()), repo, 7, 1)
		if err != nil || v.Run.Status != want {
			t.Errorf("the list knows its end %v: %s, %v; want %s", known, v.Run.Status, err, want)
		}
		if known {
			b.next(t)
		}
		if asked := b.src.take(); len(asked) != questions {
			t.Errorf("the list knows its end %v: asked %v, want %d questions", known, asked, questions)
		}
	}
}

func TestTheListSaysOfARunWhatItsPageRead(t *testing.T) {
	t.Parallel()
	clock, cache := newFakeClock(), &memCache{}
	run := goingOn(clock.Now().Add(-12 * time.Minute))
	src := newAttemptSource(run)
	src.lists(listed(run))
	b := newBehindPollerWith(t, timedViewer{}, src, clock, cache)
	b.view(t, 7, 1)
	b.Refresh(context.Background(), repo)
	row := func() model.RunSummary {
		t.Helper()
		rows := b.Runs(repo)
		if len(rows) != 1 {
			t.Fatalf("rows = %+v", rows)
		}
		return rows[0]
	}
	read := func(attempt int) {
		t.Helper()
		clock.Advance(time.Minute)
		if _, err := b.RefreshRun(context.Background(), repo, 7, attempt); err != nil {
			t.Fatal(err)
		}
	}
	if got := row(); got.Status != model.StatusInProgress {
		t.Fatalf("the list begins with %+v", got)
	}
	events, stop := b.Subscribe(repo, 0)
	defer stop()
	next(t, events)

	src.set(pastItsEnd(run))
	read(1)
	if got := row(); got.Status != model.StatusCompleted || got.Conclusion != model.ConclusionSuccess || got.DurationS != tookS || got.JobsDone != 3 {
		t.Errorf("after its page read the end the list says %+v", got)
	}
	if e := next(t, events); e.Type != model.EventRuns || e.Data.([]model.RunSummary)[0].Status != model.StatusCompleted {
		t.Errorf("the open list is sent %s %+v, want the end of the run", e.Type, e.Data)
	}
	var kept []model.RunSummary
	if !b.load(kindRuns, repo, &kept) || len(kept) != 1 || kept[0].Status != model.StatusCompleted {
		t.Errorf("the store holds %+v, want the end of the run", kept)
	}

	src.set(run)
	read(1)
	if got := row(); got.Status != model.StatusCompleted {
		t.Errorf("an older answer of GitHub opened the run in the list again: %+v", got)
	}

	src.set(pastItsEnd(run))
	clock.Advance(10 * time.Minute)
	read(1)
	again := attemptOf(7, 2, model.StatusInProgress, clock.Now())
	src.set(again)
	read(0)
	if got := row(); got.Attempt != 2 || got.Status != model.StatusInProgress {
		t.Errorf("after its page read a new attempt the list says %+v", got)
	}
	read(1)
	if got := row(); got.Attempt != 2 || got.Status != model.StatusInProgress {
		t.Errorf("the page of the first attempt changed the row of the second one: %+v", got)
	}
}

func TestARowThatOnlyGotOlderIsNoNewsForTheList(t *testing.T) {
	t.Parallel()
	price, more := 1.0, 2.0
	going := model.RunSummary{Status: model.StatusInProgress, JobsDone: 1, JobsTotal: 3, DurationS: 60, CostUSD: &price, MaxQueueS: &price}
	over := going
	over.Status, over.Conclusion = model.StatusCompleted, model.ConclusionSuccess
	for name, c := range map[string]struct {
		before model.RunSummary
		change func(*model.RunSummary)
		same   bool
	}{
		"time and price of a run that goes on": {going, func(s *model.RunSummary) { s.DurationS, s.CostUSD = 75, &more }, true},
		"a job that waits for a runner":        {going, func(s *model.RunSummary) { s.DurationS, s.MaxQueueS = 75, &more }, true},
		"its waits are known no more":          {going, func(s *model.RunSummary) { s.MaxQueueS = nil }, false},
		"another job ended":                    {going, func(s *model.RunSummary) { s.DurationS, s.JobsDone = 75, 2 }, false},
		"its price is known no more":           {going, func(s *model.RunSummary) { s.CostUSD = nil }, false},
		"the run ended":                        {going, func(s *model.RunSummary) { s.Status, s.Conclusion = over.Status, over.Conclusion }, false},
		"the time of a run that ended":         {over, func(s *model.RunSummary) { s.DurationS = 75 }, false},
		"the price of a run that ended":        {over, func(s *model.RunSummary) { s.CostUSD = &more }, false},
	} {
		now := c.before
		c.change(&now)
		if got := sameRow(now, c.before); got != c.same {
			t.Errorf("%s: the same row %v, want %v", name, got, c.same)
		}
	}
}

func TestAReadAheadIsNotAnsweredByARunWhoseEndIsKnown(t *testing.T) {
	t.Parallel()
	for _, known := range []bool{false, true} {
		b, _ := twoHoursLater(t, known)
		_, err := b.View(readAhead(t), repo, 7, 1)
		if held := err == nil; held == known {
			t.Errorf("the list knows its end %v: held %v, %v", known, held, err)
		}
		b.untouched(t, "a read ahead")
	}
}

func TestTheJobsOfARunWhoseEndIsKnownAreReadAgain(t *testing.T) {
	t.Parallel()
	for _, known := range []bool{false, true} {
		b, _ := twoHoursLater(t, known)
		b.src.fail(errors.New("no route to host"))
		b.view(t, 7, 1)
		b.next(t)
		b.src.fail(nil)
		b.src.take()
		want, questions := model.StatusInProgress, 0
		if known {
			want, questions = model.StatusCompleted, 1
		}
		run, err := b.RunJobs(context.Background(), repo, 7, 1)
		if asked := b.src.take(); err != nil || run.Status != want || len(asked) != questions {
			t.Errorf("the list knows its end %v: %s, %v after asking %v; want it %s", known, run.Status, err, asked, want)
		}
	}
}

func TestTheJobsOfARunAreShownBeforeItsLogsAreRead(t *testing.T) {
	t.Parallel()
	gate := make(chan struct{})
	b, _ := twoHoursLaterWith(t, timedViewer{gate: gate}, true)
	events, stop := b.Subscribe(repo, 7)
	defer stop()
	next(t, events)
	v, err := b.View(github.WithStale(context.Background()), repo, 7, 0)
	if err != nil || v.Run.Status != model.StatusCompleted || v.Run.Jobs[1].Conclusion != model.ConclusionSuccess {
		t.Fatalf("while its logs are read = %+v, %v; want the run with its jobs", v.Run, err)
	}
	if !v.Analysis.Unread() {
		t.Errorf("analysis = %+v, want it said that nothing looked at the run", v.Analysis)
	}
	soon := next(t, events)
	if got := soon.Data.(model.RunView); got.Rev != v.Rev || got.Run.Status != model.StatusCompleted {
		t.Errorf("the open page is sent %d %s, want the same view", got.Rev, got.Run.Status)
	}
	close(gate)
	whole := next(t, events)
	if got := whole.Data.(model.RunView); got.Rev <= v.Rev || got.Analysis.Unread() {
		t.Errorf("then it is sent %d by %q, want the view with its analysis", got.Rev, got.Analysis.Engine)
	}
	b.next(t)
}

type slowViewer struct {
	fakeViewer
	takes time.Duration
}

func (v slowViewer) View(ctx context.Context, run model.Run) (model.RunView, error) {
	if run.Over() {
		time.Sleep(v.takes)
	}
	return v.fakeViewer.View(ctx, run)
}

func TestAnEndIsToldOnceUnlessItsLogsTakeTime(t *testing.T) {
	for name, tc := range map[string]struct {
		takes time.Duration
		told  []string
	}{
		"its analysis is at hand":    {0, []string{"run.view", "run.completed"}},
		"its analysis is there soon": {200 * time.Millisecond, []string{"run.view", "run.completed"}},
		"its logs are read first":    {2 * time.Second, []string{"run.view without an analysis", "run.view", "run.completed"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				src := newFakeSource()
				src.setList(mkRun(7, model.StatusInProgress, 2))
				src.setRun(mkRun(7, model.StatusInProgress, 2))
				p := start(t, src, time.Second, time.Second, func(p *Poller) { p.v = slowViewer{takes: tc.takes} })
				if _, err := p.View(t.Context(), repo, 7, 0); err != nil {
					t.Fatal(err)
				}
				events, stop := p.Subscribe(repo, 7)
				defer stop()
				next(t, events)
				var told []string
				go func() {
					for e := range events {
						what := e.Type
						if e.Data.(model.RunView).Analysis.Unread() {
							what += " without an analysis"
						}
						told = append(told, what)
					}
				}()
				src.setRun(mkRun(7, model.StatusCompleted, 2))
				time.Sleep(10 * time.Second)
				synctest.Wait()
				if !slices.Equal(told, tc.told) {
					t.Errorf("told %q, want %q", told, tc.told)
				}
			})
		})
	}
}

func TestTheJobsThatEndedKeepWhatWasFoundInThem(t *testing.T) {
	t.Parallel()
	now := newFakeClock().Now()
	run := goingOn(now.Add(-time.Hour))
	before := model.RunView{Run: run, Analysis: model.Analysis{Findings: []model.Finding{{ID: "SETUP001", JobID: 1, Step: 1}}}}
	if got := unreadView(pastItsEnd(run), before, now).Analysis; len(got.Findings) != 1 || !got.Unread() {
		t.Errorf("the same attempt = %+v, want what was found before", got)
	}
	again := pastItsEnd(run)
	again.Attempt = 2
	if got := unreadView(again, before, now).Analysis.Findings; len(got) != 0 {
		t.Errorf("the next attempt = %+v, want nothing of the one before", got)
	}
}
