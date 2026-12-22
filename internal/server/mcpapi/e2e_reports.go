package mcpapi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func e2eQuery(f mcp.E2EFilter, more map[string]string) url.Values {
	q := url.Values{"limit": {strconv.Itoa(f.Limit)}}
	for _, values := range []map[string]string{more, {
		"repo": f.Repo, "workflow": f.Workflow, "ref": f.Ref, "branch": f.Branch, "framework": f.Framework, "project": f.Project, "tag": f.Tag, "os": f.OS, "actor": f.Actor,
	}} {
		for key, v := range values {
			if v != "" {
				q.Set(key, v)
			}
		}
	}
	windowQuery(q, f.Since, f.Until)
	return q
}

func e2eList[T any](b *mcpBackend, repo string, h http.HandlerFunc, path string, q url.Values, repos func(T) []string) (T, error) {
	if repo != "" {
		return e2eRead[T](b, repo, h, path, q, rbac.ActionReadRuns)
	}
	var out, none T
	if err := b.dispatch(h, path, q, &out); err != nil {
		return none, err
	}
	b.noteReads(repos(out))
	return out, nil
}

func errorQuery(f mcp.E2EErrorFilter) url.Values {
	return e2eQuery(f.E2EFilter, map[string]string{"error": f.Error})
}

func (b *mcpBackend) E2ETests(_ context.Context, f mcp.E2ETestFilter) (model.E2ETests, error) {
	q := e2eQuery(f.E2EFilter, map[string]string{"sort": f.Sort, "severity": f.Severity, "q": f.Text})
	return e2eList(b, f.Repo, b.s.API.E2ETests, "/api/e2e/tests", q, func(rep model.E2ETests) (repos []string) {
		for _, t := range rep.Tests {
			repos = append(repos, t.Repo)
		}
		return repos
	})
}

func (b *mcpBackend) E2ECauses(_ context.Context, repo string, id int64, attempt int) (model.E2ECauses, error) {
	return e2eRead[model.E2ECauses](b, repo, b.s.API.RunE2ECauses, "/api/run/e2e/causes", runQuery(repo, id, attempt), rbac.ActionReadRuns, rbac.ActionExport)
}

func (b *mcpBackend) E2EErrors(_ context.Context, f mcp.E2EErrorFilter) (model.E2EErrors, error) {
	return e2eList(b, f.Repo, b.s.API.E2EErrors, "/api/e2e/errors", errorQuery(f), func(rep model.E2EErrors) (repos []string) {
		for _, e := range rep.Errors {
			repos = append(repos, e.Repo)
		}
		return repos
	})
}

func (b *mcpBackend) E2EErrorTests(_ context.Context, f mcp.E2EErrorFilter) (model.E2EErrorTests, error) {
	return e2eRead[model.E2EErrorTests](b, f.Repo, b.s.API.E2EErrorTests, "/api/e2e/errors/tests", errorQuery(f), rbac.ActionReadRuns)
}

func (b *mcpBackend) E2EMachines(_ context.Context, repo string, id int64, attempt int) ([]model.E2EMachines, error) {
	t, err := e2eRead[model.E2ETimeline](b, repo, b.s.API.RunE2ETimeline, "/api/run/e2e/timeline", runQuery(repo, id, attempt), rbac.ActionReadRuns)
	return t.Machines, err
}
