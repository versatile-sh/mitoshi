package github

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

const viewerReposPath = "/user/repos?affiliation=owner,collaborator,organization_member&sort=pushed&per_page=100"

var errEnough = errors.New("github: enough repositories")

// ViewerRepo is one repository the token's user can see.
type ViewerRepo struct {
	FullName string `json:"full_name"`
	Archived bool   `json:"archived"`
	Disabled bool   `json:"disabled"`

	PushedAt time.Time `json:"pushed_at"`
}

// ViewerRepos lists the repositories the token's user owns, collaborates on or reaches through an organization, most recently pushed first.
// It stops after limit repositories (0 means no limit) and reports whether more were left.
func (c *Client) ViewerRepos(ctx context.Context, limit int) ([]ViewerRepo, bool, error) {
	var out []ViewerRepo
	more := false
	err := c.GetPages(ctx, viewerReposPath, func(body []byte) error {
		var page []ViewerRepo
		if err := json.Unmarshal(body, &page); err != nil {
			return errors.New("github: decoding response failed")
		}
		for _, r := range page {
			if limit > 0 && len(out) >= limit {
				more = true
				return errEnough
			}
			out = append(out, r)
		}
		return nil
	})
	if err != nil && !errors.Is(err, errEnough) {
		return nil, false, err
	}
	return out, more, nil
}
