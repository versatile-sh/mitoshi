package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func queuedRun(now time.Time, wait time.Duration) model.Run {
	created := now.Add(-wait)
	return model.Run{
		RunRef:    model.RunRef{Provider: "fake", Repo: "o/r", ID: 9, Attempt: 1},
		Workflow:  "ci",
		Status:    model.StatusQueued,
		CreatedAt: created,
		Jobs:      []model.Job{{ID: 1, Name: "build", Status: model.StatusQueued, CreatedAt: created, Labels: []string{"ubuntu-latest"}}},
	}
}

func opsFindings(v model.RunView, detector string) int {
	n := 0
	for _, f := range v.Analysis.Findings {
		if f.Detector == detector {
			n++
		}
	}
	return n
}

func TestQueuedTooLongRunYieldsOPSFindingOnTheEnginePath(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	e := engine.New(nil, nil)
	e.Now = func() time.Time { return now }
	e.Detectors = detect.All()
	v, err := e.View(context.Background(), queuedRun(now, 30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got := opsFindings(v, "OPS002"); got != 1 {
		t.Fatalf("OPS002 findings = %d, want 1", got)
	}
	if v.Diagnosis != nil {
		t.Fatalf("view diagnosis = %+v, want nil without failures", v.Diagnosis)
	}
}

func TestRecentlyQueuedRunYieldsNoOPSFinding(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	e := engine.New(nil, nil)
	e.Now = func() time.Time { return now }
	e.Detectors = detect.All()
	v, err := e.View(context.Background(), queuedRun(now, time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got := opsFindings(v, "OPS002"); got != 0 {
		t.Fatalf("OPS002 findings = %d, want 0", got)
	}
}
