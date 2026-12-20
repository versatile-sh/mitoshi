package github

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	contextTTL        = 90 * time.Second
	contextCacheLimit = 256
)

var _ model.PRContextSource = (*prSource)(nil)

const prContextQuery = `query($o: String!, $n: String!, $num: Int!) { repository(owner: $o, name: $n) { pullRequest(number: $num) {
reviewDecision mergeable mergeStateStatus
closingIssuesReferences(first: 10) { nodes { number title state url } }
latestReviews(first: 10) { nodes { state author { login } } }
} } }`

type contextEntry struct {
	at  time.Time
	val model.PRContext
}

type contextCache struct {
	mu    sync.Mutex
	items map[string]contextEntry
}

func (c *contextCache) get(key string, now time.Time) (model.PRContext, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok || now.Sub(e.at) > contextTTL {
		return model.PRContext{}, false
	}
	return e.val, true
}

func (c *contextCache) put(key string, v model.PRContext, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items == nil || len(c.items) >= contextCacheLimit {
		c.items = map[string]contextEntry{}
	}
	c.items[key] = contextEntry{at: now, val: v}
}

type gqlPRContext struct {
	Repository *struct {
		PullRequest *struct {
			ReviewDecision          string `json:"reviewDecision"`
			Mergeable               string `json:"mergeable"`
			MergeStateStatus        string `json:"mergeStateStatus"`
			ClosingIssuesReferences struct {
				Nodes []model.PRIssueRef `json:"nodes"`
			} `json:"closingIssuesReferences"`
			LatestReviews struct {
				Nodes []struct {
					State  string `json:"state"`
					Author *struct {
						Login string `json:"login"`
					} `json:"author"`
				} `json:"nodes"`
			} `json:"latestReviews"`
		} `json:"pullRequest"`
	} `json:"repository"`
}

func (p *prSource) PullRequestContext(ctx context.Context, repo string, number int) (model.PRContext, error) {
	if _, err := repoPath(repo); err != nil {
		return model.PRContext{}, err
	}
	key := strings.ToLower(repo) + "#" + strconv.Itoa(number)
	if v, ok := p.ctxs.get(key, p.now()); ok {
		return v, nil
	}
	owner, name, _ := strings.Cut(repo, "/")
	none := model.PRContext{Closing: []model.PRIssueRef{}, Reviews: []model.PRReview{}}
	if p.graphQLOff(owner) {
		return none, nil
	}
	var data gqlPRContext
	_, err := p.c.GraphQL(withOwner(ctx, owner), prContextQuery, map[string]any{"o": owner, "n": name, "num": number}, &data)
	if err != nil {
		var rl *RateLimitError
		if errors.As(err, &rl) || ctx.Err() != nil {
			return model.PRContext{}, err
		}
		p.graphQLFailed(owner, err)
		return none, nil
	}
	if data.Repository == nil || data.Repository.PullRequest == nil {
		return model.PRContext{}, &APIError{Status: 404, Message: "Not Found"}
	}
	g := data.Repository.PullRequest
	out := model.PRContext{
		Available: true, ReviewDecision: g.ReviewDecision, Mergeable: g.Mergeable, MergeState: g.MergeStateStatus,
		Closing: append([]model.PRIssueRef{}, g.ClosingIssuesReferences.Nodes...), Reviews: []model.PRReview{},
	}
	for _, r := range g.LatestReviews.Nodes {
		if r.Author != nil {
			out.Reviews = append(out.Reviews, model.PRReview{Author: r.Author.Login, State: r.State})
		}
	}
	p.ctxs.put(key, out, p.now())
	return out, nil
}
