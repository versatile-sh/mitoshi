package mcpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

var closedFiles = map[int]string{
	http.StatusGone:                  "GitHub has deleted this file",
	http.StatusRequestEntityTooLarge: "the file is over the size this server opens",
	http.StatusUnsupportedMediaType:  "this server cannot read this version of the file",
	http.StatusUnprocessableEntity:   "the file is damaged",
}

func (b *mcpBackend) E2EReplay(_ context.Context, repo string, id int64, attempt int, test string, retry int) (mcp.E2EReplay, error) {
	q := runQuery(repo, id, attempt)
	q.Set("test", test)
	if retry >= 0 {
		q.Set("retry", strconv.Itoa(retry))
	}
	return e2eRead[mcp.E2EReplay](b, repo, b.s.API.RunE2EReplay, "/api/run/e2e/replay", q, rbac.ActionReadRuns, rbac.ActionExport)
}
