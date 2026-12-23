package engine

import (
	"context"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/view"
)

const sameCommitCap = 3

type commitSource interface {
	PassedOnCommit(ctx context.Context, run model.Run, most int) ([]model.Run, error)
}

// Why reads only what tells why run failed: the logs of its failed jobs, the runs of its commit that passed and, unless newest says that run is the last one, its later attempts.
// The view has no findings, no samples and no trends, and a run without a failed job costs no request.
func (e *Engine) Why(ctx context.Context, run model.Run, newest bool) (model.RunView, error) {
	_, raw := e.detection()
	in := model.Input{Run: run, Now: e.now(), Config: detect.Resolve(raw)}
	var got failedJobs
	if len(failedCompleted(run)) > 0 {
		var passed []model.Run
		var wg sync.WaitGroup
		wg.Go(func() { passed = e.passedOnCommit(ctx, run) })
		got = e.readFailed(ctx, run, newest)
		wg.Wait()
		in.Diagnosis = e.withQuarantine(ctx, run.Repo, e.diagnosis(run, passed, got))
	}
	if err := ctx.Err(); err != nil {
		return model.RunView{}, err
	}
	v := view.Build(in, nil)
	v.Diagnosis, v.Late = in.Diagnosis, got.late
	return v, nil
}

func (e *Engine) passedOnCommit(ctx context.Context, run model.Run) []model.Run {
	src, ok := e.Source.(commitSource)
	if !ok || run.SHA == "" {
		return nil
	}
	own, _, done := within(ctx, e.diagTimeout())
	defer done()
	passed, _ := src.PassedOnCommit(own, run, sameCommitCap)
	return passed
}
