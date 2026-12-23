// Package github is the GitHub provider of mitoshi: REST client, run source, webhooks and app auth.
package github

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/flight"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const (
	defaultAPI     = "https://api.github.com"
	apiVersion     = "2022-11-28"
	cacheLimit     = 512
	maxBody        = 64 << 20
	secondaryDelay = time.Minute
	maxInFlight    = 10
	jitterFraction = 10
	maxPause       = time.Hour
	maxBlocked     = 64
	maxPages       = 100
	limitREST      = "core"
	limitGraphQL   = "graphql"
	shortestToken  = 16
)

// RateLimitError reports that GitHub refused a call until Reset.
type RateLimitError struct {
	Reset time.Time
}

// Error implements error.
func (e *RateLimitError) Error() string {
	return "github: rate limited until " + e.Reset.UTC().Format(time.RFC3339)
}

// APIError is a non-success reply of the GitHub API. SSO says that the single sign-on of an organization turned the token away, and
// AllowPage is the page of GitHub on which a person lets it in, empty when GitHub named none that can be trusted.
type APIError struct {
	Status    int
	Message   string
	SSO       bool
	AllowPage string
}

// Error implements error.
func (e *APIError) Error() string {
	return "github: HTTP " + strconv.Itoa(e.Status) + ": " + e.Message
}

type cacheEntry struct {
	etag      string
	body      []byte
	next      string
	immutable bool
	refused   *refusal
	at        time.Time
	saved     time.Time
}

// Client calls the GitHub REST API with ETag caching and rate-limit handling.
type Client struct {
	token    string
	tokenFor func(ctx context.Context, owner string) (string, error)
	base     string
	hc       *http.Client
	now      func() time.Time

	mu        sync.Mutex
	cache     map[string]cacheEntry
	order     []string
	remaining int
	reset     time.Time
	poll      time.Duration
	persist   model.Cache
	onRead    func(repo string, kind ReadKind)
	onChecked func(ctx context.Context, repo, piece string, found trail.Outcome)
	knows     func(ctx context.Context, repo, sha string) []model.Run
	bytes     int
	blocked   map[string]time.Time
	strict    bool
	governor  *Governor
	refused   atomic.Bool
	leftOut   atomic.Int32
	rights    map[string]bool
	reads     flight.Group[readResult]
	behind    behind

	sem    chan struct{}
	jitter func(time.Duration) time.Duration
}

// NewClient returns a client for apiURL, which defaults to https://api.github.com when empty.
func NewClient(token, apiURL string) *Client {
	base := strings.TrimRight(apiURL, "/")
	if base == "" {
		base = defaultAPI
	}
	return &Client{
		token:     token,
		base:      base,
		hc:        &http.Client{Timeout: 30 * time.Second, CheckRedirect: followRedirect},
		now:       time.Now,
		cache:     make(map[string]cacheEntry),
		rights:    make(map[string]bool),
		remaining: -1,
		sem:       make(chan struct{}, maxInFlight),
		jitter:    randomJitter,
	}
}

func randomJitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(d)/jitterFraction + 1))
}

func tokenID(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:8])
}

func requestTokenID(resp *http.Response) string {
	if resp == nil || resp.Request == nil {
		return ""
	}
	return tokenID(strings.TrimPrefix(resp.Request.Header.Get("Authorization"), "Bearer "))
}

func (c *Client) pause(id string, until time.Time) {
	now := c.now()
	until = until.Add(c.jitter(until.Sub(now)))
	until = minTime(until, now.Add(maxPause))
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.blocked == nil {
		c.blocked = map[string]time.Time{}
	}
	for k, t := range c.blocked {
		if !now.Before(t) {
			delete(c.blocked, k)
		}
	}
	if len(c.blocked) >= maxBlocked {
		clear(c.blocked)
	}
	if until.After(c.blocked[id]) {
		c.blocked[id] = until
	}
}

func minTime(a, b time.Time) time.Time {
	if a.After(b) {
		return b
	}
	return a
}

func (c *Client) blockedUntil(id string) (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := c.blocked[id]
	return t, c.now().Before(t)
}

