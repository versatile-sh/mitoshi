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

func (b *mcpBackend) E2ERuns(_ context.Context, f mcp.E2EFilter) (model.E2EFleet, error) {
	return e2eList(b, f.Repo, b.s.API.E2E, "/api/e2e", e2eQuery(f, nil), func(rep model.E2EFleet) (repos []string) {
		for _, r := range rep.Runs {
			repos = append(repos, r.Repo)
		}
		return repos
	})
}

func runQuery(repo string, id int64, attempt int) url.Values {
	q := url.Values{"repo": {repo}, "id": {strconv.FormatInt(id, 10)}}
	if attempt > 0 {
		q.Set("attempt", strconv.Itoa(attempt))
	}
	return q
}

func e2eRead[T any](b *mcpBackend, repo string, h http.HandlerFunc, path string, q url.Values, actions ...rbac.Action) (T, error) {
	var out, none T
	if err := b.allow(repo, actions...); err != nil {
		return none, err
	}
	if err := b.dispatch(h, path, q, &out); err != nil {
		return none, err
	}
	return out, nil
}

func (b *mcpBackend) E2ERun(_ context.Context, repo string, id int64, attempt int) (model.E2ERunReport, error) {
	q := runQuery(repo, id, attempt)
	q.Set("tests", "all")
	return e2eRead[model.E2ERunReport](b, repo, b.s.API.RunE2E, "/api/run/e2e", q, rbac.ActionReadRuns)
}

func (b *mcpBackend) E2ETest(_ context.Context, repo string, id int64, attempt int, test string) (model.E2ETestDetail, error) {
	q := runQuery(repo, id, attempt)
	q.Set("test", test)
	return e2eRead[model.E2ETestDetail](b, repo, b.s.API.RunE2ETest, "/api/run/e2e/test", q, rbac.ActionReadRuns, rbac.ActionExport)
}

func (b *mcpBackend) E2EHistory(_ context.Context, repo, test string) (model.E2EHistory, error) {
	return e2eRead[model.E2EHistory](b, repo, b.s.API.E2EHistory, "/api/e2e/history", url.Values{"repo": {repo}, "test": {test}}, rbac.ActionReadRuns)
}
