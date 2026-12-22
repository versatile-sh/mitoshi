package mcpapi

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const pullWait = 20 * time.Second

func (b *mcpBackend) E2EComparison(_ context.Context, repo string, id int64, attempt int) (model.E2EComparison, error) {
	return e2eRead[model.E2EComparison](b, repo, b.s.API.RunE2ECompare, "/api/run/e2e/compare", runQuery(repo, id, attempt), rbac.ActionReadRuns)
}

func (b *mcpBackend) E2EPull(_ context.Context, repo string, number int) (model.E2EPullReport, error) {
	const path = "/api/pr/e2e"
	q := url.Values{"repo": {repo}, "number": {strconv.Itoa(number)}}
	until := time.Now().Add(pullWait)
	out, err := e2eRead[model.E2EPullReport](b, repo, b.s.API.PRE2E, path, q, rbac.ActionReadRuns)
	for err == nil && out.Reading+out.Looking > 0 && time.Now().Before(until) {
		out = model.E2EPullReport{}
		err = b.dispatch(b.s.API.PRE2E, path, q, &out)
	}
	return out, err
}
