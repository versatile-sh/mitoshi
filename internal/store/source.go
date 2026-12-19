package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// ErrRunNotStored reports a run the store has never seen.
var ErrRunNotStored = errors.New("store: run not stored")

const storedHistoryScan = 200

type runSource struct {
	runs     model.RevisionedRuns
	provider string
}

// NewSource returns a model.Source of provider that answers from the stored runs, so any process can build views without asking the provider.
func NewSource(runs model.RevisionedRuns, provider string) model.Source {
	return runSource{runs: runs, provider: provider}
}

func (s runSource) Provider() string { return s.provider }

func (s runSource) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	return s.runs.ListRuns(ctx, repo, opt)
}

func (s runSource) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	r, _, ok, err := s.runs.GetRunRev(ctx, model.RunRef{Provider: s.provider, Repo: repo, ID: id, Attempt: attempt})
	if err != nil {
		return model.Run{}, err
	}
	if !ok {
		return model.Run{}, fmt.Errorf("%w: %s %s", ErrRunNotStored, repo, strconv.FormatInt(id, 10))
	}
	return r, nil
}

func (s runSource) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	if n <= 0 || run.WorkflowPath == "" {
		return nil, nil
	}
	all, err := s.runs.ListRuns(ctx, run.Repo, model.ListOptions{
		Workflow: run.WorkflowPath, Branch: run.Branch, Status: string(model.StatusCompleted), Limit: storedHistoryScan,
	})
	if err != nil {
		return nil, err
	}
	var out []model.Run
	for _, r := range all {
		if len(out) == n {
			break
		}
		if r.ID == run.ID || !r.CreatedAt.Before(run.CreatedAt) || r.Conclusion != model.ConclusionSuccess || len(r.Jobs) == 0 {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}
