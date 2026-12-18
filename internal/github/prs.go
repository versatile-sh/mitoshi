package github

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultPRLimit = 30
	maxPRLimit     = 100
	rollupWorkers  = 4
	batchWindow    = 15 * time.Millisecond
	batchTimeout   = 60 * time.Second
	graphQLBackoff = 10 * time.Minute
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
	noGQL   time.Time
}

// NewPRSource returns the model.PRSource for GitHub backed by c.
func NewPRSource(c *Client) model.PRSource {
	return &prSource{c: c, now: time.Now, window: batchWindow, req: map[string]requiredEntry{}, waiting: map[batchKey]*pendingBatch{}}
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
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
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
	state, limit, err := normalizePRQuery(state, limit)
	if err != nil {
		return nil, err
	}
	if _, err := repoPath(repo); err != nil {
		return nil, err
	}
	b := p.join(batchKey{state, limit}, repo)
	select {
	case <-b.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	r := b.res[repo]
	return r.PRs, r.Err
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

func (p *prSource) pullRequestsREST(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	root, err := repoPath(repo)
	if err != nil {
		return nil, err
	}
	q := url.Values{"state": {state}, "per_page": {strconv.Itoa(limit)}, "sort": {"updated"}, "direction": {"desc"}}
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

func (p *prSource) PullRequest(ctx context.Context, repo string, number int) (model.PRSummary, error) {
	root, err := repoPath(repo)
	if err != nil {
		return model.PRSummary{}, err
	}
	var w wirePR
	if err := p.c.GetJSON(ctx, root+"/pulls/"+strconv.Itoa(number), &w); err != nil {
		return model.PRSummary{}, err
	}
	pr := convertPR(repo, w)
	if err := p.withRollup(ctx, &pr); err != nil {
		return model.PRSummary{}, err
	}
	return pr, nil
}

func (p *prSource) OpenPRCount(ctx context.Context, repo string) (int, error) {
	root, err := repoPath(repo)
	if err != nil {
		return 0, err
	}
	var list []struct {
		Number int `json:"number"`
	}
	if err := p.c.GetJSON(ctx, root+"/pulls?state=open&per_page=100", &list); err != nil {
		return 0, err
	}
	return len(list), nil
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
