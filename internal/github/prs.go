package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultPRLimit = 30
	maxPRLimit     = 100
	maxRESTPage    = 1000
	rollupWorkers  = 4
	batchWindow    = 15 * time.Millisecond
	batchTimeout   = 60 * time.Second
	graphQLBackoff = 10 * time.Minute
	graphQLRetry   = time.Minute
	maxGQLOwners   = 256
)

type batchKey struct {
	state string
	limit int
}

type pendingBatch struct {
	repos map[string]struct{}
	done  chan struct{}
	res   map[string]model.PRBatchResult
}

type prSource struct {
	c   *Client
	now func() time.Time

	window time.Duration

	mu      sync.Mutex
	req     map[string]requiredEntry
	waiting map[batchKey]*pendingBatch
	noGQL   map[string]time.Time
	files   filesCache
	ctxs    contextCache
}

// NewPRSource returns the model.PRSource for GitHub backed by c.
func NewPRSource(c *Client) model.PRSource {
	return &prSource{c: c, now: time.Now, window: batchWindow, req: map[string]requiredEntry{}, noGQL: map[string]time.Time{}, waiting: map[batchKey]*pendingBatch{}}
}

type wirePR struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	State     string     `json:"state"`
	Draft     bool       `json:"draft"`
	MergedAt  *time.Time `json:"merged_at"`
	HTMLURL   string     `json:"html_url"`
	UpdatedAt time.Time  `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	ChangedFiles int `json:"changed_files"`
}

func convertPR(repo string, w wirePR) model.PRSummary {
	state := model.PRStateOpen
	switch {
	case w.MergedAt != nil:
		state = model.PRStateMerged
	case w.State == "closed":
		state = model.PRStateClosed
	}
	return model.PRSummary{
		Repo: repo, Number: w.Number, Title: w.Title, Author: w.User.Login, Branch: w.Head.Ref, Base: w.Base.Ref,
		State: state, Draft: w.Draft, URL: w.HTMLURL, UpdatedAt: w.UpdatedAt.UTC(), HeadSHA: w.Head.SHA,
		Checks: model.Rollup(nil),
	}
}

func (p *prSource) withRollup(ctx context.Context, pr *model.PRSummary) error {
	checks, err := p.Checks(ctx, pr.Repo, pr.HeadSHA, pr.Base)
	if err != nil {
		var rl *RateLimitError
		if errors.As(err, &rl) || ctx.Err() != nil {
			return err
		}
		pr.Checks = model.CheckRollup{State: model.RollupUnknown, RequiredFailing: []string{}}
		return nil
	}
	pr.Checks = model.Rollup(checks)
	return nil
}

func normalizePRQuery(state string, limit int) (string, int, error) {
	switch state {
	case "":
		state = model.PRStateOpen
	case model.PRStateOpen, model.PRStateClosed, "all":
	default:
		return "", 0, errors.New("github: invalid pull request state")
	}
	if limit <= 0 {
		limit = defaultPRLimit
	}
	return state, min(limit, maxPRLimit), nil
}

func (p *prSource) PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	r, err := p.firstPage(ctx, repo, state, limit)
	return r.PRs, err
}

func (p *prSource) firstPage(ctx context.Context, repo, state string, limit int) (model.PRBatchResult, error) {
	state, limit, err := normalizePRQuery(state, limit)
	if err != nil {
		return model.PRBatchResult{}, err
	}
	if _, err := repoPath(repo); err != nil {
		return model.PRBatchResult{}, err
	}
	b := p.join(batchKey{state, limit}, repo)
	select {
	case <-b.done:
	case <-ctx.Done():
		return model.PRBatchResult{}, ctx.Err()
	}
	r := b.res[repo]
	return r, r.Err
}

func (p *prSource) PullRequestsPage(ctx context.Context, repo, state string, limit int, cursor string) (model.PRPage, error) {
	var r model.PRBatchResult
	var err error
	if cursor == "" {
		r, err = p.firstPage(ctx, repo, state, limit)
	} else {
		r, err = p.laterPage(ctx, repo, state, limit, cursor)
	}
	if err != nil {
		return model.PRPage{}, err
	}
	return model.PRPage{PRs: r.PRs, HasMore: r.HasMore, Next: r.Next}, nil
}

func (p *prSource) laterPage(ctx context.Context, repo, state string, limit int, cursor string) (model.PRBatchResult, error) {
	state, limit, err := normalizePRQuery(state, limit)
	if err != nil {
		return model.PRBatchResult{}, err
	}
	if _, err := repoPath(repo); err != nil {
		return model.PRBatchResult{}, err
	}
	r := p.batch(ctx, []string{repo}, state, limit, cursor)[repo]
	return r, r.Err
}

func (p *prSource) join(key batchKey, repo string) *pendingBatch {
	p.mu.Lock()
	defer p.mu.Unlock()
	b := p.waiting[key]
	if b == nil {
		b = &pendingBatch{repos: map[string]struct{}{}, done: make(chan struct{})}
		p.waiting[key] = b
		go p.flush(key, b)
	}
	b.repos[repo] = struct{}{}
	return b
}

func (p *prSource) flush(key batchKey, b *pendingBatch) {
	time.Sleep(p.window)
	p.mu.Lock()
	delete(p.waiting, key)
	repos := make([]string, 0, len(b.repos))
	for r := range b.repos {
		repos = append(repos, r)
	}
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), batchTimeout)
	defer cancel()
	b.res = p.PullRequestsBatch(ctx, repos, key.state, key.limit)
	close(b.done)
}

func (p *prSource) pullRequestsREST(ctx context.Context, repo, state string, limit, page int) ([]model.PRSummary, error) {
	root, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	q := url.Values{"state": {state}, "per_page": {strconv.Itoa(limit)}, "page": {strconv.Itoa(page)}, "sort": {"updated"}, "direction": {"desc"}}
	var raw []wirePR
	if err := p.c.GetJSON(ctx, root+"/pulls?"+q.Encode(), &raw); err != nil {
		return nil, err
	}
	out := make([]model.PRSummary, len(raw))
	for i, w := range raw {
		out[i] = convertPR(repo, w)
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, rollupWorkers)
	errs := make([]error, len(out))
	for i := range out {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			errs[i] = p.withRollup(ctx, &out[i])
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p *prSource) readPR(ctx context.Context, repo string, number int) (wirePR, error) {
	root, err := repoPath(repo)
	if err != nil {
		return wirePR{}, err
	}
	var w wirePR
	if err := p.c.GetJSON(ctx, root+"/pulls/"+strconv.Itoa(number), &w); err != nil {
		return wirePR{}, err
	}
	return w, nil
}

func (p *prSource) pullRequest(ctx context.Context, repo string, number int) (model.PRSummary, error) {
	w, err := p.readPR(ctx, repo, number)
	if err != nil {
		return model.PRSummary{}, err
	}
	return convertPR(repo, w), nil
}

func (p *prSource) PullRequest(ctx context.Context, repo string, number int) (model.PRSummary, error) {
	pr, err := p.pullRequest(ctx, repo, number)
	if err != nil {
		return model.PRSummary{}, err
	}
	if err := p.withRollup(ctx, &pr); err != nil {
		return model.PRSummary{}, err
	}
	return pr, nil
}

func (p *prSource) PullRequestDetail(ctx context.Context, repo string, number int) (model.PRSummary, []model.Check, error) {
	pr, err := p.pullRequest(ctx, repo, number)
	if err != nil {
		return model.PRSummary{}, nil, err
	}
	checks, err := p.Checks(ctx, repo, pr.HeadSHA, pr.Base)
	if err != nil {
		return model.PRSummary{}, nil, err
	}
	pr.Checks = model.Rollup(checks)
	return pr, checks, nil
}

const openCountQuery = `query($o: String!, $n: String!) { repository(owner: $o, name: $n) { pullRequests(states: OPEN) { totalCount } } }`

func (p *prSource) openCountGraphQL(ctx context.Context, repo string) (int, bool, error) {
	owner, name, _ := strings.Cut(repo, "/")
	if p.graphQLOff(owner) {
		return 0, false, nil
	}
	var data struct {
		Repository *struct {
			PullRequests struct {
				TotalCount int `json:"totalCount"`
			} `json:"pullRequests"`
		} `json:"repository"`
	}
	_, err := p.c.GraphQL(withOwner(ctx, owner), openCountQuery, map[string]any{"o": owner, "n": name}, &data)
	if err != nil {
		var rl *RateLimitError
		if errors.As(err, &rl) || ctx.Err() != nil {
			return 0, false, err
		}
		p.graphQLFailed(owner, err)
		return 0, false, nil
	}
	if data.Repository == nil {
		return 0, false, nil
	}
	return data.Repository.PullRequests.TotalCount, true, nil
}

func (p *prSource) OpenPRCount(ctx context.Context, repo string) (int, error) {
	root, err := repoPath(repo)
	if err != nil {
		return 0, err
	}
	n, ok, err := p.openCountGraphQL(ctx, repo)
	if err != nil || ok {
		return n, err
	}
	total := 0
	err = p.c.GetPages(ctx, root+"/pulls?state=open&per_page=100", func(body []byte) error {
		var page []struct {
			Number int `json:"number"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding pull requests failed")
		}
		total += len(page)
		return nil
	})
	return total, err
}

