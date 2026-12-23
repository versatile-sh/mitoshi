package github

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	renewGap    = 10 * time.Second
	maxPullBody = 512 << 10
)

// PullHook is the pull request a delivery is about. Body is the pull request as the REST API answers it, empty when the payload carries less.
type PullHook struct {
	Number    int
	UpdatedAt time.Time
	Body      []byte
}

func pullOf(raw json.RawMessage, whole bool) *PullHook {
	var pr wirePR
	if json.Unmarshal(raw, &pr) != nil || pr.Number <= 0 {
		return nil
	}
	p := &PullHook{Number: pr.Number, UpdatedAt: pr.UpdatedAt}
	if whole && len(raw) <= maxPullBody && shaPattern.MatchString(pr.Head.SHA) && pr.State != "" {
		p.Body = bytes.Clone(raw)
	}
	return p
}

// Heard takes in what a verified delivery says about a pull request or about checks: exactly what is held of them is renewed, or asked for again at its next use,
// and who shows it is told. It asks GitHub nothing.
func (c *Client) Heard(h Hook) {
	if _, err := repoPath(h.Repo); err != nil {
		return
	}
	switch h.Event {
	case "pull_request":
		c.heardPull(h)
	case "pull_request_review":
		if h.Pull != nil {
			c.outdatedPiece(h.Repo, keptPrefix+contextKey(h.Repo, h.Pull.Number))
		}
	case "push":
		c.outdatedPiece(h.Repo, keptPrefix+contextsGroup(h.Repo))
	case "check_run":
		c.heardChecks(h.Repo, h.SHA, h.Action == "completed")
	case "workflow_job":
		if h.Job != nil && h.Job.Status == model.StatusCompleted {
			c.outdatedPiece(h.Repo, keptPrefix+pullsGroup(h.Repo))
			c.outdatedPath(h.Repo, uploadsPath("/repos/"+h.Repo, h.Ref.ID))
		}
	case "workflow_run":
		c.outdatedPiece(h.Repo, keptPrefix+pullsGroup(h.Repo))
		if h.Run != nil {
			c.heardRun(h.Repo, *h.Run)
		}
	}
}

func (c *Client) heardRun(repo string, run model.Run) {
	path := "/repos/" + repo + "/actions/runs/" + strconv.FormatInt(run.ID, 10)
	c.outdatedPath(repo, path)
	c.outdatedPath(repo, path+"/attempts/"+strconv.Itoa(run.Attempt))
	if !run.Over() {
		return
	}
	c.heardChecks(repo, run.SHA, true)
	c.outdatedPath(repo, uploadsPath("/repos/"+repo, run.ID))
	c.outdatedPiece(repo, keptPrefix+contextsGroup(repo))
}

func (c *Client) heardPull(h Hook) {
	if h.Pull == nil {
		c.Outdated(h.Repo)
		return
	}
	u, err := c.resolve("/repos/" + h.Repo + "/pulls/" + strconv.Itoa(h.Pull.Number))
	if err != nil || !c.takePull(u, *h.Pull) {
		return
	}
	c.tell(context.Background(), h.Repo, u, trail.Changed)
	c.outdatedPiece(h.Repo, keptPrefix+contextKey(h.Repo, h.Pull.Number))
	c.outdatedPiece(h.Repo, keptPrefix+pullsGroup(h.Repo))
	switch h.Action {
	case "opened", "closed", "reopened":
		c.outdatedPiece(h.Repo, keptPrefix+openPullsKey(h.Repo))
		c.outdatedPiece(h.Repo, keptPrefix+pullCountsKey(h.Repo))
	}
}

func (c *Client) takePull(u string, told PullHook) bool {
	ctx := context.Background()
	held, ok := c.lookup(ctx, u)
	var pr wirePR
	readable := ok && held.refused == nil && json.Unmarshal(held.body, &pr) == nil
	if readable && told.UpdatedAt.Before(pr.UpdatedAt) {
		return false
	}
	c.behind.mark(u, c.now())
	if readable && len(told.Body) > 0 {
		c.save(ctx, u, cacheEntry{body: told.Body}, c.now())
	}
	return true
}

func (c *Client) heardChecks(repo, sha string, ended bool) {
	path, err := checksPath(repo, sha)
	if err != nil {
		return
	}
	u, err := c.resolve(path)
	if err != nil {
		return
	}
	c.outdatedPiece(repo, u)
	if ended {
		c.outdatedPiece(repo, endsOf(u))
	}
	c.outdatedPiece(repo, keptPrefix+pullsGroup(repo))
}

func (c *Client) outdatedPath(repo, path string) {
	if u, err := c.resolve(path); err == nil {
		c.outdatedPiece(repo, u)
	}
}

func (c *Client) outdatedPiece(repo, piece string) {
	b, key := &c.behind, strings.ToLower(piece)
	b.mu.Lock()
	if b.renewed == nil {
		b.renewed = map[string]bool{}
	}
	_, lately := b.renewed[key]
	b.renewed[key] = lately
	b.mu.Unlock()
	if lately {
		return
	}
	b.mark(piece, c.now())
	c.tell(context.Background(), repo, piece, trail.Changed)
	time.AfterFunc(renewGap, func() {
		b.mu.Lock()
		again := b.renewed[key]
		delete(b.renewed, key)
		b.mu.Unlock()
		if again {
			c.outdatedPiece(repo, piece)
		}
	})
}
