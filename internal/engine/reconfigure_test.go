package engine_test

import (
	"context"
	"sync"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type oneFinding struct{}

func (oneFinding) ID() string      { return "TEST001" }
func (oneFinding) Needs() []string { return nil }
func (oneFinding) Detect(model.Input) []model.Finding {
	return []model.Finding{{ID: "TEST001:x", Detector: "TEST001", Title: "t", Severity: model.SeverityLow}}
}

func TestReconfigureSwapsDetectorsForTheNextView(t *testing.T) {
	t.Parallel()
	e := engine.New(nil, nil)
	e.Reconfigure([]model.Detector{oneFinding{}}, e.Config)
	v, err := e.View(context.Background(), model.Run{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Analysis.Findings) != 1 {
		t.Fatalf("findings = %d, want 1", len(v.Analysis.Findings))
	}
	e.Reconfigure([]model.Detector{}, e.Config)
	v, err = e.View(context.Background(), model.Run{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Analysis.Findings) != 0 {
		t.Fatalf("findings after disabling = %d, want 0", len(v.Analysis.Findings))
	}
}

func TestReconfigureIsSafeDuringViews(t *testing.T) {
	t.Parallel()
	e := engine.New(nil, nil)
	cfg := e.Config
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = e.View(context.Background(), model.Run{})
		}()
		go func() {
			defer wg.Done()
			e.Reconfigure([]model.Detector{oneFinding{}}, cfg)
		}()
	}
	wg.Wait()
}
