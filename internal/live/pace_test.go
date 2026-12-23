package live_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type budgetPace struct{ atomic.Pointer[github.Pace] }

func (b *budgetPace) Pace() github.Pace {
	if p := b.Load(); p != nil {
		return *p
	}
	return github.Pace{Stretch: 1}
}

type hooks struct {
	mu  sync.Mutex
	all []string
}

func (s *hooks) hear(h github.Hook) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case h.Job != nil:
		s.all = append(s.all, fmt.Sprintf("%s %s run %d attempt %d: job %d %s", h.Event, h.Repo, h.Ref.ID, h.Ref.Attempt, h.Job.ID, h.Job.Status))
	case h.Run != nil:
		s.all = append(s.all, fmt.Sprintf("%s %s run %d attempt %d: %s", h.Event, h.Repo, h.Ref.ID, h.Ref.Attempt, h.Run.Status))
	}
}

func (s *hooks) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.all
	s.all = nil
	return out
}

func TestACheckInWhichNothingChangedCostsNothingAndTellsNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, heard, seen := newFakeHub(busy(time.Now(), 6*time.Hour, 1, 1, model.ConclusionSuccess)), &tellings{}, &hooks{}
		p := onDemand(t, h, func(o *live.Options) { o.OnChecked, o.Heard = heard.hear, seen.hear })
		p.Refresh(t.Context(), seenRepo)
		openPage(t, p)
		time.Sleep(25 * time.Minute)
		synctest.Wait()
		h.forget()
		heard.take()
		seen.take()
		time.Sleep(30 * time.Minute)
		synctest.Wait()
		asked, _, billed := h.counts()
		if billed != 0 || asked["jobs"] < 165 || asked["jobs"] > 180 {
			t.Errorf("half an hour in which nothing changed asked %v, %d of them counted; want the jobs every 10 seconds for nothing", asked, billed)
		}
		if asked["run"] > 7 || asked["checks"] > 16 || asked["list"] > 3 || len(asked) != 4 {
			t.Errorf("asked %v, want the run every 5 minutes, the samples every 2, the runs before it every 10 and nothing else", asked)
		}
		if got := append(heard.take(), seen.take()...); len(got) != 0 {
			t.Errorf("told %q though nothing changed", got)
		}
	})
}

func TestAListInWhichOnlyTimeWentOnIsNotTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, heard := newFakeHub(busy(time.Now(), 10*time.Minute, 1, 1, model.ConclusionSuccess)), &tellings{}
		h.takes = 0
		p := onDemand(t, h, func(o *live.Options) { o.OnChecked = heard.hear })
		p.Refresh(t.Context(), seenRepo)
		synctest.Wait()
		events, leave := p.Subscribe(seenRepo, 0)
		defer leave()
		after := func(minutes int) (sent int, told []string, listed int) {
			h.forget()
			heard.take()
			for range minutes {
				time.Sleep(time.Minute)
				p.List(t.Context(), seenRepo)
				synctest.Wait()
			}
			for {
				select {
				case e := <-events:
					if e.Type == model.EventRuns {
						sent++
					}
				default:
					asked, _, _ := h.counts()
					return sent, heard.take(), asked["list"]
				}
			}
		}
		after(1)
		before := p.Runs(seenRepo)[0].DurationS
		if sent, told, listed := after(7); sent != 0 || len(told) != 0 || listed != 7 {
			t.Errorf("a run went on for 7 minutes: %d lists sent, told %v after %d checks", sent, told, listed)
		}
		if took := p.Runs(seenRepo)[0].DurationS - before; took != 7*60 {
			t.Errorf("a run that went on for 7 minutes took %.0f s more on the list", took)
		}
		if sent, told, _ := after(4); sent == 0 || len(told) == 0 {
			t.Errorf("a run ended: %d lists sent, told %v", sent, told)
		}
	})
}

