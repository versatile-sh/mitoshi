package github

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	cacheKindHTTP   = "http"
	cacheKindLog    = "log"
	doneMarker      = "done|"
	revalidateWait  = 30 * time.Second
	maxCacheBytes   = 64 << 20
	maxEntryBytes   = 1 << 20
	repoMetaTTL     = time.Hour
	touchSavedEvery = time.Hour
)

var (
	repoRootPath   = regexp.MustCompile(`/repos/[^/]+/[^/]+$`)
	runAttemptPath = regexp.MustCompile(`/repos/[^/]+/[^/]+/actions/runs/\d+/attempts/\d+(/jobs)?$`)
	runsListPath   = regexp.MustCompile(`/repos/([^/]+/[^/]+)/actions/(?:workflows/[^/]+/)?runs$`)
	repoOfPath     = regexp.MustCompile(`/repos/([^/]+/[^/]+)/`)
	prFilesPath    = regexp.MustCompile(`/repos/[^/]+/[^/]+/pulls/\d+/files$`)
	commitRef      = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// SetCache persists every cached response in c and reads it back after a restart; nil keeps the cache in memory only.
func (c *Client) SetCache(cache model.Cache) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.persist = cache
}

// ReadKind says how a GitHub read was answered.
type ReadKind int

// Kinds of read: Billed asked GitHub and counted against the quota, Conditional got a free 304, Cached never left the process.
const (
	ReadBilled ReadKind = iota
	ReadConditional
	ReadCached
)

// OnRead registers fn, called with the owner/name and the kind of every read.
func (c *Client) OnRead(fn func(repo string, kind ReadKind)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onRead = fn
}

type modeKey struct{}

type readMode int

const (
	modeStale readMode = iota + 1
	modeRevalidate
)

const negativeTTL = time.Hour

// Strict makes every read revalidate with GitHub through its ETag: no freshness window and no remembered 404, for permission checks.
func (c *Client) Strict() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.strict = true
}

func (c *Client) negative(u string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.strict {
		return false
	}
	at, ok := c.neg[u]
	if ok && c.now().Sub(at) < negativeTTL {
		return true
	}
	delete(c.neg, u)
	return false
}

func (c *Client) markMissing(u string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.strict {
		return
	}
	if c.neg == nil || len(c.neg) >= cacheLimit {
		c.neg = map[string]time.Time{}
	}
	c.neg[u] = c.now()
}

// WithStale lets reads under ctx return a persisted body that this process has not revalidated yet, and revalidate it in the background.
func WithStale(ctx context.Context) context.Context {
	return context.WithValue(ctx, modeKey{}, modeStale)
}

func (c *Client) revalidate(u string) {
	c.mu.Lock()
	if c.inflight == nil {
		c.inflight = map[string]bool{}
	}
	if c.inflight[u] {
		c.mu.Unlock()
		return
	}
	c.inflight[u] = true
	c.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), modeKey{}, modeRevalidate), revalidateWait)
		defer cancel()
		_, _, _ = c.getBody(ctx, u)
		c.mu.Lock()
		delete(c.inflight, u)
		c.mu.Unlock()
	}()
}

func repoOfURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if m := repoOfPath.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

func (c *Client) read(raw string, kind ReadKind) {
	c.mu.Lock()
	fn := c.onRead
	c.mu.Unlock()
	if fn != nil {
		fn(repoOfURL(raw), kind)
	}
}

func (c *Client) lookup(ctx context.Context, key string) (cacheEntry, bool) {
	c.mu.Lock()
	e, ok := c.cache[key]
	p := c.persist
	c.mu.Unlock()
	if ok || p == nil {
		return e, ok
	}
	got, found, err := p.GetCache(ctx, cacheKindHTTP, key)
	if err != nil || !found {
		return cacheEntry{}, false
	}
	e = cacheEntry{etag: got.ETag, body: got.Body, next: got.Next, immutable: got.Immutable, fresh: got.Immutable, at: got.At, saved: got.At}
	c.remember(key, e)
	return e, true
}

func (c *Client) remember(key string, e cacheEntry) {
	if len(e.body) > maxEntryBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.cache[key]; ok {
		c.bytes -= len(old.body)
	} else {
		c.order = append(c.order, key)
	}
	c.cache[key] = e
	c.bytes += len(e.body)
	for len(c.order) > 1 && (len(c.order) > cacheLimit || c.bytes > maxCacheBytes) {
		oldest := c.order[0]
		c.order = c.order[1:]
		c.bytes -= len(c.cache[oldest].body)
		delete(c.cache, oldest)
	}
}

func (c *Client) save(ctx context.Context, key string, e cacheEntry) {
	e.fresh = true
	e.at = c.now()
	e.saved = e.at
	c.remember(key, e)
	c.mu.Lock()
	p := c.persist
	c.mu.Unlock()
	if p != nil {
		_ = p.PutCache(ctx, cacheKindHTTP, key, model.CacheEntry{ETag: e.etag, Next: e.next, Immutable: e.immutable, Body: e.body, At: c.now()})
	}
}

