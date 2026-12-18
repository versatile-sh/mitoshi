package engine_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/engine"
	"github.com/versatile-sh/versatile-actions/internal/model"
)

const goFailLog = "2024-01-01T00:00:00.0000000Z ##[group]Run go test ./...\n" +
	"2024-01-01T00:00:01.0000000Z --- FAIL: TestPay (0.00s)\n" +
	"2024-01-01T00:00:01.0000000Z     pay_test.go:12: want 1 got 2\n" +
	"2024-01-01T00:00:02.0000000Z FAIL\n" +
	"2024-01-01T00:00:02.0000000Z ##[error]Process completed with exit code 1.\n" +
	"2024-01-01T00:00:02.0000000Z ##[endgroup]\n"

type diagFake struct {
	fakeSource
	logCalls atomic.Int32
	annCalls atomic.Int32
	block    bool
	attempts map[int]model.Run
	latest   model.Run
}

func (f *diagFake) JobLog(ctx context.Context, _ string, _ int64, completed bool) (model.JobLog, error) {
	f.logCalls.Add(1)
	if f.block {
		<-ctx.Done()
		return model.JobLog{}, ctx.Err()
	}
	if !completed {
		return model.JobLog{}, model.ErrLogNotReady
	}
	return model.JobLog{Text: goFailLog}, nil
}

func (f *diagFake) Annotations(context.Context, string, int64) ([]model.Annotation, error) {
	f.annCalls.Add(1)
	return []model.Annotation{{JobID: 1, Level: "failure", Message: "Process completed with exit code 1."}}, nil
}

func (f *diagFake) GetRun(_ context.Context, _ string, _ int64, attempt int) (model.Run, error) {
	if attempt == 0 {
		return f.latest, nil
	}
	if r, ok := f.attempts[attempt]; ok {
		return r, nil
	}
	return model.Run{}, errors.New("no such attempt")
}

func failedRun(attempt int, conclusion model.Conclusion) model.Run {
	at := time.Unix(1700000000, 0)
	done := at.Add(time.Minute)
	return model.Run{
		RunRef: model.RunRef{Provider: "fake", Repo: "o/r", ID: 7, Attempt: attempt}, Workflow: "ci", SHA: "abc",
		Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CreatedAt: at, StartedAt: &at, CompletedAt: &done,
		Jobs: []model.Job{{
			ID: 1, Name: "test", Status: model.StatusCompleted, Conclusion: conclusion, StartedAt: &at, CompletedAt: &done,
			Steps: []model.Step{{Number: 1, Name: "Run go test ./...", Status: model.StatusCompleted, Conclusion: conclusion, StartedAt: &at, CompletedAt: &done}},
		}},
	}
}

type captureDetector struct {
	mu  sync.Mutex
	got *model.Diagnosis
}

func (*captureDetector) ID() string      { return "CAP001" }
func (*captureDetector) Needs() []string { return nil }

func (c *captureDetector) Detect(in model.Input) []model.Finding {
	c.mu.Lock()
	c.got = in.Diagnosis
	c.mu.Unlock()
	return nil
}

func viewWith(t *testing.T, e *engine.Engine, run model.Run) *model.Diagnosis {
	t.Helper()
	cap := &captureDetector{}
	e.Detectors = []model.Detector{cap}
	if _, err := e.View(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	return cap.got
}

func TestViewFillsDiagnosisFromADiagSource(t *testing.T) {
	t.Parallel()
	src := &diagFake{}
	run := failedRun(1, model.ConclusionFailure)
	e := engine.New(src, nil)
	got := viewWith(t, e, run)
	if got == nil || len(got.Failures) == 0 || got.Failures[0].JobID != 1 || len(got.Annotations) != 1 {
		t.Fatalf("diagnosis = %+v", got)
	}
}

func TestViewWithoutADiagSourceLeavesDiagnosisNil(t *testing.T) {
	t.Parallel()
	e := engine.New(fakeSource{}, nil)
	if got := viewWith(t, e, failedRun(1, model.ConclusionFailure)); got != nil {
		t.Fatalf("diagnosis = %+v", got)
	}
}

func TestViewSkipsDiagnosisWhenNothingFailed(t *testing.T) {
	t.Parallel()
	src := &diagFake{}
	e := engine.New(src, nil)
	if got := viewWith(t, e, failedRun(1, model.ConclusionSuccess)); got != nil || src.logCalls.Load() != 0 {
		t.Fatalf("diagnosis = %+v, log calls = %d", got, src.logCalls.Load())
	}
}

func TestDiagnosisTimeoutFallsBackToNil(t *testing.T) {
	t.Parallel()
	src := &diagFake{block: true}
	e := engine.New(src, nil)
	e.DiagTimeout = 20 * time.Millisecond
	start := time.Now()
	got := viewWith(t, e, failedRun(1, model.ConclusionFailure))
	if got != nil {
		t.Fatalf("diagnosis = %+v", got)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("view took %v", time.Since(start))
	}
}

func TestDiagnosisIsCachedAcrossViews(t *testing.T) {
	t.Parallel()
	src := &diagFake{}
	run := failedRun(1, model.ConclusionFailure)
	e := engine.New(src, nil)
	first := viewWith(t, e, run)
	logs, anns := src.logCalls.Load(), src.annCalls.Load()
	second := viewWith(t, e, run)
	if first == nil || second == nil || len(second.Failures) != len(first.Failures) {
		t.Fatalf("first = %+v second = %+v", first, second)
	}
	if src.logCalls.Load() != logs || src.annCalls.Load() != anns {
		t.Errorf("polling refetched: logs %d -> %d, annotations %d -> %d", logs, src.logCalls.Load(), anns, src.annCalls.Load())
	}
}

func TestRunningJobsAreNotFetched(t *testing.T) {
	t.Parallel()
	src := &diagFake{}
	run := failedRun(1, model.ConclusionFailure)
	run.Jobs[0].Status = model.StatusInProgress
	e := engine.New(src, nil)
	if got := viewWith(t, e, run); got != nil || src.logCalls.Load() != 0 {
		t.Fatalf("diagnosis = %+v, log calls = %d", got, src.logCalls.Load())
	}
}

func TestFlakyWhenALaterAttemptPassed(t *testing.T) {
	t.Parallel()
	src := &diagFake{latest: failedRun(2, model.ConclusionSuccess), attempts: map[int]model.Run{2: failedRun(2, model.ConclusionSuccess)}}
	e := engine.New(src, nil)
	got := viewWith(t, e, failedRun(1, model.ConclusionFailure))
	if got == nil || len(got.Failures) == 0 {
		t.Fatalf("diagnosis = %+v", got)
	}
	for _, f := range got.Failures {
		if !f.Flaky {
			t.Errorf("failure %q not flaky", f.ID)
		}
	}
}

func TestFirstSeenRunFromCachedHistory(t *testing.T) {
	t.Parallel()
	src := &diagFake{}
	older := failedRun(1, model.ConclusionFailure)
	older.ID = 3
	e := engine.New(src, nil)
	if got := viewWith(t, e, older); got == nil || len(got.Failures) == 0 {
		t.Fatalf("older diagnosis = %+v", got)
	}
	src.hist = []model.Run{older}
	got := viewWith(t, e, failedRun(1, model.ConclusionFailure))
	if got == nil || len(got.Failures) == 0 || got.Failures[0].FirstSeenRun != 3 {
		t.Fatalf("diagnosis = %+v", got)
	}
}
