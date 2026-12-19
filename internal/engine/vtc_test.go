package engine_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type vtcFake struct {
	fakeSource
	calls atomic.Int32
}

func (v *vtcFake) RunTests(context.Context, string, int64, []string) (model.RunTests, error) {
	v.calls.Add(1)
	return model.RunTests{VTC: []model.VTCRun{{WallMS: 4000, Hints: []model.VTCHint{{Kind: "slow-package", Subject: "ex/a", ImpactMS: 3000, Detail: "d"}}}}}, nil
}

func TestViewRaisesVTCFindingsOncePerCompletedRun(t *testing.T) {
	t.Parallel()
	src := &vtcFake{}
	e := engine.New(src, nil)
	e.Now = func() time.Time { return time.Unix(1700000000, 0) }
	run := loadRun(t)
	run.Status = model.StatusCompleted
	var found int
	for range 2 {
		v, err := e.View(context.Background(), run)
		if err != nil {
			t.Fatal(err)
		}
		found = 0
		for _, f := range v.Analysis.Findings {
			if f.Detector == "VTC001" {
				found++
				if f.Untrusted["subject"] != "ex/a" || f.Savings.Seconds == nil || *f.Savings.Seconds != 3 {
					t.Fatalf("finding = %+v", f)
				}
			}
		}
	}
	if found != 1 || src.calls.Load() != 1 {
		t.Fatalf("findings = %d, source calls = %d", found, src.calls.Load())
	}
}

func TestViewReadsNoVTCRecordsOfARunStillGoing(t *testing.T) {
	t.Parallel()
	src := &vtcFake{}
	e := engine.New(src, nil)
	run := loadRun(t)
	run.Status = model.StatusInProgress
	if _, err := e.View(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	if src.calls.Load() != 0 {
		t.Fatalf("calls = %d", src.calls.Load())
	}
}
