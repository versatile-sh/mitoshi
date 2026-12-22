package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	refusedTag        = "refused"
	missingFor        = time.Hour
	forbiddenFor      = 10 * time.Minute
	refusedCheckGap   = 10 * time.Minute
	annotationsSettle = 2 * time.Minute
	artifactsSettle   = 10 * time.Minute
	logSettle         = 10 * time.Minute
	quietGap          = time.Hour
)

var (
	runAddress      = regexp.MustCompile(`/(?:actions/runs|check-runs)/\d+(?:/|$)`)
	artifactsPath   = regexp.MustCompile(`/actions/runs/\d+/artifacts$`)
	annotationsPath = regexp.MustCompile(`/check-runs/\d+/annotations$`)
)

type modeKey struct{}

type readMode int

const (
	modeWait readMode = iota
	modeAsk
	modeStale
	modeHeld
)

// WithStale lets reads under ctx be answered at once by what is held, however old, while GitHub is asked behind the answer.
func WithStale(ctx context.Context) context.Context {
	return context.WithValue(ctx, modeKey{}, modeStale)
}

// WithHeld lets reads under ctx be answered by what is held without asking GitHub again; only what is missing or known to be outdated is read.
func WithHeld(ctx context.Context) context.Context {
	return context.WithValue(ctx, modeKey{}, modeHeld)
}

// WithAsk makes reads under ctx ask GitHub and wait for it, and forgets the refusals it remembers: what a person who presses refresh wants.
func WithAsk(ctx context.Context) context.Context {
	return context.WithValue(ctx, modeKey{}, modeAsk)
}

// Asked reports whether ctx was made with WithAsk.
func Asked(ctx context.Context) bool { return ctx.Value(modeKey{}) == modeAsk }

// HeldOnly reports whether ctx was made with WithHeld.
func HeldOnly(ctx context.Context) bool { return ctx.Value(modeKey{}) == modeHeld }

// HeldFirst reports whether ctx was made with WithStale or WithHeld, so that what is held may answer though it can be old.
func HeldFirst(ctx context.Context) bool {
	mode, _ := ctx.Value(modeKey{}).(readMode)
	return mode == modeStale || mode == modeHeld
}

// Waiting returns ctx without the modes above and without a record: every read asks GitHub and waits, as a poller wants.
func Waiting(ctx context.Context) context.Context {
	return context.WithValue(trail.Without(ctx), modeKey{}, modeWait)
}

func (c *Client) modeOf(ctx context.Context) readMode {
	c.mu.Lock()
	strict := c.strict
	c.mu.Unlock()
	if strict {
		return modeAsk
	}
	mode, _ := ctx.Value(modeKey{}).(readMode)
	return mode
}

// final reports whether e cannot change any more: a finished attempt or a commit, and, when ctx tells the end of the job or the run, annotations confirmed 2 minutes later and an artifact list confirmed 10 minutes later.
func (c *Client) final(ctx context.Context, raw string, e cacheEntry) bool {
	if e.immutable {
		return true
	}
	ended := model.EndedAt(ctx)
	if ended.IsZero() || e.at.IsZero() || e.refused != nil {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch {
	case annotationsPath.MatchString(u.Path):
		return e.at.Sub(ended) >= annotationsSettle
	case artifactsPath.MatchString(u.Path):
		return e.at.Sub(ended) >= artifactsSettle && !c.expiresBy(e.body, c.now())
	}
	return false
}

func (c *Client) expiresBy(body []byte, now time.Time) bool {
	var page wireArtifacts
	if json.Unmarshal(body, &page) != nil {
		return true
	}
	for _, a := range page.Artifacts {
		if !a.Expired && a.ExpiresAt != nil && !now.Before(*a.ExpiresAt) {
			return true
		}
	}
	return false
}

type refusal struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	By      string `json:"by"`
	Next    string `json:"next,omitempty"`
	Body    []byte `json:"body,omitempty"`
}

func (r *refusal) err() error { return &APIError{Status: r.Status, Message: r.Message} }

func (r *refusal) lasts() time.Duration {
	if r.Status == http.StatusForbidden {
		return forbiddenFor
	}
	return missingFor
}

func (c *Client) asker() string {
	if c.tokenFor != nil {
		return "app"
	}
	return tokenID("refusal\x00" + c.token)
}

// refuse remembers that GitHub refused u; what was read of a run, or of anything the credential lost sight of, stays readable.
func (c *Client) refuse(ctx context.Context, u string, held cacheEntry, err error) trail.Outcome {
	var api *APIError
	if !errors.As(err, &api) {
		return trail.Failed
	}
	switch api.Status {
	case http.StatusNotFound, http.StatusGone, http.StatusForbidden:
	default:
		return trail.Failed
	}
	c.mu.Lock()
	strict := c.strict
	c.mu.Unlock()
	if strict {
		return trail.Changed
	}
	r := &refusal{Status: api.Status, Message: api.Message, By: c.asker()}
	if api.Status == http.StatusForbidden || runAddress.MatchString(u) {
		r.Body, r.Next = held.body, held.next
	}
	e := cacheEntry{body: r.Body, next: r.Next, refused: r, at: c.now()}
	c.remember(u, e)
	if p := c.store(); p != nil {
		if raw, err := json.Marshal(r); err == nil {
			_ = p.PutCache(ctx, cacheKindHTTP, u, model.CacheEntry{ETag: refusedTag, Body: raw, At: e.at})
		}
	}
	if held.refused != nil && held.refused.Status == r.Status || held.body != nil && r.Body != nil {
		return trail.Same
	}
	return trail.Changed
}

