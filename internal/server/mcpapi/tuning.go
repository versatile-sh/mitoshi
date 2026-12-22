package mcpapi

import (
	"context"
	"net/url"

	"github.com/versatile-sh/mitoshi/internal/delivery"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

func (b *mcpBackend) ofRepo(repo, since, until string) (url.Values, error) {
	q := url.Values{}
	if repo != "" {
		if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
			return nil, err
		}
		q.Set("repo", repo)
	}
	windowQuery(q, since, until)
	return q, nil
}

func (b *mcpBackend) Tuning(_ context.Context, repo, since, until string) (tuning.Report, error) {
	q, err := b.ofRepo(repo, since, until)
	if err != nil {
		return tuning.Report{}, err
	}
	var rep tuning.Report
	if err := b.dispatch(b.s.API.Tuning, "/api/tuning", q, &rep); err != nil {
		return tuning.Report{}, err
	}
	if repo == "" {
		repos := make([]string, 0, len(rep.Workflows))
		for _, w := range rep.Workflows {
			repos = append(repos, w.Repo)
		}
		b.noteReads(repos)
	}
	return rep, nil
}

func (b *mcpBackend) WhatIf(_ context.Context, repo, workflow string, edits []string, since, until string) (tuning.WhatIf, error) {
	q, err := b.ofRepo(repo, since, until)
	if err != nil {
		return tuning.WhatIf{}, err
	}
	q.Set("workflow", workflow)
	q["edit"] = edits
	var ans tuning.WhatIf
	if err := b.dispatch(b.s.API.WhatIf, "/api/tuning/whatif", q, &ans); err != nil {
		return tuning.WhatIf{}, err
	}
	return ans, nil
}

func (b *mcpBackend) Delivery(_ context.Context, repo, deploy, since, until string) (delivery.Fleet, error) {
	q, err := b.ofRepo(repo, since, until)
	if err != nil {
		return delivery.Fleet{}, err
	}
	if deploy != "" {
		q.Set("deploy", deploy)
	}
	var f delivery.Fleet
	if err := b.dispatch(b.s.API.Delivery, "/api/delivery", q, &f); err != nil {
		return delivery.Fleet{}, err
	}
	if repo == "" {
		repos := make([]string, 0, len(f.Repositories))
		for _, r := range f.Repositories {
			repos = append(repos, r.Repo)
		}
		b.noteReads(repos)
	}
	return f, nil
}
