package mcpapi

import (
	"context"
	"net/url"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func errorQuery(f mcp.E2EErrorFilter) url.Values {
	q := url.Values{"limit": {strconv.Itoa(f.Limit)}}
	for key, v := range map[string]string{"repo": f.Repo, "workflow": f.Workflow, "ref": f.Branch, "error": f.Error} {
		if v != "" {
			q.Set(key, v)
		}
	}
	windowQuery(q, f.Since, f.Until)
	return q
}

func (b *mcpBackend) E2EErrors(_ context.Context, f mcp.E2EErrorFilter) (model.E2EErrors, error) {
	const path = "/api/e2e/errors"
	if f.Repo != "" {
		return e2eRead[model.E2EErrors](b, f.Repo, b.s.API.E2EErrors, path, errorQuery(f), rbac.ActionReadRuns)
	}
	var rep model.E2EErrors
	if err := b.dispatch(b.s.API.E2EErrors, path, errorQuery(f), &rep); err != nil {
		return model.E2EErrors{}, err
	}
	repos := make([]string, 0, len(rep.Errors))
	for _, e := range rep.Errors {
		repos = append(repos, e.Repo)
	}
	b.noteReads(repos)
	return rep, nil
}

func (b *mcpBackend) E2EErrorTests(_ context.Context, f mcp.E2EErrorFilter) (model.E2EErrorTests, error) {
	return e2eRead[model.E2EErrorTests](b, f.Repo, b.s.API.E2EErrorTests, "/api/e2e/errors/tests", errorQuery(f), rbac.ActionReadRuns)
}

func (b *mcpBackend) E2EMachines(_ context.Context, repo string, id int64, attempt int) ([]model.E2EMachines, error) {
	t, err := e2eRead[model.E2ETimeline](b, repo, b.s.API.RunE2ETimeline, "/api/run/e2e/timeline", runQuery(repo, id, attempt), rbac.ActionReadRuns)
	return t.Machines, err
}
