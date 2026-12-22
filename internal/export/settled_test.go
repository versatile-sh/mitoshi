package export_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestARunNobodyReadHasNoFindingsCount(t *testing.T) {
	t.Parallel()
	v := fixtureView(1, 1, model.ConclusionFailure)
	count := []byte("mitoshi.findings.count")
	if !bytes.Contains(export.TracesBody(export.Spans(v, nil)), count) {
		t.Fatal("a run that was read lost its findings count")
	}
	v.Analysis.Engine, v.Analysis.Findings = model.LightEngine, nil
	if bytes.Contains(export.TracesBody(export.Spans(v, nil)), count) {
		t.Fatal("a run nobody read was exported with zero findings")
	}
}

func TestWantsOnlyTheRunsThatAreCounted(t *testing.T) {
	t.Parallel()
	x := newExporter(t, export.Spec{Prometheus: true}, nil, export.Options{})
	run := fixtureView(1, 1, model.ConclusionSuccess).Run
	running, old, before := run, run, t0.Add(-time.Second)
	running.Status, old.CompletedAt = model.StatusInProgress, &before
	var off *export.Exporter
	for name, c := range map[string]struct {
		x    *export.Exporter
		run  model.Run
		want bool
	}{
		"nothing is exported":    {off, run, false},
		"completed after start":  {x, run, true},
		"completed before start": {x, old, false},
		"still running":          {x, running, false},
	} {
		if got := c.x.Wants(c.run); got != c.want {
			t.Errorf("%s: Wants = %v", name, got)
		}
	}
}
