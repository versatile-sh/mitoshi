package github

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxFactPages = 3

var _ model.DeliverySource = (*DiagSource)(nil)

const factsQuery = `query($owner: String!, $name: String!, $pulls: String, $deploys: String, $withPulls: Boolean!, $withDeploys: Boolean!) {
  rateLimit { cost remaining resetAt }
  repository(owner: $owner, name: $name) {
    defaultBranchRef { name }
    pullRequests(first: 100, after: $pulls, states: [MERGED], orderBy: {field: UPDATED_AT, direction: DESC}) @include(if: $withPulls) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number title url baseRefName headRefName createdAt mergedAt updatedAt
        author { login }
        mergeCommit { oid }
        commits(first: 1) { nodes { commit { authoredDate } } }
        files(first: 50) { totalCount nodes { path } }
      }
    }
    deployments(first: 100, after: $deploys, orderBy: {field: CREATED_AT, direction: DESC}) @include(if: $withDeploys) {
      pageInfo { hasNextPage endCursor }
      nodes {
        databaseId environment commitOid createdAt
        ref { name }
        latestStatus { logUrl environmentUrl }
        statuses(first: 10) { nodes { state createdAt } }
      }
    }
  }
}`

type gqlPage struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type gqlMerged struct {
	Number      int        `json:"number"`
	Title       string     `json:"title"`
	URL         string     `json:"url"`
	BaseRefName string     `json:"baseRefName"`
	HeadRefName string     `json:"headRefName"`
	CreatedAt   time.Time  `json:"createdAt"`
	MergedAt    *time.Time `json:"mergedAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Author      *struct {
		Login string `json:"login"`
	} `json:"author"`
	MergeCommit *struct {
		OID string `json:"oid"`
	} `json:"mergeCommit"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				AuthoredDate time.Time `json:"authoredDate"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
	Files *struct {
		Total int `json:"totalCount"`
		Nodes []struct {
			Path string `json:"path"`
		} `json:"nodes"`
	} `json:"files"`
}

type gqlDeployment struct {
	ID          int64     `json:"databaseId"`
	Environment string    `json:"environment"`
	CommitOID   string    `json:"commitOid"`
	CreatedAt   time.Time `json:"createdAt"`
	Ref         *struct {
		Name string `json:"name"`
	} `json:"ref"`
	LatestStatus *struct {
		LogURL string `json:"logUrl"`
		EnvURL string `json:"environmentUrl"`
	} `json:"latestStatus"`
	Statuses *struct {
		Nodes []struct {
			State     string    `json:"state"`
			CreatedAt time.Time `json:"createdAt"`
		} `json:"nodes"`
	} `json:"statuses"`
}

type gqlFacts struct {
	Repository *struct {
		DefaultBranchRef *struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
		PullRequests *struct {
			PageInfo gqlPage     `json:"pageInfo"`
			Nodes    []gqlMerged `json:"nodes"`
		} `json:"pullRequests"`
		Deployments *struct {
			PageInfo gqlPage         `json:"pageInfo"`
			Nodes    []gqlDeployment `json:"nodes"`
		} `json:"deployments"`
	} `json:"repository"`
}

func (g gqlMerged) pull() model.MergedPull {
	p := model.MergedPull{Number: g.Number, Title: g.Title, URL: g.URL, Base: g.BaseRefName, Head: g.HeadRefName, CreatedAt: g.CreatedAt, MergedAt: *g.MergedAt}
	if g.Author != nil {
		p.Author = g.Author.Login
	}
	if g.MergeCommit != nil {
		p.MergeSHA = g.MergeCommit.OID
	}
	if len(g.Commits.Nodes) > 0 && !g.Commits.Nodes[0].Commit.AuthoredDate.IsZero() {
		p.FirstCommitAt = &g.Commits.Nodes[0].Commit.AuthoredDate
	}
	if g.Files != nil {
		p.FileCount = g.Files.Total
		for _, f := range g.Files.Nodes {
			p.Files = append(p.Files, f.Path)
		}
	}
	return p
}

func (g gqlDeployment) deployment() model.Deployment {
	d := model.Deployment{ID: g.ID, Environment: g.Environment, SHA: g.CommitOID, CreatedAt: g.CreatedAt}
	if g.Ref != nil {
		d.Ref = g.Ref.Name
	}
	if g.LatestStatus != nil {
		d.URL = g.LatestStatus.LogURL
		if d.URL == "" {
			d.URL = g.LatestStatus.EnvURL
		}
	}
	if g.Statuses != nil {
		for _, s := range g.Statuses.Nodes {
			d.States = append(d.States, model.DeployState{State: strings.ToLower(s.State), At: s.CreatedAt})
		}
	}
	slices.SortStableFunc(d.States, func(a, b model.DeployState) int { return a.At.Compare(b.At) })
	return d
}

// DeliveryFacts reads the pull requests merged and the deployments made since a time with one GraphQL query of a few points, and at most three pages of each.
func (d *DiagSource) DeliveryFacts(ctx context.Context, repo string, since time.Time) (model.DeliveryFacts, error) {
	if _, err := repoPath(repo); err != nil {
		return model.DeliveryFacts{}, err
	}
	owner, name, _ := strings.Cut(repo, "/")
	vars := map[string]any{"owner": owner, "name": name, "withPulls": true, "withDeploys": true}
	var out model.DeliveryFacts
	for page := 1; vars["withPulls"] == true || vars["withDeploys"] == true; page++ {
		var g gqlFacts
		if _, err := d.c.GraphQL(ctx, factsQuery, vars, &g); err != nil {
			return model.DeliveryFacts{}, err
		}
		if g.Repository == nil {
			return model.DeliveryFacts{}, &APIError{Status: 404, Message: "the repository was not found"}
		}
		if b := g.Repository.DefaultBranchRef; b != nil {
			out.DefaultBranch = b.Name
		}
		if vars["withPulls"] == true {
			vars["pulls"], vars["withPulls"] = addPulls(&out, g, since, page)
		}
		if vars["withDeploys"] == true {
			vars["deploys"], vars["withDeploys"] = addDeployments(&out, g, since, page)
		}
	}
	slices.SortStableFunc(out.Pulls, func(a, b model.MergedPull) int { return b.MergedAt.Compare(a.MergedAt) })
	return out, nil
}

func addPulls(out *model.DeliveryFacts, g gqlFacts, since time.Time, page int) (cursor string, more bool) {
	list := g.Repository.PullRequests
	if list == nil {
		return "", false
	}
	for _, p := range list.Nodes {
		if p.UpdatedAt.Before(since) {
			return "", false
		}
		if p.MergedAt != nil && !p.MergedAt.Before(since) {
			out.Pulls = append(out.Pulls, p.pull())
		}
	}
	if !list.PageInfo.HasNextPage || len(list.Nodes) == 0 {
		return "", false
	}
	if page >= maxFactPages {
		out.PullsFrom = list.Nodes[len(list.Nodes)-1].UpdatedAt
		return "", false
	}
	return list.PageInfo.EndCursor, true
}

func addDeployments(out *model.DeliveryFacts, g gqlFacts, since time.Time, page int) (cursor string, more bool) {
	list := g.Repository.Deployments
	if list == nil {
		out.DeploymentsUnread = true
		return "", false
	}
	for _, d := range list.Nodes {
		if d.CreatedAt.Before(since) {
			return "", false
		}
		out.Deployments = append(out.Deployments, d.deployment())
	}
	if !list.PageInfo.HasNextPage || len(list.Nodes) == 0 {
		return "", false
	}
	if page >= maxFactPages {
		out.DeploymentsFrom = list.Nodes[len(list.Nodes)-1].CreatedAt
		return "", false
	}
	return list.PageInfo.EndCursor, true
}
