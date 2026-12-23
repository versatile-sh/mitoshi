package github

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// PassedOnCommit returns up to most other runs of the workflow of run that passed on the same commit, newest first, each with its jobs.
// It costs one request for the list and one for each run; an error leaves what was read before it.
func (d *DiagSource) PassedOnCommit(ctx context.Context, run model.Run, most int) ([]model.Run, error) {
	runs, err := d.RunsOf(ctx, run.Repo, run.SHA)
	if err != nil {
		return nil, err
	}
	var out []model.Run
	for _, r := range runs {
		if len(out) == most {
			break
		}
		if r.ID == run.ID || r.WorkflowPath != run.WorkflowPath || r.Conclusion != model.ConclusionSuccess {
			continue
		}
		full, err := d.GetRun(WithListed(WithoutDefs(ctx), r), r.Repo, r.ID, r.Attempt)
		if err != nil {
			return out, err
		}
		out = append(out, full)
	}
	return out, nil
}
