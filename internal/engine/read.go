package engine

import (
	"context"
	"errors"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type reading struct {
	history    []model.Run
	historyErr error
	samples    map[int64][]model.Sample
	samplesErr error
	vtc        []model.VTCRun
	failed     failedJobs
}

func (e *Engine) read(ctx context.Context, run model.Run, earlier int) reading {
	var got reading
	var wg sync.WaitGroup
	if e.Source != nil {
		wg.Go(func() { got.history, got.historyErr = e.Source.History(ctx, run, earlier) })
	}
	if e.Samples != nil {
		wg.Go(func() { got.samples, got.samplesErr = e.Samples.Samples(ctx, run) })
	}
	wg.Go(func() { got.vtc = e.vtcRecords(ctx, run) })
	wg.Go(func() { got.failed = e.readFailed(ctx, run) })
	wg.Wait()
	return got
}

func (e *Engine) missing(got reading) []model.Skipped {
	var notes []model.Skipped
	var partial *model.PartialError
	switch {
	case errors.As(got.historyErr, &partial):
		notes = append(notes, model.Skipped{ID: "history", Reason: partial.Reason})
	case got.historyErr != nil:
		notes = append(notes, model.Skipped{ID: "history", Reason: "history unavailable"})
		e.sourceError("history", got.historyErr)
	}
	if got.samplesErr != nil {
		notes = append(notes, model.Skipped{ID: "samples", Reason: "samples unavailable"})
		e.sourceError("samples", got.samplesErr)
	}
	return notes
}
