package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	graphQLRepoChunk = 10
	restPrefix       = "rest:"
)

var errInvalidCursor = errors.New("github: invalid pull request cursor")

var (
	_ model.PRBatchSource = (*prSource)(nil)
	_ model.PRPageSource  = (*prSource)(nil)
	_ model.PRCountSource = (*prSource)(nil)
)

const (
	namedChecks = `contexts(first: 100) {
      pageInfo { hasNextPage }
      nodes { __typename ... on CheckRun { name status conclusion } }
    }`
	countedChecks = `contexts(first: 1) { checkRunCountsByState { state count } }`
)

const prFragment = `fragment prs on PullRequestConnection {
  pageInfo { hasNextPage endCursor }
  nodes {
    number title state isDraft mergedAt url createdAt updatedAt reviewDecision mergeable
    author { login }
    headRefName headRefOid baseRefName
    commits(last: 1) { nodes { commit { statusCheckRollup { %s } } } }
  }
}`

type prQuery struct {
	state, after, checks string
	limit                int
}

type gqlCheck struct {
	Typename   string `json:"__typename"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

type gqlCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

type gqlContexts struct {
	PageInfo struct {
		HasNextPage bool `json:"hasNextPage"`
	} `json:"pageInfo"`
	Nodes  []gqlCheck `json:"nodes"`
	Counts []gqlCount `json:"checkRunCountsByState"`
}

type gqlPR struct {
	Number         int        `json:"number"`
	Title          string     `json:"title"`
	State          string     `json:"state"`
	IsDraft        bool       `json:"isDraft"`
	MergedAt       *time.Time `json:"mergedAt"`
	URL            string     `json:"url"`
	CreatedAt      *time.Time `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	ReviewDecision string     `json:"reviewDecision"`
	Mergeable      string     `json:"mergeable"`
	Author         *struct {
		Login string `json:"login"`
	} `json:"author"`
	HeadRefName string `json:"headRefName"`
	HeadRefOid  string `json:"headRefOid"`
	BaseRefName string `json:"baseRefName"`
	Commits     struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *struct {
					Contexts gqlContexts `json:"contexts"`
				} `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

type gqlRepo struct {
	PullRequests struct {
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []gqlPR `json:"nodes"`
	} `json:"pullRequests"`
}

func graphQLStates(state string) []string {
	switch state {
	case model.PRStateClosed:
		return []string{"CLOSED", "MERGED"}
	case "all":
		return []string{"OPEN", "CLOSED", "MERGED"}
	}
	return []string{"OPEN"}
}

func buildPRQuery(repos []string, ask prQuery) (string, map[string]any) {
	vars := map[string]any{"limit": ask.limit, "states": graphQLStates(ask.state)}
	if ask.after != "" {
		vars["after"] = ask.after
	}
	var decl, body strings.Builder
	for i, repo := range repos {
		owner, name, _ := strings.Cut(repo, "/")
		fmt.Fprintf(&decl, "$o%d: String!, $n%d: String!, ", i, i)
		fmt.Fprintf(&body, "r%d: repository(owner: $o%d, name: $n%d) { pullRequests(first: $limit, after: $after, states: $states, orderBy: {field: UPDATED_AT, direction: DESC}) { ...prs } }\n", i, i, i)
		vars[fmt.Sprintf("o%d", i)] = owner
		vars[fmt.Sprintf("n%d", i)] = name
	}
	q := "query(" + decl.String() + "$limit: Int!, $after: String, $states: [PullRequestState!]) {\nrateLimit { cost remaining resetAt }\n" + body.String() + "}\n" + fmt.Sprintf(prFragment, ask.checks)
	return q, vars
}

func (g gqlPR) wire() wirePR {
	w := wirePR{
		Number: g.Number, Title: g.Title, State: strings.ToLower(g.State), Draft: g.IsDraft, MergedAt: g.MergedAt,
		HTMLURL: g.URL, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
	if g.Author != nil {
		w.User.Login = g.Author.Login
	}
	w.Head.Ref, w.Head.SHA, w.Base.Ref = g.HeadRefName, g.HeadRefOid, g.BaseRefName
	return w
}

func (p *prSource) PullRequestsBatch(ctx context.Context, repos []string, state string, limit int) map[string]model.PRBatchResult {
	return p.batch(ctx, repos, state, limit, "")
}

func (p *prSource) batch(ctx context.Context, repos []string, state string, limit int, after string) map[string]model.PRBatchResult {
	out := make(map[string]model.PRBatchResult, len(repos))
	state, limit, qerr := normalizePRQuery(state, limit)
	var valid []string
	for _, r := range repos {
		if _, seen := out[r]; seen {
			continue
		}
		err := qerr
		if err == nil {
			_, err = repoPath(r)
		}
		out[r] = model.PRBatchResult{Err: err}
		if err == nil {
			valid = append(valid, r)
		}
	}
	slices.Sort(valid)
	byOwner := map[string][]string{}
	var owners []string
	for _, r := range valid {
		owner, _, _ := strings.Cut(r, "/")
		owner = strings.ToLower(owner)
		if _, ok := byOwner[owner]; !ok {
			owners = append(owners, owner)
		}
		byOwner[owner] = append(byOwner[owner], r)
	}
	for _, owner := range owners {
		for chunk := range slices.Chunk(byOwner[owner], graphQLRepoChunk) {
			p.graphQLChunk(ctx, owner, chunk, state, limit, after, out)
		}
	}
	return out
}

func (p *prSource) graphQLOff(owner string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now().Before(p.noGQL[strings.ToLower(owner)])
}

func (p *prSource) graphQLFailed(owner string, err error) {
	wait := graphQLRetry
	var api *APIError
	if errors.As(err, &api) && (api.Status == http.StatusUnauthorized || api.Status == http.StatusForbidden || api.Status == http.StatusNotFound) {
		wait = graphQLBackoff
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.noGQL) >= maxGQLOwners {
		clear(p.noGQL)
	}
	p.noGQL[strings.ToLower(owner)] = p.now().Add(wait)
}

func (p *prSource) graphQLChunk(ctx context.Context, owner string, repos []string, state string, limit int, after string, out map[string]model.PRBatchResult) {
	if p.graphQLOff(owner) || strings.HasPrefix(after, restPrefix) {
		p.restChunk(ctx, repos, state, limit, after, out)
		return
	}
	query, vars := buildPRQuery(repos, prQuery{state: state, limit: limit, after: after, checks: p.checksOf(repos, state)})
	var data map[string]json.RawMessage
	_, err := p.c.GraphQL(withOwner(ctx, owner), query, vars, &data)
	if err != nil {
		var rl *RateLimitError
		if errors.As(err, &rl) || ctx.Err() != nil {
			for _, r := range repos {
				out[r] = model.PRBatchResult{Err: err}
			}
			return
		}
		p.graphQLFailed(owner, err)
		p.restChunk(ctx, repos, state, limit, after, out)
		return
	}
	for i, repo := range repos {
		raw := data[fmt.Sprintf("r%d", i)]
		if len(raw) == 0 || string(raw) == "null" {
			out[repo] = model.PRBatchResult{Err: &APIError{Status: 404, Message: "Not Found"}}
			continue
		}
		var gr gqlRepo
		if err := json.Unmarshal(raw, &gr); err != nil {
			out[repo] = model.PRBatchResult{Err: errors.New("github: decoding response failed")}
			continue
		}
		prs, err := p.convertGraphQL(ctx, repo, gr.PullRequests.Nodes)
		out[repo] = model.PRBatchResult{PRs: prs, Next: gr.PullRequests.PageInfo.EndCursor, HasMore: gr.PullRequests.PageInfo.HasNextPage, Err: err}
	}
}

func (p *prSource) checksOf(repos []string, state string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	hasSampler := func(repo string) bool { return p.sampled[strings.ToLower(repo)] }
	if state != model.PRStateClosed || slices.ContainsFunc(repos, hasSampler) {
		return namedChecks
	}
	return countedChecks
}

func (p *prSource) restChunk(ctx context.Context, repos []string, state string, limit int, after string, out map[string]model.PRBatchResult) {
	page := 1
	if after != "" {
		n, ok := restPage(after)
		if !ok {
			for _, r := range repos {
				out[r] = model.PRBatchResult{Err: errInvalidCursor}
			}
			return
		}
		page = n
	}
	for _, r := range repos {
		prs, err := p.pullRequestsREST(ctx, r, state, limit, page)
		res := model.PRBatchResult{PRs: prs, Err: err}
		if err == nil && len(prs) == limit {
			res.HasMore, res.Next = true, restPrefix+strconv.Itoa(page+1)
		}
		out[r] = res
	}
}

func (p *prSource) convertGraphQL(ctx context.Context, repo string, nodes []gqlPR) ([]model.PRSummary, error) {
	out := make([]model.PRSummary, len(nodes))
	for i, n := range nodes {
		pr := convertPR(repo, n.wire())
		pr.ReviewDecision, pr.Mergeable = cmp.Or(n.ReviewDecision, model.ReviewNone), n.Mergeable
		if slices.ContainsFunc(n.contexts().Nodes, gqlCheck.isSampler) {
			p.mu.Lock()
			p.sampled[strings.ToLower(repo)] = true
			p.mu.Unlock()
		}
		checks, complete := graphQLChecks(n)
		if !complete {
			if err := p.withRollup(ctx, &pr); err != nil {
				return nil, err
			}
			out[i] = pr
			continue
		}
		if pr.State == model.PRStateOpen {
			model.MarkRequired(checks, p.required(ctx, repo, pr.Base))
		}
		pr.Checks = model.Rollup(checks)
		out[i] = pr
	}
	return out, nil
}

func (g gqlPR) contexts() gqlContexts {
	if len(g.Commits.Nodes) == 0 || g.Commits.Nodes[0].Commit.StatusCheckRollup == nil {
		return gqlContexts{}
	}
	return g.Commits.Nodes[0].Commit.StatusCheckRollup.Contexts
}

func (g gqlCheck) isSampler() bool { return strings.HasPrefix(g.Name, samplerPrefix) }

func checkIn(state string) model.Check {
	switch state = strings.ToLower(state); state {
	case "in_progress", "queued", "waiting", "pending":
		return model.Check{Status: normalizeCheckStatus(state)}
	}
	return model.Check{Status: model.StatusCompleted, Conclusion: model.Conclusion(state)}
}

func graphQLChecks(n gqlPR) ([]model.Check, bool) {
	ctxs := n.contexts()
	if ctxs.PageInfo.HasNextPage {
		return nil, false
	}
	checks := []model.Check{}
	for _, c := range ctxs.Counts {
		checks = append(checks, slices.Repeat([]model.Check{checkIn(c.State)}, c.Count)...)
	}
	for _, g := range ctxs.Nodes {
		if g.Typename != "CheckRun" || g.isSampler() {
			continue
		}
		checks = append(checks, model.Check{Name: g.Name, Status: normalizeCheckStatus(strings.ToLower(g.Status)), Conclusion: model.Conclusion(strings.ToLower(g.Conclusion))})
	}
	return checks, true
}

func restPage(cursor string) (int, bool) {
	rest, ok := strings.CutPrefix(cursor, restPrefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n >= 2 && n <= maxRESTPage
}
