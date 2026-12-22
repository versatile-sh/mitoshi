package mcpapi

import (
	"context"
	"net/url"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func (b *mcpBackend) InterfaceRun(_ context.Context, repo string, id int64, attempt int) (model.UIRunCoverage, error) {
	return e2eRead[model.UIRunCoverage](b, repo, b.s.API.RunInterface, "/api/run/interface", runQuery(repo, id, attempt), rbac.ActionReadRuns)
}

func (b *mcpBackend) InterfaceView(_ context.Context, repo string, id int64, attempt int, view string) (model.UIViewMap, error) {
	q := runQuery(repo, id, attempt)
	q.Set("view", view)
	return e2eRead[model.UIViewMap](b, repo, b.s.API.RunInterfaceView, "/api/run/interface/view", q, rbac.ActionReadRuns)
}

func (b *mcpBackend) InterfaceAccess(_ context.Context, repo string, id int64, attempt int) (model.A11yRun, error) {
	return e2eRead[model.A11yRun](b, repo, b.s.API.RunA11y, "/api/run/a11y", runQuery(repo, id, attempt), rbac.ActionReadRuns)
}

func (b *mcpBackend) InterfacePull(ctx context.Context, repo string, number int) (model.UIPull, error) {
	const path = "/api/pr/interface"
	q := url.Values{"repo": {repo}, "number": {strconv.Itoa(number)}}
	ctx, stop := context.WithTimeout(ctx, pullWait)
	defer stop()
	out, err := e2eRead[model.UIPull](b, repo, b.s.API.PRInterface, path, q, rbac.ActionReadRuns)
	for err == nil && out.Reading > 0 && ctx.Err() == nil {
		out = model.UIPull{}
		err = b.dispatch(b.s.API.PRInterface, path, q, &out)
	}
	return out, err
}

func (b *mcpBackend) InterfaceFleet(_ context.Context, f mcp.InterfaceFilter) (model.UIFleet, error) {
	const path = "/api/interface"
	q := url.Values{}
	for key, v := range map[string]string{"repo": f.Repo, "workflow": f.Workflow, "ref": f.Ref} {
		if v != "" {
			q.Set(key, v)
		}
	}
	windowQuery(q, f.Since, f.Until)
	if f.Repo != "" {
		return e2eRead[model.UIFleet](b, f.Repo, b.s.API.Interface, path, q, rbac.ActionReadRuns)
	}
	var rep model.UIFleet
	if err := b.dispatch(b.s.API.Interface, path, q, &rep); err != nil {
		return model.UIFleet{}, err
	}
	repos := make([]string, 0, len(rep.Repos))
	for _, r := range rep.Repos {
		repos = append(repos, r.Repo)
	}
	b.noteReads(repos)
	return rep, nil
}
