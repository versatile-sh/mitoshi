package engine_test

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type whySource struct {
	diagFake
	passed  []model.Run
	asked   atomic.Int32
	history atomic.Int32
}

func (s *whySource) History(context.Context, model.Run, int) ([]model.Run, error) {
	s.history.Add(1)
	return nil, nil
}

func (s *whySource) PassedOnCommit(context.Context, model.Run, int) ([]model.Run, error) {
	s.asked.Add(1)
	return s.passed, nil
}

func (s *whySource) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	s.asked.Add(1)
	return s.diagFake.GetRun(ctx, repo, id, attempt)
}

type countedSamples struct{ asked atomic.Int32 }

func (s *countedSamples) Samples(context.Context, model.Run) (map[int64][]model.Sample, error) {
	s.asked.Add(1)
	return nil, nil
}

func TestWhyFindsTheFailuresOfAViewWithoutItsHistory(t *testing.T) {
	t.Parallel()
	run := failedRun(1, model.ConclusionFailure)
	whole, err := engine.New(&diagFake{latest: run}, nil).View(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	src, samples := &whySource{diagFake: diagFake{latest: run}}, &countedSamples{}
	why, err := engine.New(src, samples).Why(context.Background(), run, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(why.Jobs) != 1 || why.Jobs[0].Name != "test" || why.Run.ID != run.ID || !reflect.DeepEqual(why.Diagnosis, whole.Diagnosis) {
		t.Errorf("diagnosis = %+v\nthe one of a view = %+v", why.Diagnosis, whole.Diagnosis)
	}
	if src.history.Load() != 0 || samples.asked.Load() != 0 {
		t.Errorf("%d reads of earlier runs and %d of samples", src.history.Load(), samples.asked.Load())
	}
}

func TestWhyKnowsThatTheCommitHasPassed(t *testing.T) {
	t.Parallel()
	run := failedRun(1, model.ConclusionFailure)
	passed := failedRun(1, model.ConclusionSuccess)
	passed.ID, passed.Conclusion = 6, model.ConclusionSuccess
	again := failedRun(2, model.ConclusionSuccess)
	again.Conclusion = model.ConclusionSuccess
	for name, tc := range map[string]struct {
		passed []model.Run
		latest model.Run
		newest bool
		flaky  bool
		asked  int32
	}{
		"another run of the workflow passed": {[]model.Run{passed}, run, true, true, 1},
		"none passed":                        {nil, run, true, false, 1},
		"a later attempt passed":             {nil, again, false, true, 2},
		"it is known to be the last attempt": {nil, again, true, false, 1},
	} {
		src := &whySource{diagFake: diagFake{latest: tc.latest}, passed: tc.passed}
		why, err := engine.New(src, nil).Why(context.Background(), run, tc.newest)
		if err != nil {
			t.Fatal(err)
		}
		if d := why.Diagnosis; d == nil || len(d.Failures) != 1 || d.Failures[0].Flaky != tc.flaky || src.asked.Load() != tc.asked {
			t.Errorf("%s: %+v after %d questions, want flaky %v after %d", name, d, src.asked.Load(), tc.flaky, tc.asked)
		}
	}
}

func TestWhyAsksNothingAboutARunWithoutAFailedJob(t *testing.T) {
	t.Parallel()
	run := failedRun(1, model.ConclusionSuccess)
	run.Conclusion = model.ConclusionSuccess
	src := &whySource{}
	why, err := engine.New(src, nil).Why(context.Background(), run, false)
	if err != nil || why.Diagnosis != nil || len(why.Jobs) != 1 {
		t.Errorf("%v, diagnosis %+v, %d jobs", err, why.Diagnosis, len(why.Jobs))
	}
	if n := src.asked.Load() + src.history.Load() + src.logCalls.Load() + src.annCalls.Load(); n != 0 {
		t.Errorf("%d questions", n)
	}
}

func TestWhySaysThatTheLogsCameTooLate(t *testing.T) {
	t.Parallel()
	run := failedRun(1, model.ConclusionFailure)
	e := engine.New(&diagFake{latest: run, block: true}, nil)
	e.DiagTimeout = 1
	if why, err := e.Why(context.Background(), run, false); err != nil || !why.Late || why.Diagnosis != nil {
		t.Errorf("%v, late %v, diagnosis %+v", err, why.Late, why.Diagnosis)
	}
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Why(ended, run, false); err == nil {
		t.Error("an ended question was answered")
	}
}
