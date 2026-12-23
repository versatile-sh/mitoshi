package github

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const heldCheckPages = 10

func (c *Client) heldJSON(ctx context.Context, path string, v any) (next string, ok bool) {
	u, err := c.resolve(path)
	if err != nil {
		return "", false
	}
	e, hit := c.lookup(ctx, u)
	return e.next, hit && e.refused == nil && json.Unmarshal(e.body, v) == nil
}

// HeldPullRequest returns what is kept of one pull request and of the checks of its head commit: from their own answers, or from the first page of a list that named it.
// It never asks GitHub, so both can be old.
func (p *prSource) HeldPullRequest(ctx context.Context, repo string, number int) (model.PRSummary, []model.Check, bool) {
	root, err := repoPath(repo)
	if err != nil || number <= 0 {
		return model.PRSummary{}, nil, false
	}
	pr, ok := p.heldPull(ctx, root, repo, number)
	if !ok {
		return model.PRSummary{}, nil, false
	}
	return pr, p.heldChecks(ctx, root, pr.HeadSHA), true
}

func (p *prSource) heldPull(ctx context.Context, root, repo string, number int) (pr model.PRSummary, ok bool) {
	var w wirePR
	if _, ok = p.c.heldJSON(ctx, root+"/pulls/"+strconv.Itoa(number), &w); ok {
		pr = convertPR(repo, w)
	}
	for _, state := range []string{model.PRStateOpen, model.PRStateClosed, "all"} {
		for _, limit := range []int{maxPRLimit, defaultPRLimit} {
			_, page, _ := heldValue[model.PRPage](ctx, p.c, keptPrefix+pageKey(repo, state, limit, ""))
			for _, one := range page.PRs {
				if one.Number == number && (!ok || one.UpdatedAt.After(pr.UpdatedAt)) {
					pr, ok = one, true
				}
			}
		}
	}
	return pr, ok
}

func (p *prSource) heldChecks(ctx context.Context, root, sha string) (out []model.Check) {
	if !shaPattern.MatchString(sha) {
		return nil
	}
	now, next := p.now(), root+"/commits/"+url.PathEscape(sha)+"/check-runs?per_page=100"
	for pages := 0; next != "" && pages < heldCheckPages; pages++ {
		var page struct {
			CheckRuns []wireCheck `json:"check_runs"`
		}
		var ok bool
		if next, ok = p.c.heldJSON(ctx, next, &page); !ok {
			break
		}
		out = append(out, convertChecks(page.CheckRuns, now)...)
	}
	return out
}