func (p *prSource) DefaultBranch(ctx context.Context, repo string) (string, error) {
	root, err := repoPath(repo)
	if err != nil {
		return "", err
	}
	var doc struct {
		DefaultBranch string `json:"default_branch"`
	}
	if err := p.c.GetJSON(ctx, root, &doc); err != nil {
		return "", err
	}
	return doc.DefaultBranch, nil
}

const countsQuery = `query($o: String!, $n: String!) { repository(owner: $o, name: $n) { open: pullRequests(states: OPEN) { totalCount } closed: pullRequests(states: [CLOSED, MERGED]) { totalCount } all: pullRequests { totalCount } } }`

var errCountsUnavailable = errors.New("github: pull request counts unavailable")

type gqlTotal struct {
	TotalCount int `json:"totalCount"`
}

// PRCounts reads the open, closed and all pull request totals of repo in one GraphQL request.
func (p *prSource) PRCounts(ctx context.Context, repo string) (model.PRCounts, error) {
	if _, err := repoPath(repo); err != nil {
		return model.PRCounts{}, err
	}
	owner, name, _ := strings.Cut(repo, "/")
	if p.graphQLOff(owner) {
		return model.PRCounts{}, errCountsUnavailable
	}
	var data struct {
		Repository *struct {
			Open   gqlTotal `json:"open"`
			Closed gqlTotal `json:"closed"`
			All    gqlTotal `json:"all"`
		} `json:"repository"`
	}
	if _, err := p.c.GraphQL(withOwner(ctx, owner), countsQuery, map[string]any{"o": owner, "n": name}, &data); err != nil {
		var rl *RateLimitError
		if !errors.As(err, &rl) && ctx.Err() == nil {
			p.graphQLFailed(owner, err)
		}
		return model.PRCounts{}, err
	}
	if data.Repository == nil {
		return model.PRCounts{}, &APIError{Status: 404, Message: "Not Found"}
	}
	r := data.Repository
	return model.PRCounts{Open: r.Open.TotalCount, Closed: r.Closed.TotalCount, All: r.All.TotalCount}, nil
}
