package github

import (
	"context"
	"errors"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	_ model.WorkflowSource     = (*DiagSource)(nil)
	_ model.WorkflowTextSource = (*DiagSource)(nil)
	_ model.RepoWorkflowSource = (*DiagSource)(nil)
)

// WorkflowJobs forwards to the wrapped source so the pipeline graph keeps working behind diagnosis.
func (d *DiagSource) WorkflowJobs(ctx context.Context, run model.Run) ([]model.WorkflowJob, error) {
	ws, ok := d.Source.(model.WorkflowSource)
	if !ok {
		return nil, nil
	}
	return ws.WorkflowJobs(ctx, run)
}

// WorkflowText forwards to the wrapped source so the file of a run can be shown behind diagnosis.
func (d *DiagSource) WorkflowText(ctx context.Context, run model.Run) (string, error) {
	ws, ok := d.Source.(model.WorkflowTextSource)
	if !ok {
		return "", errors.ErrUnsupported
	}
	return ws.WorkflowText(ctx, run)
}

// RepoWorkflows forwards to the wrapped source so the workflows of a repository can be listed behind diagnosis.
func (d *DiagSource) RepoWorkflows(ctx context.Context, repo string) ([]model.RepoWorkflow, error) {
	ws, ok := d.Source.(model.RepoWorkflowSource)
	if !ok {
		return nil, errors.ErrUnsupported
	}
	return ws.RepoWorkflows(ctx, repo)
}
