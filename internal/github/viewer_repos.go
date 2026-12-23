package github

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"
)

const (
	viewerReposPath = viewerPath + "?affiliation=owner,collaborator,organization_member&sort=pushed&per_page=100"
	firstPages      = 2
)

// ViewerRepo is one repository the token's user can see.
type ViewerRepo struct {
	FullName string `json:"full_name"`
	Archived bool   `json:"archived"`
	Disabled bool   `json:"disabled"`

	PushedAt time.Time `json:"pushed_at"`
}

func (c *Client) viewerRepoPage(ctx context.Context, path string) (repos []ViewerRepo, next string, err error) {
	body, next, err := c.getBody(ctx, path)
	if err != nil {
		return nil, "", err
	}
	if json.Unmarshal(body, &repos) != nil {
		return nil, "", errors.New("github: decoding response failed")
	}
	return repos, next, nil
}

// ViewerRepos lists the repositories the token's user owns, collaborates on or reaches through an organization, most recently pushed first.
// It reads the first two pages at the same time, stops after limit repositories (0 means no limit) and reports whether more were left.
func (c *Client) ViewerRepos(ctx context.Context, limit int) ([]ViewerRepo, bool, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var first [firstPages][]ViewerRepo
	var links [firstPages]string
	var wg sync.WaitGroup
	for i := range first {
		wg.Go(func() {
			var err error
			if first[i], links[i], err = c.viewerRepoPage(ctx, viewerReposPath+"&page="+strconv.Itoa(i+1)); err != nil {
				stop(err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, false, err
	}
	out, next := append(first[0], first[1]...), links[1]
	for pages := firstPages; next != "" && pages < maxPages && (limit <= 0 || len(out) < limit); pages++ {
		page, link, err := c.viewerRepoPage(ctx, next)
		if err != nil {
			return nil, false, err
		}
		out, next = append(out, page...), link
	}
	if limit > 0 && len(out) > limit {
		return out[:limit], true, nil
	}
	return out, next != "", nil
}
