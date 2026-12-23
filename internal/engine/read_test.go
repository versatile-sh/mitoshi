package engine_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type slowParts struct {
	fakeSource
	takes time.Duration
}

func (s slowParts) wait(ctx context.Context) error {
	select {
	case <-time.After(s.takes):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s slowParts) JobLog(ctx context.Context, _ string, _ int64, _ bool) (model.JobLog, error) {
	return model.JobLog{Text: goFailLog}, s.wait(ctx)
}

func (s slowParts) Annotations(ctx context.Context, _ string, _ int64) ([]model.Annotation, error) {
	return nil, s.wait(ctx)
}

func (s slowParts) RunTests(ctx context.Context, _ string, _ int64, _ []string) (model.RunTests, error) {
	return model.RunTests{VTC: []model.VTCRun{{WallMS: 4000}}}, s.wait(ctx)
}

func TestAViewSaysWhatItHadNoTimeFor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		takes   time.Duration
		patient bool
		took    time.Duration
		late    []string
	}{
		{"in time", 4 * time.Second, false, 4 * time.Second, nil},
		{"the test reports are late", 7 * time.Second, false, 7 * time.Second, []string{"vtc"}},
		{"the logs too", 30 * time.Second, false, 10 * time.Second, []string{"diagnosis", "vtc"}},
		{"nobody waits", 30 * time.Second, true, 30 * time.Second, nil},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, start := t.Context(), time.Now()
			if tc.patient {
				ctx = model.WithPatience(ctx)
			}
			v, err := engine.New(slowParts{takes: tc.takes}, nil).View(ctx, failedRun(1, model.ConclusionFailure))
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, s := range v.Analysis.Coverage.Skipped {
				if s.ID == "diagnosis" || s.ID == "vtc" {
					said = append(said, s.ID)
				}
			}
			if took := time.Since(start); took != tc.took || v.Late != (len(tc.late) > 0) || !slices.Equal(said, tc.late) {
				t.Errorf("%s: late %v and without %v after %s, want without %v after %s", tc.name, v.Late, said, took, tc.late, tc.took)
			}
			if whole := !slices.Contains(tc.late, "diagnosis"); whole != (v.Diagnosis != nil && len(v.Diagnosis.Failures) == 1) {
				t.Errorf("%s: the diagnosis is %+v", tc.name, v.Diagnosis)
			}
		})
	}
}

type meeting struct {
	mu   sync.Mutex
	want int
	came []string
	all  chan struct{}
}

func meetingOf(want int) *meeting { return &meeting{want: want, all: make(chan struct{})} }

func (m *meeting) wait(ctx context.Context, who string) error {
	m.mu.Lock()
	m.came = append(m.came, who)
	if len(m.came) == m.want {
		close(m.all)
	}
	m.mu.Unlock()
	select {
	case <-m.all:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type meetingSource struct {
	fakeSource
	at     *meeting
	latest model.Run
	asked  []int
}

func (s *meetingSource) History(ctx context.Context, _ model.Run, _ int) ([]model.Run, error) {
	return nil, s.at.wait(ctx, "history")
}

func (s *meetingSource) RunTests(ctx context.Context, _ string, _ int64, _ []string) (model.RunTests, error) {
	return model.RunTests{}, s.at.wait(ctx, "tests")
}

func (s *meetingSource) JobLog(ctx context.Context, _ string, _ int64, _ bool) (model.JobLog, error) {
	return model.JobLog{Text: goFailLog}, s.at.wait(ctx, "log")
}

func (s *meetingSource) Annotations(ctx context.Context, _ string, _ int64) ([]model.Annotation, error) {
	return nil, s.at.wait(ctx, "annotations")
}

func (s *meetingSource) GetRun(ctx context.Context, _ string, _ int64, attempt int) (model.Run, error) {
	s.asked = append(s.asked, attempt)
	return s.latest, s.at.wait(ctx, "attempts")
}

type meetingSamples struct{ at *meeting }

func (s meetingSamples) Samples(ctx context.Context, _ model.Run) (map[int64][]model.Sample, error) {
	return nil, s.at.wait(ctx, "samples")
}

func TestViewReadsEverythingAtTheSameTime(t *testing.T) {
	t.Parallel()
	at := meetingOf(6)
	run := failedRun(1, model.ConclusionFailure)
	src := &meetingSource{at: at, latest: run}
	e := engine.New(src, meetingSamples{at: at})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	v, err := e.View(ctx, run)
	if err != nil {
		slices.Sort(at.came)
		t.Fatalf("only %v were asked before an answer was awaited: %v", at.came, err)
	}
	if v.Diagnosis == nil || len(v.Diagnosis.Failures) != 1 {
		t.Fatalf("diagnosis = %+v", v.Diagnosis)
	}
}

func TestALaterAttemptIsReadOnce(t *testing.T) {
	t.Parallel()
	at := meetingOf(1)
	latest := failedRun(2, model.ConclusionSuccess)
	src := &meetingSource{at: at, latest: latest}
	v, err := engine.New(src, nil).View(context.Background(), failedRun(1, model.ConclusionFailure))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(src.asked, []int{0}) {
		t.Fatalf("attempts asked = %v, want the latest once", src.asked)
	}
	if len(v.Diagnosis.Failures) != 1 || !v.Diagnosis.Failures[0].Flaky {
		t.Fatalf("a later attempt passed, failures = %+v", v.Diagnosis.Failures)
	}
}

type unreadSource struct {
	diagFake
	annotationsErr error
}

func (s *unreadSource) Annotations(context.Context, string, int64) ([]model.Annotation, error) {
	return nil, s.annotationsErr
}

func TestAJobWhoseAnnotationsAreUnreadIsNotDiagnosed(t *testing.T) {
	t.Parallel()
	run := failedRun(1, model.ConclusionFailure)
	src := &unreadSource{annotationsErr: errors.New("refused")}
	src.latest = run
	v, err := engine.New(src, nil).View(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if v.Diagnosis != nil {
		t.Fatalf("diagnosis = %+v", v.Diagnosis)
	}
}