func (c *Client) refusedEntry(got model.CacheEntry) (cacheEntry, bool) {
	var r refusal
	if json.Unmarshal(got.Body, &r) != nil || r.Status == 0 {
		return cacheEntry{}, false
	}
	e := cacheEntry{body: r.Body, next: r.Next, at: got.At, saved: got.At}
	if r.By == c.asker() {
		e.refused = &r
		return e, true
	}
	return e, r.Body != nil
}

func (c *Client) stillRefused(ctx context.Context, u string, e cacheEntry, mode readMode) bool {
	return e.refused != nil && mode != modeAsk && c.now().Sub(e.at) < e.refused.lasts() && !c.behind.outdated(repoOf(ctx, u), e.at)
}

// refusedLog returns the remembered refusal of the log at u, nil when GitHub has to be asked.
func (c *Client) refusedLog(ctx context.Context, u string) error {
	e, hit := c.lookup(ctx, u)
	if !hit || !c.stillRefused(ctx, u, e, c.modeOf(ctx)) {
		return nil
	}
	c.read(u, ReadCached)
	return e.refused.err()
}

// refuseLog remembers that GitHub refused the log at u. A missing one counts only once ctx tells that its job ended 10 minutes ago: until then the log may still arrive.
func (c *Client) refuseLog(ctx context.Context, u string, err error) {
	var api *APIError
	if !errors.As(err, &api) {
		return
	}
	ended := model.EndedAt(ctx)
	if api.Status == http.StatusForbidden || !ended.IsZero() && c.now().Sub(ended) >= logSettle {
		c.refuse(ctx, u, cacheEntry{}, err)
	}
}

// fromHeld answers u with what is held, and queues the question behind it when the mode asks for one; ok is false when the reader has to wait for GitHub.
func (c *Client) fromHeld(ctx context.Context, u string, mode readMode) (res readResult, ok bool, err error) {
	if mode != modeStale && mode != modeHeld {
		return readResult{}, false, nil
	}
	repo, checks := repoOf(ctx, u), c.behind.ended.Load()
	e, hit := c.lookup(ctx, u)
	if !hit || mode == modeHeld && c.behind.outdated(repo, e.at) {
		return readResult{}, false, nil
	}
	if mode == modeStale && !c.final(ctx, u, e) {
		c.check(ctx, question{key: u, repo: repo, at: e.at, gap: gapOf(ctx, e), ask: c.askAgain(ctx, u)})
		if c.behind.ended.Load() != checks {
			if newer, held := c.lookup(ctx, u); held {
				e = newer
			}
		}
	}
	c.read(u, ReadCached)
	res, err = c.answer(ctx, u, e)
	trail.Used(ctx, u, res.at)
	return res, true, err
}

type quietKey struct{}

// quietSince makes the questions behind the reads under ctx rare, one an hour, for what was confirmed after at: when a pull request was closed or a run ended.
func quietSince(ctx context.Context, at time.Time) context.Context {
	return context.WithValue(ctx, quietKey{}, at)
}

// quietAfter is quietSince for what came before run, which hardly changes once run has ended.
func quietAfter(ctx context.Context, run model.Run) context.Context {
	if run.CompletedAt == nil {
		return ctx
	}
	return quietSince(ctx, *run.CompletedAt)
}

func gapOf(ctx context.Context, e cacheEntry) time.Duration {
	at, quiet := ctx.Value(quietKey{}).(time.Time)
	switch {
	case e.refused != nil:
		return refusedCheckGap
	case quiet && e.at.After(at):
		return quietGap
	}
	return checkGap
}

func (c *Client) answer(ctx context.Context, u string, e cacheEntry) (readResult, error) {
	res := readResult{body: e.body, next: e.next, at: e.at}
	if c.final(ctx, u, e) {
		res.at = time.Time{}
	}
	if e.refused != nil && e.refused.Body == nil {
		return readResult{at: e.at}, e.refused.err()
	}
	return res, nil
}

func (c *Client) askAgain(ctx context.Context, u string) func(context.Context) trail.Outcome {
	ended := model.EndedAt(ctx)
	return func(ctx context.Context) trail.Outcome {
		if !ended.IsZero() {
			ctx = model.WithEnded(ctx, &ended)
		}
		res, _ := c.shared(ctx, u, modeAsk)
		return res.outcome()
	}
}

type repoKey struct{}

func repoOf(ctx context.Context, raw string) string {
	if repo := repoOfURL(raw); repo != "" {
		return repo
	}
	repo, _ := ctx.Value(repoKey{}).(string)
	return repo
}
