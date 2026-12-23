package live_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

type tellings struct {
	mu     sync.Mutex
	pieces []string
}

func (s *tellings) hear(_ context.Context, _, piece string, found trail.Outcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if found == trail.Changed {
		s.pieces = append(s.pieces, piece)
	}
}

func (s *tellings) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.pieces
	s.pieces = nil
	return out
}

type shownPage struct {
	view  atomic.Pointer[model.RunView]
	drawn atomic.Int64
	ended atomic.Int64
}

func (s *shownPage) run() model.Run {
	if v := s.view.Load(); v != nil {
		return v.Run
	}
	return model.Run{}
}

func (s *shownPage) job(id int64) model.Job {
	for _, j := range s.run().Jobs {
		if j.ID == id {
			return j
		}
	}
	return model.Job{}
}

func show(t *testing.T, p looked) *shownPage {
	t.Helper()
	if _, err := p.View(github.WithStale(t.Context()), seenRepo, seenRun, 0); err != nil {
		t.Fatal(err)
	}
	events, leave := p.Subscribe(seenRepo, seenRun)
	page := &shownPage{}
	var all sync.WaitGroup
	all.Go(func() {
		for e := range events {
			if v, ok := e.Data.(model.RunView); ok {
				page.view.Store(&v)
			}
			if e.Type == model.EventRunCompleted {
				page.ended.Add(1)
				continue
			}
			page.drawn.Add(1)
		}
	})
	t.Cleanup(func() { leave(); all.Wait() })
	return page
}

func told(run model.Run) model.Run {
	run.Provider, run.Repo, run.SHA = "github", seenRepo, "abc"
	return run
}

func runEvent(run model.Run) github.Hook {
	run = told(run)
	run.Jobs = nil
	return github.Hook{Event: "workflow_run", Repo: seenRepo, Ref: run.RunRef, Run: &run}
}

func jobEvent(run model.Run, i int) github.Hook {
	job := run.Jobs[i]
	return github.Hook{Event: "workflow_job", Repo: seenRepo, Ref: told(run).RunRef, Job: &job}
}

func watched(t *testing.T, lasts time.Duration, jobs int, body func(t *testing.T, h *fakeHub, p looked, heard *tellings)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		h, heard := newFakeHub(busy(time.Now(), lasts, jobs, 3, model.ConclusionSuccess)), &tellings{}
		p := onDemand(t, h, func(o *live.Options) { o.OnChecked = heard.hear })
		p.Refresh(t.Context(), seenRepo)
		time.Sleep(10 * time.Second)
		body(t, h, p, heard)
	})
}

func settled() {
	time.Sleep(2 * time.Second)
	synctest.Wait()
}

func TestAnEventOfAJobIsOnTheOpenPageWithoutARequest(t *testing.T) {
	watched(t, 4*time.Minute, 4, func(t *testing.T, h *fakeHub, p looked, heard *tellings) {
		page := show(t, p)
		settled()
		if got := page.job(1).Status; got != model.StatusInProgress {
			t.Fatalf("the page began with job 1 %q", got)
		}
		time.Sleep(time.Minute)
		settled()
		h.forget()
		heard.take()
		p.ApplyHook(jobEvent(h.run(time.Now()), 0))
		time.Sleep(time.Second)
		synctest.Wait()
		if got := page.job(1); got.Status != model.StatusCompleted || got.Conclusion != model.ConclusionSuccess || got.TimeoutMinutes != 20 {
			t.Errorf("job 1 on the page = %q %q with a limit of %d minutes", got.Status, got.Conclusion, got.TimeoutMinutes)
		}
		if asked, n, _ := h.counts(); n != 0 {
			t.Errorf("the event cost %d requests: %v", n, asked)
		}
		if got := heard.take(); !slices.Contains(got, "view|o/r#77#0") || !slices.Contains(got, "commit|o/r@abc") || !slices.Contains(got, "runs|o/r") {
			t.Errorf("told %q, want the view, the list and the commit", got)
		}
	})
}

