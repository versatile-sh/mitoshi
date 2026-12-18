// Package engine joins a source, samples, detectors and the view builder into one call per run.
package engine

import (
	"context"
	"errors"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// Engine computes run views; every field but Source may be nil or zero.
type Engine struct {
	Source    model.Source
	Samples   model.SampleSource
	Detectors []model.Detector
	Store     model.Store
	Config    model.Config
	Now       func() time.Time
}

// View fetches history and samples for run, runs every detector and builds the RunView.
func (e *Engine) View(ctx context.Context, run model.Run) (model.RunView, error) {
	return model.RunView{}, errors.New("engine: not built yet")
}

// Summary builds the runs-list row of run without fetching anything.
func (e *Engine) Summary(run model.Run) model.RunSummary {
	return model.RunSummary{RunRef: run.RunRef, Workflow: run.Workflow, Status: run.Status}
}

// New returns an engine with every built-in detector and the default configuration.
func New(src model.Source, samples model.SampleSource) *Engine {
	return &Engine{Source: src, Samples: samples}
}