func TestAnOpenRunIsAskedForSoonWhileItChanges(t *testing.T) {
	budget := &budgetPace{}
	next := func(p looked) time.Duration { return p.NextLook(seenRepo, seenRun, 0) }
	synctest.Test(t, func(t *testing.T) {
		h := newFakeHub(busy(time.Now(), 3*time.Hour, 1, 3, model.ConclusionSuccess))
		h.takes = 0
		p := onDemand(t, h, func(o *live.Options) { o.Budget = budget })
		if got := next(p); got != 10*time.Second {
			t.Errorf("a run nobody opened: %v", got)
		}
		if got := p.NextLook("x/y", seenRun, 0); got != 0 {
			t.Errorf("a repository nobody follows: %v", got)
		}
		show(t, p)
		if got := next(p); got != 5*time.Second {
			t.Errorf("a run that was just opened: %v", got)
		}
		time.Sleep(time.Minute)
		if got := next(p); got != 10*time.Second {
			t.Errorf("a quiet minute later: %v", got)
		}
		if _, err := p.RefreshRun(t.Context(), seenRepo, seenRun, 0); err != nil {
			t.Fatal(err)
		}
		time.Sleep(4 * time.Second)
		if got := next(p); got != 6*time.Second {
			t.Errorf("4 seconds after another page asked: %v", got)
		}
		time.Sleep(time.Hour)
		if _, err := p.RefreshRun(t.Context(), seenRepo, seenRun, 0); err != nil {
			t.Fatal(err)
		}
		if got := next(p); got != 5*time.Second {
			t.Errorf("after the next step began: %v", got)
		}
		budget.Store(&github.Pace{Stretch: 4})
		if got := next(p); got != 20*time.Second {
			t.Errorf("with little budget left: %v", got)
		}
		budget.Store(&github.Pace{Stretch: 4, Paused: true, Until: time.Now().Add(17 * time.Minute)})
		if got := next(p); got != 17*time.Minute {
			t.Errorf("with no budget left: %v", got)
		}
		budget.Store(nil)
		p.ApplyHook(jobEvent(h.run(time.Now()), 0))
		time.Sleep(time.Second)
		if got := next(p); got != 29*time.Second {
			t.Errorf("while webhooks tell: %v", got)
		}
	})
}

func TestALookTellsWhatItSawAsAWebhookWould(t *testing.T) {
	for name, open := range map[string]func(t *testing.T, p looked){
		"a page": func(t *testing.T, p looked) { openPage(t, p) },
		"a follow": func(t *testing.T, p looked) {
			if _, err := follows(t, p, nil).Follow(t.Context(), person(), seenRepo, seenRun, nil); err != nil {
				t.Fatal(err)
			}
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			h, seen := newFakeHub(busy(time.Now(), 9*time.Minute, 3, 2, model.ConclusionSuccess)), &hooks{}
			p := onDemand(t, h, func(o *live.Options) { o.Heard = seen.hear })
			open(t, p)
			time.Sleep(12 * time.Minute)
			synctest.Wait()
			got := slices.Compact(seen.take())
			want := []string{
				"workflow_job o/r run 77 attempt 1: job 1 completed", "workflow_job o/r run 77 attempt 1: job 2 completed",
				"workflow_job o/r run 77 attempt 1: job 3 completed", "workflow_run o/r run 77 attempt 1: completed",
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s told\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

type lateLogs struct {
	model.Source
	hub   *fakeHub
	after time.Duration
	asked atomic.Int64
}

func (s *lateLogs) JobLog(_ context.Context, _ string, jobID int64, _ bool) (model.JobLog, error) {
	s.asked.Add(1)
	now := time.Now()
	if end := s.hub.run(now).Jobs[jobID-1].CompletedAt; end == nil || now.Sub(*end) < s.after {
		return model.JobLog{}, model.ErrLogGone
	}
	return model.JobLog{Text: "2026-12-20T10:00:00.0000000Z --- FAIL: TestPay (0.00s)\n2026-12-20T10:00:01.0000000Z FAIL\n"}, nil
}

func (s *lateLogs) Annotations(context.Context, string, int64) ([]model.Annotation, error) {
	return []model.Annotation{{Level: "failure", Message: "Process completed with exit code 1."}}, nil
}

func TestTheLogOfAFailedJobIsReadOnceItIsThere(t *testing.T) {
	named := func(v model.RunView) bool {
		return v.Diagnosis != nil && slices.ContainsFunc(v.Diagnosis.Failures, func(f model.Failure) bool { return f.Test == "TestPay" })
	}
	for name, test := range map[string]struct {
		after time.Duration
		named bool
		most  int64
	}{
		"at once":                        {0, true, 1},
		"before the run ends":            {8 * time.Second, true, 4},
		"half a minute after the run":    {40 * time.Second, true, 9},
		"never":                          {time.Hour, false, 18},
		"after nobody waits for it more": {5 * time.Minute, false, 18},
	} {
		synctest.Test(t, func(t *testing.T) {
			h := newFakeHub(busy(time.Now(), 5*time.Minute, 2, 2, model.ConclusionFailure))
			src := &lateLogs{hub: h, after: test.after}
			p := onDemand(t, h, func(o *live.Options) {
				src.Source = o.Source
				o.Engine = engine.New(src, o.Engine.Samples)
			})
			_, seen, _ := openPage(t, p)
			time.Sleep(30 * time.Minute)
			synctest.Wait()
			if v := seen(); v.Run.Status != model.StatusCompleted || named(v) != test.named || src.asked.Load() > test.most {
				t.Errorf("%s: the page shows a run %q, names the failed test: %v (want %v), %d requests for the log, want at most %d", name, v.Run.Status, named(v), test.named, src.asked.Load(), test.most)
			}
		})
	}
}