func (c *Client) acquire(ctx context.Context) error {
	select {
	case c.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) resolve(path string) (string, error) {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path, nil
	}
	if !strings.HasPrefix(path, "/") {
		return "", errors.New("github: path must start with /")
	}
	return c.base + path, nil
}

func (c *Client) sameHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	b, err := url.Parse(c.base)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, b.Scheme) && strings.EqualFold(u.Hostname(), b.Hostname()) && portOf(u) == portOf(b)
}

func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

func (c *Client) do(ctx context.Context, method, rawURL string, body []byte, etag string) (*http.Response, error) {
	if ahead.Miss(ctx) {
		return nil, ahead.ErrNotHeld
	}
	token := ""
	if c.sameHost(rawURL) {
		var err error
		if token, err = c.tokenForURL(ctx, rawURL); err != nil {
			return nil, err
		}
	}
	if until, ok := c.blockedUntil(tokenID(token)); ok {
		return nil, &RateLimitError{Reset: until}
	}
	if err := c.acquire(ctx); err != nil {
		return nil, err
	}
	defer func() { <-c.sem }()
	if g := c.budget(); g != nil {
		exhaustion := g.Exhaustion
		if rawURL == c.graphQLURL() {
			exhaustion = g.QueryExhaustion
		}
		if until, ok := exhaustion(); ok {
			return nil, &RateLimitError{Reset: until}
		}
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return nil, errors.New("github: invalid request URL")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "mitoshi")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return nil, fmt.Errorf("github: %s request failed: %w", method, ue.Err)
		}
		return nil, errors.New("github: request failed")
	}
	c.observe(resp)
	countRequest(rawURL, resp.StatusCode)
	return resp, nil
}

func resetOf(resp *http.Response) time.Time {
	if n, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && n > 0 {
		return time.Unix(n, 0)
	}
	return time.Time{}
}

func freeRequest(resp *http.Response) bool {
	return resp.Request != nil && strings.HasSuffix(resp.Request.URL.Path, "/rate_limit")
}

func limitOf(resp *http.Response) string {
	switch resource := resp.Header.Get("X-RateLimit-Resource"); {
	case resource != "":
		return resource
	case resp.Request != nil && strings.HasSuffix(resp.Request.URL.Path, "/graphql"):
		return limitGraphQL
	}
	return limitREST
}

func (c *Client) observe(resp *http.Response) {
	if req := resp.Request; req != nil {
		if req.Response != nil {
			c.observe(req.Response)
		}
		if !c.sameHost(req.URL.String()) {
			return
		}
	}
	c.noteLeftOut(resp)
	if resp.StatusCode < http.StatusBadRequest {
		c.noteTried(resp, true)
	}
	limit, _ := strconv.Atoi(resp.Header.Get("X-RateLimit-Limit"))
	remaining, err := strconv.Atoi(resp.Header.Get("X-RateLimit-Remaining"))
	if err != nil {
		remaining = -1
	}
	reset := resetOf(resp)
	c.mu.Lock()
	defer c.mu.Unlock()
	switch limitOf(resp) {
	case limitREST:
		if c.governor != nil {
			c.governor.Observe(limit, remaining, reset, resp.StatusCode != http.StatusNotModified && !freeRequest(resp))
		}
		if remaining >= 0 {
			c.remaining = remaining
		}
		if !reset.IsZero() {
			c.reset = reset
		}
	case limitGraphQL:
		if c.governor != nil {
			c.governor.ObserveQuery(limit, remaining, reset)
		}
	}
	if v := resp.Header.Get("X-Poll-Interval"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			c.poll = time.Duration(n) * time.Second
		}
	}
}

func (c *Client) failure(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	raw = withoutToken(resp, raw)
	var m struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &m)
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		if reset, ok := c.limitReset(resp, m.Message); ok {
			reset = minTime(reset, c.now().Add(maxPause))
			c.pause(requestTokenID(resp), reset)
			return &RateLimitError{Reset: reset}
		}
	}
	if resp.StatusCode == http.StatusUnauthorized && c.token != "" && requestTokenID(resp) == tokenID(c.token) {
		c.refused.Store(true)
	}
	if resp.StatusCode == http.StatusForbidden && strings.HasPrefix(m.Message, notAccessible) {
		c.noteTried(resp, false)
	}
	msg := m.Message
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}
	sso, page := c.signOn(resp.Header)
	return &APIError{Status: resp.StatusCode, Message: msg, SSO: sso, AllowPage: page}
}

