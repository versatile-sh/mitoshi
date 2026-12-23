package live_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	withSteps       = "/api/run"
	withoutSteps    = "/api/run/annotations"
	withProgress    = "/api/runs"
	withoutProgress = "/api/overview"
)

type stepReader struct {
	p     looked
	board *trail.Board
	sub   *trail.Sub
}

func (r *stepReader) read(t *testing.T, path string, mode func(context.Context) context.Context) model.Run {
	t.Helper()
	ctx, answer := r.board.Open(mode(t.Context()), "page", path)
	defer answer.Close()
	if path == withoutSteps || path == withoutProgress {
		ctx = model.WithoutSteps(ctx)
	}
	if path == withProgress || path == withoutProgress {
		r.p.List(ctx, seenRepo)
		return model.Run{}
	}
	v, err := r.p.View(ctx, seenRepo, seenRun, 0)
	if err != nil {
		t.Fatal(err)
	}
	return v.Run
}

func (r *stepReader) follow(t *testing.T, d time.Duration) map[string]int {
	t.Helper()
	told := map[string]int{}
	for range int(d / (5 * time.Second)) {
		time.Sleep(5 * time.Second)
		synctest.Wait()
		for _, e := range r.sub.Take() {
			if e.Changed {
				told[e.Path]++
				r.read(t, e.Path, github.WithHeld)
			}
		}
	}
	return told
}

func readSteps(t *testing.T, lasts time.Duration, jobs, steps int, body func(t *testing.T, r *stepReader)) {
	t.Helper()
	readRun(t, func(began time.Time) func(time.Time) model.Run {
		return busy(began, lasts, jobs, steps, model.ConclusionFailure)
	}, body)
}

func readRun(t *testing.T, run func(began time.Time) func(now time.Time) model.Run, body func(t *testing.T, r *stepReader)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		board := trail.New(time.Now)
		h := newFakeHub(run(time.Now()))
		p := onDemand(t, h, func(o *live.Options) { o.OnChecked = board.Checked })
		p.Refresh(t.Context(), seenRepo)
		time.Sleep(10 * time.Second)
		r := &stepReader{p: p, board: board, sub: board.Subscribe("page")}
		defer r.sub.Close()
		body(t, r)
	})
}

func TestAnAnswerWithoutStepsIsToldWhenAJobEndsAndNotAtEachStep(t *testing.T) {
	readSteps(t, 6*time.Minute, 2, 36, func(t *testing.T, r *stepReader) {
		openPage(t, r.p)
		r.read(t, withSteps, github.WithHeld)
		r.read(t, withoutSteps, github.WithHeld)
		r.follow(t, 10*time.Second)
		if told := r.follow(t, 150*time.Second); told[withSteps] < 20 || told[withoutSteps] != 0 {
			t.Errorf("told %v while a step ended every 5 seconds, want the answer without steps told nothing", told)
		}
		if told := r.follow(t, 20*time.Second); told[withoutSteps] == 0 {
			t.Errorf("told %v when a job ended, want both", told)
		}
		if got := r.read(t, withoutSteps, github.WithHeld); got.Jobs[0].Status != model.StatusCompleted {
			t.Errorf("the job that ended is %q", got.Jobs[0].Status)
		}
		r.follow(t, 165*time.Second)
		if told := r.follow(t, 40*time.Second); told[withoutSteps] == 0 {
			t.Errorf("told %v when the run ended, want both", told)
		}
		if got := r.read(t, withoutSteps, github.WithHeld); !got.Over() {
			t.Errorf("the run that ended is %q", got.Status)
		}
	})
}

func TestTheLookBehindAnAnswerWithoutStepsEndsQuietlyWhenOnlyAStepEnded(t *testing.T) {
	readSteps(t, time.Hour, 1, 180, func(t *testing.T, r *stepReader) {
		r.read(t, withSteps, github.WithStale)
		settled()
		r.sub.Take()
		time.Sleep(25 * time.Second)
		r.read(t, withoutSteps, github.WithStale)
		r.read(t, withSteps, github.WithStale)
		settled()
		found := map[string]trail.Event{}
		for _, e := range r.sub.Take() {
			found[e.Path] = e
		}
		if steps, jobs := found[withSteps], found[withoutSteps]; !steps.Changed || jobs.Changed || jobs.At.IsZero() {
			t.Errorf("told %+v, want the steps as changed and the rest as checked", found)
		}
	})
}

func TestAJobThatStartsIsToldOnlyToTheAnswersThatShowIt(t *testing.T) {
	late := func(began time.Time) func(time.Time) model.Run {
		all := busy(began, 10*time.Minute, 2, 1, model.ConclusionSuccess)
		return func(now time.Time) model.Run {
			run := all(now)
			if now.Before(began.Add(30 * time.Second)) {
				run.Jobs[1].Status, run.Jobs[1].StartedAt, run.Jobs[1].Steps = model.StatusQueued, nil, nil
			}
			return run
		}
	}
	readRun(t, late, func(t *testing.T, r *stepReader) {
		openPage(t, r.p)
		r.read(t, withSteps, github.WithHeld)
		r.read(t, withoutSteps, github.WithHeld)
		r.follow(t, 10*time.Second)
		if told := r.follow(t, 20*time.Second); told[withSteps] != 1 || told[withoutSteps] != 0 {
			t.Errorf("told %v when a job started, want the run alone", told)
		}
		if got := r.read(t, withSteps, github.WithHeld); got.Jobs[1].Status != model.StatusInProgress {
			t.Errorf("the job that started is %q", got.Jobs[1].Status)
		}
	})
}

func TestAListWithoutTheProgressOfItsRunsIsToldWhenOneOfThemEnds(t *testing.T) {
	readSteps(t, 4*time.Minute, 3, 1, func(t *testing.T, r *stepReader) {
		openPage(t, r.p)
		r.read(t, withProgress, github.WithHeld)
		r.read(t, withoutProgress, github.WithHeld)
		r.follow(t, 10*time.Second)
		if told := r.follow(t, 170*time.Second); told[withProgress] < 2 || told[withoutProgress] != 0 {
			t.Errorf("told %v while two of three jobs ended, want only the rows that count them", told)
		}
		if told := r.follow(t, 90*time.Second); told[withoutProgress] == 0 {
			t.Errorf("told %v when the run ended, want both", told)
		}
	})
}
