package model

import "context"

// WorkflowTextSource returns the raw text of the workflow file of a run at its commit.
type WorkflowTextSource interface {
	WorkflowText(ctx context.Context, run Run) (string, error)
}
