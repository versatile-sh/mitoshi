package github

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const endsPrefix = "ends|"

var ofCommit = regexp.MustCompile(`/commits/[0-9a-fA-F]{7,64}/check-runs(?:\?|$)|/actions/runs\?(?:.*&)?head_sha=`)

func endsOf(u string) string {
	if !ofCommit.MatchString(u) {
		return ""
	}
	return endsPrefix + u
}

func pieceOf(ctx context.Context, u string) string {
	if ends := endsOf(u); ends != "" && model.StepsAside(ctx) {
		return ends
	}
	return u
}

func (c *Client) tellEnds(ctx context.Context, u string, before, after []byte) {
	if ends := endsOf(u); ends != "" && !sameEnds(before, after) {
		c.tell(ctx, repoOf(ctx, u), ends, trail.Changed)
	}
}

func (c *Client) endsChecked(q question, found trail.Outcome) {
	ends := endsOf(q.key)
	if ends == "" {
		return
	}
	if found == trail.Changed {
		found = trail.Same
	}
	c.tell(context.Background(), q.repo, ends, found)
}

func sameEnds(before, after []byte) bool {
	was, ok := endsIn(before)
	is, readable := endsIn(after)
	return ok && readable && slices.Equal(was, is)
}

func endsIn(body []byte) (ends []string, ok bool) {
	var page struct {
		Checks []wireCheck `json:"check_runs"`
		Runs   []wireRun   `json:"workflow_runs"`
	}
	if json.Unmarshal(body, &page) != nil {
		return nil, false
	}
	for _, c := range convertChecks(page.Checks, time.Time{}) {
		ends = append(ends, fmt.Sprint("run ", c.RunID))
		if c.Status == model.StatusCompleted {
			ends = append(ends, fmt.Sprint("check ", c.ID, " ", c.Conclusion))
		}
	}
	for _, w := range page.Runs {
		ends = append(ends, fmt.Sprint("run ", w.ID, " ", w.RunAttempt))
		if model.Status(w.Status) == model.StatusCompleted {
			ends = append(ends, fmt.Sprint("end of run ", w.ID, " ", w.Conclusion))
		}
	}
	slices.Sort(ends)
	return slices.Compact(ends), true
}
