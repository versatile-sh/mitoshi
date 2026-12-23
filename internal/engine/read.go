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
	vtcLate    bool
	failed     failedJobs
	earlier    []model.Run
}

func (e *Engine) read(ctx context.Context, run model.Run, history int) reading {
	var got reading
	var wg sync.WaitGroup
	if e.Source != nil {
		wg.Go(func() { got.history, got.historyErr = e.Source.History(ctx, run, history) })
	}
	if e.Source != nil && e.AllAttempts {
		wg.Go(func() { got.earlier = model.AttemptsBefore(ctx, e.Source, run.RunRef) })
	}
	if e.Samples != nil {
		wg.Go(func() { got.samples, got.samplesErr = e.Samples.Samples(ctx, run) })
	}
	wg.Go(func() { got.vtc, got.vtcLate = e.vtcRecords(ctx, run) })
	wg.Go(func() { got.failed = e.readFailed(ctx, run, false) })
	wg.Wait()
	return got
}

func (e *Engine) missing(got reading) (notes []model.Skipped, late bool) {
	var partial *model.PartialError
	switch {
	case errors.As(got.historyErr, &partial):
		notes, late = append(notes, model.Skipped{ID: "history", Reason: partial.Reason}), partial.Late
	case got.historyErr != nil:
		notes = append(notes, model.Skipped{ID: "history", Reason: "they could not be read"})
		e.sourceError("history", got.historyErr)
	}
	if got.samplesErr != nil {
		notes = append(notes, model.Skipped{ID: "samples", Reason: "they could not be read"})
		e.sourceError("samples", got.samplesErr)
	}
	if got.failed.late {
		notes = append(notes, model.Skipped{ID: "diagnosis", Reason: "the logs of the failed jobs were not read in time"})
	}
	if got.vtcLate {
		notes = append(notes, model.Skipped{ID: "vtc", Reason: "the test reports were not read in time"})
	}
	return notes, late || got.failed.late || got.vtcLate
}
