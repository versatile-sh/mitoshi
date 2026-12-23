package engine_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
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

type oneLogFails struct{ *diagFake }

func (f oneLogFails) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	if jobID == 2 {
		return model.JobLog{}, errors.New("no answer")
	}
	return f.diagFake.JobLog(ctx, repo, jobID, completed)
}

func TestADiagnosisSaysThatItMissesAJob(t *testing.T) {
	t.Parallel()
	run := failedRun(1, model.ConclusionFailure)
	if got := viewWith(t, engine.New(oneLogFails{&diagFake{}}, nil), run); got == nil || got.Partial {
		t.Fatalf("every job was read: %+v", got)
	}
	second := run.Jobs[0]
	second.ID = 2
	run.Jobs = append(run.Jobs, second)
	if got := viewWith(t, engine.New(oneLogFails{&diagFake{}}, nil), run); got == nil || !got.Partial || len(got.Failures) == 0 {
		t.Fatalf("one of two jobs was read: %+v", got)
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

type lateLog struct {
	*diagFake
	there atomic.Bool
}

func (f *lateLog) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	l, err := f.diagFake.JobLog(ctx, repo, jobID, completed)
	if !f.there.Load() {
		return model.JobLog{}, model.ErrLogGone
	}
	return l, err
}

func TestALogThatArrivesAfterItsJobIsInTheDiagnosis(t *testing.T) {
	t.Parallel()
	named := func(d *model.Diagnosis) bool {
		return d != nil && slices.ContainsFunc(d.Failures, func(f model.Failure) bool { return f.Test == "TestPay" })
	}
	run := failedRun(1, model.ConclusionFailure)
	now := run.CompletedAt.Add(3 * time.Second)
	src := &lateLog{diagFake: &diagFake{}}
	e := engine.New(src, nil)
	e.Now = func() time.Time { return now }
	if got := viewWith(t, e, run); got == nil || !got.Partial || named(got) {
		t.Fatalf("before the log is there the diagnosis is %+v, want a partial one", got)
	}
	src.there.Store(true)
	if got := viewWith(t, e, run); got == nil || got.Partial || !named(got) {
		t.Fatalf("with the log the diagnosis is %+v, want the test that failed", got)
	}
	asked := src.logCalls.Load()
	if viewWith(t, e, run); src.logCalls.Load() != asked {
		t.Error("a diagnosis with every log asked again")
	}

	src = &lateLog{diagFake: &diagFake{}}
	e = engine.New(src, nil)
	e.Now = func() time.Time { return now }
	now = run.CompletedAt.Add(2 * time.Minute)
	if got := viewWith(t, e, run); got == nil || got.Partial {
		t.Fatalf("a log that is gone for good leaves %+v, want a whole diagnosis", got)
	}
	asked = src.logCalls.Load()
	if viewWith(t, e, run); src.logCalls.Load() != asked {
		t.Error("a log that is gone for good was asked for again")
	}
}

func TestAJobThatCouldNotBeReadIsReadAgainHalfAMinuteLater(t *testing.T) {
	t.Parallel()
	run := failedRun(1, model.ConclusionFailure)
	second := run.Jobs[0]
	second.ID = 2
	run.Jobs = append(run.Jobs, second)
	now := run.CompletedAt.Add(time.Hour)
	src := &diagFake{}
	failing := oneLogFails{src}
	e := engine.New(failing, nil)
	e.Now = func() time.Time { return now }
	viewWith(t, e, run)
	asked := src.annCalls.Load()
	now = now.Add(29 * time.Second)
	if got := viewWith(t, e, run); got == nil || !got.Partial || src.annCalls.Load() != asked {
		t.Fatalf("within half a minute: %+v, %d more reads", got, src.annCalls.Load()-asked)
	}
	now = now.Add(time.Second)
	if viewWith(t, e, run); src.annCalls.Load() != asked+1 {
		t.Errorf("half a minute later %d jobs were read again, want the one that is missing", src.annCalls.Load()-asked)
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

func TestQuarantinedFailuresAreMarkedAndRaiseNoFindings(t *testing.T) {
	t.Parallel()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	q := st.(model.QuarantineStore)
	run := failedRun(1, model.ConclusionFailure)
	e := engine.New(&diagFake{}, nil)
	e.Store = st
	e.Detectors = detect.All()
	findings := func() []string {
		v, err := e.View(context.Background(), run)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, f := range v.Analysis.Findings {
			ids = append(ids, f.Detector)
		}
		return ids
	}
	if got := findings(); !slices.Contains(got, "FAIL001") {
		t.Fatalf("before the quarantine the failing test must raise FAIL001, got %v", got)
	}
	if _, err := q.PutQuarantine(context.Background(), model.QuarantineEntry{Repo: "o/r", Suite: "pay", Name: "TestPay", Actor: "alice"}); err != nil {
		t.Fatal(err)
	}
	if got := findings(); slices.Contains(got, "FAIL001") || slices.Contains(got, "FAIL007") {
		t.Fatalf("a quarantined failure must not raise a finding, got %v", got)
	}
	cap := &captureDetector{}
	e.Detectors = []model.Detector{cap}
	if _, err := e.View(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	if cap.got == nil || len(cap.got.Failures) == 0 || !cap.got.Failures[0].Quarantined {
		t.Fatalf("the diagnosis must still list the failure, marked: %+v", cap.got)
	}
	if _, err := q.DeleteQuarantine(context.Background(), "o/r", "pay", "TestPay"); err != nil {
		t.Fatal(err)
	}
	e.Detectors = detect.All()
	if got := findings(); !slices.Contains(got, "FAIL001") {
		t.Fatalf("after lifting the quarantine FAIL001 must return, got %v", got)
	}
}