func withoutToken(resp *http.Response, said []byte) []byte {
	if resp.Request == nil {
		return said
	}
	sent := []byte(strings.TrimPrefix(resp.Request.Header.Get("Authorization"), "Bearer "))
	if len(sent) < shortestToken || !bytes.Contains(said, sent) {
		return said
	}
	return bytes.ReplaceAll(said, sent, []byte("[token]"))
}

// TokenRefused reports whether GitHub said that the token of the client is not valid, or no longer.
func (c *Client) TokenRefused() bool { return c.refused.Load() }

func (c *Client) limitReset(resp *http.Response, message string) (time.Time, bool) {
	if v := resp.Header.Get("Retry-After"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return c.now().Add(time.Duration(n) * time.Second), true
		}
		if t, err := http.ParseTime(v); err == nil {
			return t, true
		}
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		reset := resetOf(resp)
		if reset.IsZero() {
			c.mu.Lock()
			reset = c.reset
			c.mu.Unlock()
		}
		if reset.IsZero() {
			reset = c.now().Add(secondaryDelay)
		}
		return reset, true
	}
	if strings.Contains(strings.ToLower(message), "rate limit") {
		return c.now().Add(secondaryDelay), true
	}
	return time.Time{}, false
}

var nextLinkPattern = regexp.MustCompile(`<([^>]*)>\s*;[^,<]*\brel="?next"?`)

func nextLink(h string) string {
	if m := nextLinkPattern.FindStringSubmatch(h); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

type readResult struct {
	body  []byte
	next  string
	at    time.Time
	found trail.Outcome
	news  *atomic.Bool
}

func (r readResult) firstToTell() bool { return r.news != nil && r.news.CompareAndSwap(false, true) }

func (r readResult) outcome() trail.Outcome {
	if r.news != nil && !r.firstToTell() {
		return trail.Same
	}
	return r.found
}

func (c *Client) getBody(ctx context.Context, path string) ([]byte, string, error) {
	u, err := c.resolve(path)
	if err != nil {
		return nil, "", err
	}
	mode := c.modeOf(ctx)
	res, ok, err := c.fromHeld(ctx, u, mode)
	if !ok {
		res, err = c.shared(ctx, u, mode)
		trail.Used(ctx, pieceOf(ctx, u), res.at)
		noteNews(ctx, res.found)
		if res.firstToTell() {
			c.tell(ctx, repoOf(ctx, u), u, trail.Changed)
		}
		c.tellOvertaken(repoOf(ctx, u), u, groupOf(ctx), res.at)
	}
	return res.body, res.next, err
}

func (c *Client) shared(ctx context.Context, u string, mode readMode) (readResult, error) {
	key := u
	if mode == modeAsk {
		key += "\x00asked"
	}
	return together(ctx, &c.reads, key, func() (readResult, error) { return c.fetchBody(ctx, u, mode) })
}

func together[T any](ctx context.Context, all *flight.Group[T], key string, run func() (T, error)) (T, error) {
	for {
		own := false
		v, err := all.Do(ctx, key, func() (T, error) {
			own = true
			return run()
		})
		if err == nil || own || ctx.Err() != nil || !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			return v, err
		}
	}
}

func (c *Client) fetchBody(ctx context.Context, u string, mode readMode) (readResult, error) {
	cached, hit := c.lookup(ctx, u)
	if hit && c.stillRefused(ctx, u, cached, mode) {
		c.read(u, ReadCached)
		return readResult{at: cached.at}, cached.refused.err()
	}
	if hit && (cached.immutable || mode != modeAsk && (c.final(ctx, u, cached) || c.metaFresh(u, cached))) {
		c.read(u, ReadCached)
		return c.answer(ctx, u, cached)
	}
	res, err := c.ask(ctx, u, cached, hit)
	if hit && res.found == trail.Changed {
		res.news = new(atomic.Bool)
		c.tellEnds(ctx, u, cached.body, res.body)
	}
	return res, err
}

