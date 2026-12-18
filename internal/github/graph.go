package github

import (
	"context"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var _ model.WorkflowSource = (*source)(nil)

func (s *source) WorkflowJobs(ctx context.Context, run model.Run) ([]model.WorkflowJob, error) {
	return s.defs(ctx, run)
}