func (c *Client) touchSaved(ctx context.Context, key string, e *cacheEntry) {
	now := c.now()
	if now.Sub(e.saved) < touchSavedEvery {
		return
	}
	c.mu.Lock()
	p := c.persist
	c.mu.Unlock()
	if p == nil {
		return
	}
	e.saved = now
	_ = p.PutCache(ctx, cacheKindHTTP, key, model.CacheEntry{ETag: e.etag, Next: e.next, Immutable: e.immutable, Body: e.body, At: now})
}

func (c *Client) immutable(ctx context.Context, raw string, body []byte) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if strings.Contains(u.Path, "/contents/") {
		return commitRef.MatchString(u.Query().Get("ref"))
	}
	if prFilesPath.MatchString(u.Path) {
		return prFilesImmutable(u.Query().Get("head"), body)
	}
	m := runAttemptPath.FindStringSubmatch(u.Path)
	if m == nil {
		return false
	}
	if m[1] == "" {
		var run struct {
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		}
		return json.Unmarshal(body, &run) == nil && run.Status == "completed" && run.Conclusion != ""
	}
	var page struct {
		Jobs []struct {
			Status string `json:"status"`
		} `json:"jobs"`
	}
	if json.Unmarshal(body, &page) != nil {
		return false
	}
	for _, j := range page.Jobs {
		if j.Status != "completed" {
			return false
		}
	}
	parent := *u
	parent.Path, parent.RawQuery = strings.TrimSuffix(u.Path, "/jobs"), ""
	if run, ok := c.lookup(ctx, parent.String()); ok && run.immutable {
		return true
	}
	_, done := c.lookup(ctx, doneMarker+parent.String())
	return done
}

func (c *Client) markDone(ctx context.Context, raw string, body []byte) {
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	m := runsListPath.FindStringSubmatch(u.Path)
	if m == nil {
		return
	}
	var list struct {
		Runs []struct {
			ID         int64  `json:"id"`
			Attempt    int    `json:"run_attempt"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"workflow_runs"`
	}
	if json.Unmarshal(body, &list) != nil {
		return
	}
	for _, r := range list.Runs {
		if r.Status == "completed" && r.Conclusion != "" {
			c.finished(ctx, m[1], r.ID, max(r.Attempt, 1))
		}
	}
}

func (c *Client) finished(ctx context.Context, repo string, id int64, attempt int) {
	key := doneMarker + c.base + "/repos/" + repo + "/actions/runs/" + strconv.FormatInt(id, 10) + "/attempts/" + strconv.Itoa(attempt)
	if _, ok := c.lookup(ctx, key); ok {
		return
	}
	c.mu.Lock()
	p := c.persist
	c.mu.Unlock()
	e := cacheEntry{body: []byte("1"), immutable: true, fresh: true}
	if p == nil {
		c.remember(key, e)
		return
	}
	_ = p.PutCache(ctx, cacheKindHTTP, key, model.CacheEntry{Immutable: true, Body: e.body, At: c.now()})
}

// Saved returns the persisted blob stored under key of a derived-data kind such as a job log.
func (c *Client) Saved(ctx context.Context, kind, key string) ([]byte, bool) {
	c.mu.Lock()
	p := c.persist
	c.mu.Unlock()
	if p == nil {
		return nil, false
	}
	e, ok, err := p.GetCache(ctx, kind, key)
	if err != nil || !ok {
		return nil, false
	}
	return e.Body, true
}

// Save persists an immutable derived blob under kind and key; it is a no-op without a persistent cache.
func (c *Client) Save(ctx context.Context, kind, key string, body []byte) {
	c.mu.Lock()
	p := c.persist
	c.mu.Unlock()
	if p != nil {
		_ = p.PutCache(ctx, kind, key, model.CacheEntry{Immutable: true, Body: body, At: time.Now()})
	}
}

func (c *Client) metaFresh(raw string, e cacheEntry) bool {
	c.mu.Lock()
	strict := c.strict
	c.mu.Unlock()
	u, err := url.Parse(raw)
	return !strict && err == nil && u.RawQuery == "" && repoRootPath.MatchString(u.Path) && !e.at.IsZero() && c.now().Sub(e.at) < repoMetaTTL
}

func prFilesImmutable(head string, body []byte) bool {
	if !commitRef.MatchString(head) {
		return false
	}
	var page []struct {
		ContentsURL string `json:"contents_url"`
	}
	if json.Unmarshal(body, &page) != nil {
		return false
	}
	for _, f := range page {
		if f.ContentsURL != "" && !strings.Contains(f.ContentsURL, "ref="+head) {
			return false
		}
	}
	return true
}
