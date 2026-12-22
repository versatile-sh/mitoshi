package report

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Marker is the first line of a pull request comment of this tool that belongs to no workflow yet, as older versions wrote it.
const Marker = "<!-- mitoshi -->"

func markerOf(run model.Run) string {
	workflow := cmp.Or(run.WorkflowPath, run.Workflow)
	if workflow == "" {
		return Marker
	}
	sum := sha256.Sum256([]byte(workflow))
	return "<!-- mitoshi " + hex.EncodeToString(sum[:8]) + " -->"
}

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

func (i identity) wrote(c commentRef) bool {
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

type pullLookup func(ctx context.Context) (model.RunPull, bool, error)

func pullsOf(ctx context.Context, api ghAPI, repo, sha string, ofFork pullLookup) ([]pullRef, error) {
	var pulls []pullRef
	if err := api.GetJSON(ctx, fmt.Sprintf("/repos/%s/commits/%s/pulls", repo, sha), &pulls); err != nil {
		return nil, fmt.Errorf("list pull requests: %w", err)
	}
	if len(pulls) > 0 || ofFork == nil {
		return pulls, nil
	}
	p, ok, err := ofFork(ctx)
	if err != nil {
		return nil, fmt.Errorf("find the pull request of the run: %w", err)
	}
	if !ok {
		return nil, nil
	}
	return []pullRef{{Number: p.Number}}, nil
}

func upsertComments(ctx context.Context, api ghAPI, repo string, run model.Run, markdown string, ofFork pullLookup) error {
	pulls, err := pullsOf(ctx, api, repo, run.SHA, ofFork)
	if err != nil || len(pulls) == 0 {
		return err
	}
	mark := markerOf(run)
	body := capBody(mark + "\n" + markdown)
	me := resolveIdentity(ctx, api)
	for _, p := range pulls {
		if err := upsertOne(ctx, api, me, repo, p.Number, mark, body); err != nil {
			return err
		}
	}
	return nil
}

func upsertOne(ctx context.Context, api ghAPI, me identity, repo string, number int, mark, body string) error {
	edit := func(id int64) error {
		return api.Send(ctx, "PATCH", fmt.Sprintf("/repos/%s/issues/comments/%d", repo, id), map[string]string{"body": body}, nil)
	}
	var unclaimed int64
	for page := 1; page <= maxCommentPages; page++ {
		var cs []commentRef
		path := fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100&page=%d", repo, number, page)
		if err := api.GetJSON(ctx, path, &cs); err != nil {
			return fmt.Errorf("list comments of #%d: %w", number, err)
		}
		for _, c := range cs {
			switch {
			case !me.wrote(c):
			case strings.HasPrefix(c.Body, mark):
				return edit(c.ID)
			case unclaimed == 0 && strings.HasPrefix(c.Body, Marker):
				unclaimed = c.ID
			}
		}
		if len(cs) < 100 {
			break
		}
	}
	if unclaimed != 0 {
		return edit(unclaimed)
	}
	path := fmt.Sprintf("/repos/%s/issues/%d/comments", repo, number)
	return api.Send(ctx, "POST", path, map[string]string{"body": body}, nil)
}
