package live

import (
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type settledRuns struct {
	mu    sync.Mutex
	views []model.RunView
}

func (s *settledRuns) add(v model.RunView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.views = append(s.views, v)
}

func (s *settledRuns) all() []model.RunView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]model.RunView(nil), s.views...)
}

func endedAgo(id int64, c model.Conclusion, jobs int, ago time.Duration) model.Run {
	run := mkRun(id, model.StatusCompleted, jobs)
	at := time.Now().Add(-ago)
	started := at.Add(-time.Minute)
	run.Conclusion, run.CreatedAt, run.StartedAt, run.UpdatedAt, run.CompletedAt = c, started, &started, at, &at
	for i := range run.Jobs {
		run.Jobs[i].Conclusion = c
	}
	return run
}

func stillRunning(run model.Run) model.Run {
	run.Status, run.Conclusion, run.CompletedAt = model.StatusInProgress, "", nil
	run.Jobs = nil
	return run
}

func withoutJobs(run model.Run) model.Run {
	run.Jobs = nil
	return run
}

func TestARunNobodyOpenedIsReportedWhenItCompletes(t *testing.T) {
	t.Parallel()
	t.Run("seen by polling", func(t *testing.T) {
		t.Parallel()
		src, got := newFakeSource(), &settledRuns{}
		done := endedAgo(7, model.ConclusionFailure, 2, 0)
		src.setRun(done)
		start(t, src, 2*time.Millisecond, 4*time.Millisecond, func(p *Poller) { p.opt.OnCompleted = got.add })
		waitFor(t, func() bool { return src.listN.Load() > 0 })
		src.setList(withoutJobs(done))
		waitFor(t, func() bool { return len(got.all()) > 0 })
		time.Sleep(40 * time.Millisecond)
		views := got.all()
		if len(views) != 1 || views[0].Run.ID != 7 || len(views[0].Run.Jobs) != 2 {
			t.Fatalf("reported %d times, first %+v", len(views), views[0].Run)
		}
	})
	t.Run("told by a webhook", func(t *testing.T) {
		t.Parallel()
		src, got := newFakeSource(), &settledRuns{}
		done := endedAgo(8, model.ConclusionFailure, 2, 0)
		src.setRun(done)
		p := start(t, src, time.Hour, time.Hour, func(p *Poller) { p.opt.OnCompleted = got.add })
		waitFor(t, func() bool { return src.listN.Load() > 0 })
		p.ApplyHook(hookRun(stillRunning(done)))
		p.ApplyHook(hookRun(withoutJobs(done)))
		waitFor(t, func() bool { return len(got.all()) > 0 })
		p.ApplyHook(hookRun(withoutJobs(done)))
		time.Sleep(40 * time.Millisecond)
		views := got.all()
		if len(views) != 1 || views[0].Run.ID != 8 || len(views[0].Run.Jobs) != 2 {
			t.Fatalf("reported %d times, first %+v", len(views), views[0].Run)
		}
	})
}
