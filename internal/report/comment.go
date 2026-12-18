package report

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Marker is the first line of the pull request comment this tool owns.
const Marker = "<!-- mitoshi -->"

const (
	maxCommentPages = 100
	maxCommentBytes = 60000
	truncationNote  = "\n\n_The report was cut to fit the comment size limit; read the full list with `mitoshi analyze`._\n"
	botType         = "Bot"
)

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
	User struct {
		Login string `json:"login"`
		Type  string `json:"type"`
	} `json:"user"`
}

type identity struct{ login string }

func resolveIdentity(ctx context.Context, api ghAPI) identity {
	var me struct {
		Login string `json:"login"`
	}
	if err := api.GetJSON(ctx, "/user", &me); err != nil {
		return identity{}
	}
	return identity{login: me.Login}
}

func (i identity) owns(c commentRef) bool {
	if !strings.HasPrefix(c.Body, Marker) {
		return false
	}
	if i.login != "" {
		return c.User.Login == i.login
	}
	return c.User.Type == botType
}

func capBody(body string) string {
	if len(body) <= maxCommentBytes {
		return body
	}
	cut := body[:maxCommentBytes-len(truncationNote)]
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i]
	}
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + truncationNote
}

func upsertComments(ctx context.Context, api ghAPI, repo, sha, markdown string) error {
	var pulls []pullRef
	if err := api.GetJSON(ctx, fmt.Sprintf("/repos/%s/commits/%s/pulls", repo, sha), &pulls); err != nil {
		return fmt.Errorf("list pull requests: %w", err)
	}
	if len(pulls) == 0 {
		return nil
	}
	body := capBody(Marker + "\n" + markdown)
	me := resolveIdentity(ctx, api)
	for _, p := range pulls {
		if err := upsertOne(ctx, api, me, repo, p.Number, body); err != nil {
			return err
		}
	}
	return nil
}

func upsertOne(ctx context.Context, api ghAPI, me identity, repo string, number int, body string) error {
	for page := 1; page <= maxCommentPages; page++ {
		var cs []commentRef
		path := fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100&page=%d", repo, number, page)
		if err := api.GetJSON(ctx, path, &cs); err != nil {
			return fmt.Errorf("list comments of #%d: %w", number, err)
		}
		for _, c := range cs {
			if me.owns(c) {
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