func (c *Client) ask(ctx context.Context, u string, cached cacheEntry, hit bool) (readResult, error) {
	began := c.now()
	failed := readResult{at: began, found: trail.Failed}
	resp, err := c.do(ctx, http.MethodGet, u, nil, cached.etag)
	if err != nil {
		return failed, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified && hit {
		c.read(u, ReadConditional)
		return c.answer(ctx, u, c.confirm(ctx, u, cached, began))
	}
	c.read(u, ReadBilled)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		err := c.failure(resp)
		return readResult{at: began, found: c.refuse(ctx, u, cached, err)}, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return failed, errors.New("github: reading response failed")
	}
	if len(body) > maxBody {
		return failed, errors.New("github: response too large")
	}
	body = withoutToken(resp, body)
	e := cacheEntry{etag: resp.Header.Get("ETag"), body: body, next: nextLink(resp.Header.Get("Link")), immutable: c.immutable(ctx, u, body)}
	c.save(ctx, u, e, began)
	c.markDone(ctx, u, body)
	res := readResult{body: body, next: e.next, at: began, found: trail.Changed}
	if e.immutable {
		res.at = time.Time{}
	}
	if hit && cached.refused == nil && cached.next == e.next && bytes.Equal(cached.body, body) {
		res.found = trail.Same
	}
	return res, nil
}

// GetJSON decodes the JSON at path into v, reusing the cached body on 304 Not Modified.
func (c *Client) GetJSON(ctx context.Context, path string, v any) error {
	body, _, err := c.getBody(ctx, path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return errors.New("github: decoding response failed")
	}
	return nil
}

// GetPages calls fn with the body of path and of every following page announced by the Link header.
func (c *Client) GetPages(ctx context.Context, path string, fn func(body []byte) error) error {
	next := path
	ctx = context.WithValue(ctx, repoKey{}, repoOfURL(path))
	if first, err := c.resolve(path); err == nil {
		ctx = context.WithValue(ctx, groupKey{}, first)
	}
	for pages := 0; next != "" && pages < maxPages; pages++ {
		body, link, err := c.getBody(ctx, next)
		if err != nil {
			return err
		}
		if err := fn(body); err != nil {
			return err
		}
		next = link
	}
	return nil
}

// Get performs a raw GET of path or of an absolute URL; the caller closes the body.
func (c *Client) Get(ctx context.Context, path string) (*http.Response, error) {
	u, err := c.resolve(path)
	if err != nil {
		return nil, err
	}
	resp, err := c.do(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	c.read(u, ReadBilled)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer func() { _ = resp.Body.Close() }()
		return nil, c.failure(resp)
	}
	return resp, nil
}

// Send performs method on path with body encoded as JSON and decodes the reply into v when not nil.
func (c *Client) Send(ctx context.Context, method, path string, body, v any) error {
	u, err := c.resolve(path)
	if err != nil {
		return err
	}
	var raw []byte
	if body != nil {
		if raw, err = json.Marshal(body); err != nil {
			return errors.New("github: encoding request failed")
		}
	}
	resp, err := c.do(ctx, method, u, raw, "")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.failure(resp)
	}
	if v == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(v); err != nil {
		return errors.New("github: decoding response failed")
	}
	return nil
}

// RateRemaining returns the last seen x-ratelimit-remaining, or -1 before the first call.
func (c *Client) RateRemaining() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.remaining
}

// PollInterval returns the last x-poll-interval GitHub asked for, or zero.
func (c *Client) PollInterval() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.poll
}

// RateLimitReset returns when the rate limit lifts.
func (e *RateLimitError) RateLimitReset() time.Time { return e.Reset }

// SetGovernor makes the client stop sending requests while g says the budget is spent.
func (c *Client) SetGovernor(g *Governor) {
	c.mu.Lock()
	c.governor = g
	c.mu.Unlock()
	if g != nil {
		registerGovernor(g)
	}
}

func (c *Client) budget() *Governor {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.governor
}
