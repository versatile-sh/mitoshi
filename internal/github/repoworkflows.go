package github

import (
	"context"
	"net/url"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var _ model.RepoWorkflowSource = (*source)(nil)

// RepoWorkflows reads the workflows of a repository in one ETag-cached request.
func (s *source) RepoWorkflows(ctx context.Context, repo string) ([]model.RepoWorkflow, error) {
	root, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Workflows []struct {
			ID    int64  `json:"id"`
			Name  string `json:"name"`
			Path  string `json:"path"`
			State string `json:"state"`
		} `json:"workflows"`
	}
	q := url.Values{"per_page": {"100"}}
	if err := s.c.GetJSON(ctx, root+"/actions/workflows?"+q.Encode(), &raw); err != nil {
		return nil, err
	}
	out := make([]model.RepoWorkflow, 0, len(raw.Workflows))
	for _, w := range raw.Workflows {
		out = append(out, model.RepoWorkflow{ID: w.ID, Name: w.Name, Path: w.Path, State: w.State, Disabled: w.State != "active" && !strings.HasPrefix(w.State, "deleted")})
	}
	return out, nil
}
