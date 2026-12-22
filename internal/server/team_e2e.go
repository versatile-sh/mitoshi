package server

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ model.E2EBaseSource = (*rotating)(nil)
	_ model.E2EBaseSource = sharedRotating{}
)

func (r *rotating) PullOfRun(ctx context.Context, run model.Run) (model.RunPull, bool, error) {
	src, _, err := r.of(ctx, run.Repo)
	if err != nil {
		return model.RunPull{}, false, err
	}
	return src.PullOfRun(ctx, run)
}

func (r *rotating) RunsBefore(ctx context.Context, run model.Run, branch string) ([]model.Run, error) {
	src, _, err := r.of(ctx, run.Repo)
	if err != nil {
		return nil, err
	}
	return src.RunsBefore(ctx, run, branch)
}

func (r *rotating) RunsOf(ctx context.Context, repo, sha string) ([]model.Run, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, err
	}
	return src.RunsOf(ctx, repo, sha)
}

func (r *rotating) ChangedFiles(ctx context.Context, repo string, pull int) ([]string, bool, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	return src.ChangedFiles(ctx, repo, pull)
}