func TestAnEventLeavesAClosedPageAlone(t *testing.T) {
	watched(t, 4*time.Minute, 4, func(t *testing.T, h *fakeHub, p looked, heard *tellings) {
		if _, err := p.View(github.WithStale(t.Context()), seenRepo, seenRun, 0); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		settled()
		h.forget()
		heard.take()
		p.ApplyHook(jobEvent(h.run(time.Now()), 0))
		settled()
		if got := heard.take(); slices.Contains(got, "view|o/r#77#0") {
			t.Errorf("a page nobody shows was drawn: told %q", got)
		}
		page := show(t, p)
		time.Sleep(time.Second)
		synctest.Wait()
		if got := page.job(1).Status; got != model.StatusCompleted {
			t.Errorf("the page that opens after the event shows job 1 %q", got)
		}
	})
}

func TestTheEndOfARunIsConfirmedOnce(t *testing.T) {
	watched(t, time.Minute, 3, func(t *testing.T, h *fakeHub, p looked, _ *tellings) {
		page := show(t, p)
		time.Sleep(65 * time.Second)
		settled()
		h.forget()
		run := h.run(time.Now())
		for i := range run.Jobs {
			p.ApplyHook(jobEvent(run, i))
		}
		p.ApplyHook(runEvent(run))
		time.Sleep(time.Minute)
		synctest.Wait()
		if got := page.run(); got.Status != model.StatusCompleted || got.Conclusion != model.ConclusionSuccess || page.ended.Load() != 1 {
			t.Errorf("the page shows the run %q %q, told %d times that it ended", got.Status, got.Conclusion, page.ended.Load())
		}
		if asked, _, _ := h.counts(); asked["run"] > 1 || asked["jobs"] > 1 {
			t.Errorf("the end was confirmed with %v, want the run and its jobs once at most", asked)
		}
	})
}

func TestAConfirmingReadThatFailsIsNotRepeatedAtOnce(t *testing.T) {
	watched(t, time.Minute, 2, func(t *testing.T, h *fakeHub, p looked, _ *tellings) {
		show(t, p)
		time.Sleep(65 * time.Second)
		settled()
		h.forget()
		h.set(func() { h.status = 502 })
		p.ApplyHook(runEvent(h.run(time.Now())))
		time.Sleep(time.Minute)
		synctest.Wait()
		if asked, n, _ := h.counts(); n > 12 {
			t.Errorf("a GitHub that fails was asked %d times in a minute: %v", n, asked)
		}
	})
}

func TestANewAttemptIsReadOnce(t *testing.T) {
	watched(t, 20*time.Second, 2, func(t *testing.T, h *fakeHub, p looked, _ *tellings) {
		page := show(t, p)
		time.Sleep(2 * time.Minute)
		settled()
		again := busy(time.Now(), 5*time.Minute, 2, 3, model.ConclusionSuccess)
		h.set(func() {
			h.run = func(now time.Time) model.Run {
				run := again(now)
				run.Attempt = 2
				for i := range run.Jobs {
					run.Jobs[i].ID += 100
				}
				return run
			}
		})
		h.forget()
		p.ApplyHook(runEvent(h.run(time.Now())))
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if got := page.run(); got.Attempt != 2 || got.Status != model.StatusInProgress || page.job(101).Name == "" || page.job(1).Name != "" {
			t.Errorf("the page shows attempt %d, %q, with %d jobs", got.Attempt, got.Status, len(got.Jobs))
		}
		if asked, _, _ := h.counts(); asked["run"] > 1 || asked["jobs"] > 1 {
			t.Errorf("the new attempt was read with %v, want the run and its jobs once at most", asked)
		}
	})
}

