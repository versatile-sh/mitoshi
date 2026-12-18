package report

import (
	"context"
	"fmt"
	"strings"
)

// Marker is the first line of the pull request comment this tool owns.
const Marker = "<!-- versatile-actions -->"

const maxCommentPages = 5

type ghAPI interface {
	GetJSON(ctx context.Context, path string, v any) error
	Send(ctx context.Context, method, path string, body, v any) error
}

type pullRef struct {
	Number int `json:"number"`
}

type commentRef struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
}

func upsertComments(ctx context.Context, api ghAPI, repo, sha, markdown string) error {
	var pulls []pullRef
	if err := api.GetJSON(ctx, fmt.Sprintf("/repos/%s/commits/%s/pulls", repo, sha), &pulls); err != nil {
		return fmt.Errorf("list pull requests: %w", err)
	}
	body := Marker + "\n" + markdown
	for _, p := range pulls {
		if err := upsertOne(ctx, api, repo, p.Number, body); err != nil {
			return err
		}
	}
	return nil
}

func upsertOne(ctx context.Context, api ghAPI, repo string, number int, body string) error {
	for page := 1; page <= maxCommentPages; page++ {
		var cs []commentRef
		path := fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100&page=%d", repo, number, page)
		if err := api.GetJSON(ctx, path, &cs); err != nil {
			return fmt.Errorf("list comments of #%d: %w", number, err)
		}
		for _, c := range cs {
			if strings.HasPrefix(c.Body, Marker) {
				path := fmt.Sprintf("/repos/%s/issues/comments/%d", repo, c.ID)
				return api.Send(ctx, "PATCH", path, map[string]string{"body": body}, nil)
			}
		}
		if len(cs) < 100 {
			break
		}
	}
	path := fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number)
	return api.Send(ctx, "POST", path, map[string]string{"body": body}, nil)
}
