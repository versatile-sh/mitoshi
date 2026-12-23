package mcpapi

import (
	"context"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/retrieval"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const retrievalSource = "retrieval"

func (b *mcpBackend) retrievalReady(query string) bool {
	if b.tenant == "" || b.s.opt.AI.Retrieval == nil || b.s.API.IndexedLogs() == nil || strings.TrimSpace(query) == "" {
		return false
	}
	for _, t := range api.ParseLogQuery(query) {
		if t.Field != "" || t.Negate {
			return false
		}
	}
	return true
}

func (b *mcpBackend) readableRepos(repo string) ([]string, error) {
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns, rbac.ActionExport); err != nil {
			return nil, err
		}
		if owner, _, _ := strings.Cut(repo, "/"); !strings.EqualFold(owner, b.tenant) {
			return nil, errMCPNotFound
		}
		return []string{repo}, nil
	}
	var repos []string
	for _, r := range b.s.API.ConfigReposIn(b.tenant) {
		if b.s.API.CanDo(b.r, r, rbac.ActionReadRuns, rbac.ActionExport) {
			repos = append(repos, r)
		}
	}
	return repos, nil
}

func (b *mcpBackend) window(since, until string) (time.Time, time.Time, error) {
	now := b.s.now()
	parse := func(v string) (time.Time, error) {
		if v == "" {
			return time.Time{}, nil
		}
		if d, rel := api.RelativeSpan(v); rel {
			return now.Add(-d), nil
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}, mcp.Public("since and until must be an RFC3339 time or a span such as 24h or 7d")
		}
		return t, nil
	}
	s, err := parse(since)
	if err != nil {
		return s, time.Time{}, err
	}
	u, err := parse(until)
	return s, u, err
}

func (b *mcpBackend) retrieveLogs(ctx context.Context, repo, query string, limit int, since, until string) (model.LogSearch, error) {
	repos, err := b.readableRepos(repo)
	if err != nil {
		return model.LogSearch{}, err
	}
	from, to, err := b.window(since, until)
	if err != nil {
		return model.LogSearch{}, err
	}
	res, err := b.s.opt.AI.Retrieval.Search(ctx, retrieval.Query{Tenant: b.tenant, Repos: repos, Text: query, K: limit, Since: from, Until: to})
	if err != nil {
		return model.LogSearch{}, unavailable(ctx, "unavailable")
	}
	lines := make([]model.LogLine, 0, len(res.Hits))
	hitRepos := make([]string, 0, len(res.Hits))
	for _, h := range res.Hits {
		lines = append(lines, model.LogLine{
			T: h.T, Repo: h.Repo, Workflow: h.Workflow, RunID: h.RunID, Attempt: h.Attempt,
			Job: h.Job, JobID: h.JobID, Step: h.Step, Level: h.Level, Text: h.Text,
		})
		hitRepos = append(hitRepos, h.Repo)
	}
	b.noteReads(hitRepos)
	return model.LogSearch{
		Lines: lines, Total: len(lines), Histogram: []model.LogBucket{}, Fields: map[string][]model.FacetValue{},
		Coverage: model.LogCoverage{Source: retrievalSource + ":" + string(res.Mode), RunsScanned: 0},
	}, nil
}
