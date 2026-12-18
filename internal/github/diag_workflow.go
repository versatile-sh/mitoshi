package github

import (
	"context"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// WorkflowJobs forwards to the wrapped source so the pipeline graph keeps working behind diagnosis.
func (d *DiagSource) WorkflowJobs(ctx context.Context, run model.Run) ([]model.WorkflowJob, error) {
	ws, ok := d.Source.(model.WorkflowSource)
	if !ok {
		return nil, nil
	}
	return ws.WorkflowJobs(ctx, run)
}
