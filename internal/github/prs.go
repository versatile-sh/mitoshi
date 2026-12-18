package github

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const (
	defaultPRLimit = 30
	maxPRLimit     = 100
	rollupWorkers  = 4
)

type prSource struct {
	c   *Client
	now func() time.Time

	mu  sync.Mutex
	req map[string]requiredEntry
}

// NewPRSource returns the model.PRSource for GitHub backed by c.
func NewPRSource(c *Client) model.PRSource {
	return &prSource{c: c, now: time.Now, req: map[string]requiredEntry{}}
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

func (p *prSource) PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	switch state {
	case "":
		state = model.PRStateOpen
	case model.PRStateOpen, model.PRStateClosed, "all":
	default:
		return nil, errors.New("github: invalid pull request state")
	}
	if limit <= 0 {
		limit = defaultPRLimit
	}
	limit = min(limit, maxPRLimit)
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