func TestEventsThatArriveAtOnceLoseNothing(t *testing.T) {
	watched(t, time.Hour, 50, func(t *testing.T, h *fakeHub, p looked, heard *tellings) {
		page := show(t, p)
		settled()
		h.forget()
		heard.take()
		run := h.run(time.Now())
		var all sync.WaitGroup
		for i := range run.Jobs {
			run.Jobs[i].Status, run.Jobs[i].Conclusion = model.StatusCompleted, model.ConclusionSuccess
			all.Go(func() { p.ApplyHook(jobEvent(run, i)) })
		}
		all.Wait()
		settled()
		done := 0
		for _, j := range page.run().Jobs {
			if j.Status == model.StatusCompleted {
				done++
			}
		}
		if done != 50 || len(page.run().Jobs) != 50 {
			t.Errorf("%d of %d jobs are over on the page, want 50 of 50", done, len(page.run().Jobs))
		}
		if _, n, _ := h.counts(); n != 0 {
			t.Errorf("50 events cost %d requests", n)
		}
		rows := p.List(github.WithHeld(t.Context()), seenRepo)
		if i := slices.IndexFunc(rows, func(r model.RunSummary) bool { return r.ID == seenRun }); i < 0 || rows[i].JobsDone != 50 {
			t.Errorf("the list shows %+v", rows)
		}
		count := map[string]int{}
		for _, piece := range heard.take() {
			kind, _, _ := strings.Cut(piece, "|")
			count[kind]++
		}
		if count["runs"] == 0 || count["runs"] > 3 || count["commit"] == 0 || count["commit"] > 3 || count["view"] == 0 || count["view"] > 3 {
			t.Errorf("50 events within 2 seconds were told %v times", count)
		}
	})
}

func TestTheRunsOfACommitAreKnownFromEventsAlone(t *testing.T) {
	watched(t, 10*time.Minute, 2, func(t *testing.T, h *fakeHub, p looked, heard *tellings) {
		if got := p.CommitRuns(t.Context(), "O/R", "ABC"); len(got) != 0 {
			t.Fatalf("a commit nobody told of has %+v", got)
		}
		h.forget()
		heard.take()
		run := h.run(time.Now())
		p.ApplyHook(runEvent(run))
		p.ApplyHook(jobEvent(run, 1))
		other := run
		other.ID, other.Attempt = 78, 1
		third := runEvent(other)
		third.Run.SHA = "def"
		p.ApplyHook(third)
		settled()
		got := p.CommitRuns(t.Context(), "O/R", "ABC")
		if len(got) != 1 || got[0].ID != seenRun || len(got[0].Jobs) != 1 || got[0].Jobs[0].ID != 2 {
			t.Errorf("runs of the commit = %+v", got)
		}
		if p.CommitRuns(t.Context(), "o/r", "") != nil || p.CommitRuns(t.Context(), "x/y", "abc") != nil {
			t.Error("no commit and a repository nobody follows have runs")
		}
		if asked, n, _ := h.counts(); n != 0 {
			t.Errorf("knowing the runs of a commit cost %d requests: %v", n, asked)
		}
		if got := heard.take(); !slices.Contains(got, "commit|o/r@abc") || !slices.Contains(got, "commit|o/r@def") {
			t.Errorf("told %q", got)
		}
	})
}

func TestAnEventOfAPullRequestAsksForTheListOnlyWithoutWebhooks(t *testing.T) {
	watched(t, 10*time.Minute, 2, func(t *testing.T, h *fakeHub, p looked, _ *tellings) {
		_, leave := p.Subscribe(seenRepo, 0)
		defer leave()
		time.Sleep(time.Minute)
		settled()
		h.forget()
		p.Hint(seenRepo)
		settled()
		if asked, _, _ := h.counts(); asked["list"] != 1 || asked["run"] != 0 {
			t.Errorf("without webhooks the event asked %v, want the list once and no run", asked)
		}
		p.ApplyHook(runEvent(h.run(time.Now())))
		time.Sleep(time.Minute)
		settled()
		h.forget()
		p.Hint(seenRepo)
		p.Hint("x/y")
		settled()
		if asked, n, _ := h.counts(); n != 0 {
			t.Errorf("while webhooks tell of the runs the event asked %v", asked)
		}
	})
}
