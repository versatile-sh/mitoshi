package server

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ model.WorkflowTextSource = (*rotating)(nil)
	_ model.RepoWorkflowSource = (*rotating)(nil)
)

func (r *rotating) WorkflowText(ctx context.Context, run model.Run) (string, error) {
	src, _, err := r.of(ctx, run.Repo)
	if err != nil {
		return "", err
	}
	return src.WorkflowText(ctx, run)
}

func (r *rotating) RepoWorkflows(ctx context.Context, repo string) ([]model.RepoWorkflow, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, err
	}
	return src.RepoWorkflows(ctx, repo)
}
