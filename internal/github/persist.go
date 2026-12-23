package github

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	cacheKindHTTP   = "http"
	doneMarker      = "done|"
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

// Strict makes every read revalidate with GitHub through its ETag: no freshness window and no remembered 404, for permission checks.
func (c *Client) Strict() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.strict = true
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
	if got.ETag == refusedTag {
		e, ok = c.refusedEntry(got)
	} else {
		e, ok = cacheEntry{etag: got.ETag, body: got.Body, next: got.Next, immutable: got.Immutable, at: got.At, saved: got.At}, true
	}
	if ok {
		c.remember(key, e)
	}
	return e, ok
}

// Inherit takes over what old holds, for a client whose credential replaced that of old. The refusals stay behind: they were said to the other one.
func (c *Client) Inherit(old *Client) {
	old.mu.Lock()
	order, held := slices.Clone(old.order), maps.Clone(old.cache)
	old.mu.Unlock()
	for _, key := range order {
		if e := held[key]; e.refused == nil {
			c.remember(key, e)
		}
	}
	c.behind.inherit(&old.behind)
}

func (c *Client) store() model.Cache {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.persist
}

func (c *Client) remember(key string, e cacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(e.body) > maxEntryBytes {
		c.forgetLocked(key)
		return
	}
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

func (c *Client) forgetLocked(key string) {
	old, ok := c.cache[key]
	if !ok {
		return
	}
	c.bytes -= len(old.body)
	delete(c.cache, key)
	c.order = slices.DeleteFunc(c.order, func(k string) bool { return k == key })
}

func (c *Client) save(ctx context.Context, key string, e cacheEntry, asked time.Time) {
	e.at, e.saved = asked, asked
	c.remember(key, e)
	if p := c.store(); p != nil {
		_ = p.PutCache(ctx, cacheKindHTTP, key, model.CacheEntry{ETag: e.etag, Next: e.next, Immutable: e.immutable, Body: e.body, At: e.at})
	}
}

func (c *Client) confirm(ctx context.Context, key string, e cacheEntry, asked time.Time) cacheEntry {
	settled := c.final(ctx, key, e)
	e.at = asked
	p := c.store()
	if p != nil && (asked.Sub(e.saved) >= touchSavedEvery || !settled && c.final(ctx, key, e)) {
		e.saved = asked
		_ = p.PutCache(ctx, cacheKindHTTP, key, model.CacheEntry{ETag: e.etag, Next: e.next, Immutable: e.immutable, Body: e.body, At: asked})
	}
	c.remember(key, e)
	return e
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
		return json.Unmarshal(body, &run) == nil && attemptOver(run.Status, run.Conclusion)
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

func (c *Client) doneKey(repo string, id int64, attempt int) string {
	return doneMarker + c.base + "/repos/" + repo + "/actions/runs/" + strconv.FormatInt(id, 10) + "/attempts/" + strconv.Itoa(attempt)
}

func attemptOver(status, conclusion string) bool {
	return conclusion != "" && model.Run{Status: model.Status(status), Conclusion: model.Conclusion(conclusion)}.Over()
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
		Runs []json.RawMessage `json:"workflow_runs"`
	}
	if json.Unmarshal(body, &list) != nil {
		return
	}
	for _, told := range list.Runs {
		var r wireRun
		if json.Unmarshal(told, &r) == nil && attemptOver(r.Status, r.Conclusion) {
			c.finished(ctx, m[1], r.ID, max(r.RunAttempt, 1), told)
		}
	}
}

func (c *Client) finished(ctx context.Context, repo string, id int64, attempt int, told []byte) {
	key := c.doneKey(repo, id, attempt)
	if _, ok := c.lookup(ctx, key); ok {
		return
	}
	mark := []byte("1")
	p := c.store()
	if p == nil {
		c.remember(key, cacheEntry{body: mark, immutable: true})
		return
	}
	if attempt == 1 && told != nil {
		mark = told
	}
	_ = p.PutCache(ctx, cacheKindHTTP, key, model.CacheEntry{Immutable: true, Body: mark, At: c.now()})
}

func (c *Client) toldByList(ctx context.Context, repo string, id int64) (w wireRun, ok bool) {
	e, ok := c.lookup(ctx, c.doneKey(repo, id, 1))
	return w, ok && json.Unmarshal(e.body, &w) == nil && w.ID == id
}

// Saved returns the persisted blob stored under key of a derived-data kind such as a job log.
func (c *Client) Saved(ctx context.Context, kind, key string) ([]byte, bool) {
	p := c.store()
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
	if p := c.store(); p != nil {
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
