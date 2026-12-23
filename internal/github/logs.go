package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxLogBytes     = 5 << 20
	maxLogRead      = 256 << 20
	logCacheBudget  = 64 << 20
	deliveriesTTL   = time.Minute
	readChunk       = 64 << 10
	errNoLogMessage = "github: reading job log failed"
)

type logRecord struct {
	Text         string `json:"text"`
	SkippedLines int    `json:"skipped_lines,omitempty"`
	Truncated    bool   `json:"truncated,omitempty"`
}

type logCache struct {
	mu    sync.Mutex
	items map[string]model.JobLog
	order []string
	bytes int
}

func newLogCache() *logCache { return &logCache{items: map[string]model.JobLog{}} }

func (c *logCache) get(key string) (model.JobLog, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.items[key]
	return l, ok
}

func (c *logCache) put(key string, l model.JobLog) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[key]; ok || len(l.Text) > logCacheBudget/2 {
		return
	}
	for c.bytes+len(l.Text) > logCacheBudget && len(c.order) > 0 {
		old := c.order[0]
		c.order = c.order[1:]
		c.bytes -= len(c.items[old].Text)
		delete(c.items, old)
	}
	c.items[key] = l
	c.order = append(c.order, key)
	c.bytes += len(l.Text)
}

// DiagSource is a model.Source that can also read job logs, annotations, check suites and webhook deliveries.
// Logs of completed jobs are cached by job ID; the cache never holds a running job.
type DiagSource struct {
	model.Source
	c    *Client
	app  *AppTokens
	now  func() time.Time
	logs *logCache

	store *storage

	archives logArchives
	slots    chan struct{}

	readers func() model.ReportReaders

	dmu      sync.Mutex
	dFetched time.Time
	dSince   time.Time
	dCache   []Delivery
}

// NewDiagSource wraps src with the log and diagnosis calls of c; app may be nil, which disables webhook deliveries.
func NewDiagSource(src model.Source, c *Client, app *AppTokens) *DiagSource {
	return &DiagSource{Source: src, c: c, app: app, now: time.Now, logs: newLogCache(), store: newStorage(c)}
}

func readTail(r io.Reader, limit int) (model.JobLog, error) {
	buf := make([]byte, 0, readChunk)
	chunk := make([]byte, readChunk)
	skipped := 0
	total := 0
	truncated := false
	drop := func(n int) {
		skipped += bytes.Count(buf[:n], []byte("\n"))
		buf = append(buf[:0], buf[n:]...)
		truncated = true
	}
	for {
		n, err := r.Read(chunk)
		buf = append(buf, chunk[:n]...)
		total += n
		if len(buf) > 2*limit {
			drop(len(buf) - limit)
		}
		if total > maxLogRead {
			return model.JobLog{}, errors.New(errNoLogMessage)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return model.JobLog{}, errors.New(errNoLogMessage)
		}
	}
	if len(buf) > limit {
		drop(len(buf) - limit)
	}
	if truncated {
		if i := bytes.IndexByte(buf, '\n'); i >= 0 {
			drop(i + 1)
		}
	}
	return model.JobLog{Text: string(buf), SkippedLines: skipped, Truncated: truncated}, nil
}

// HasWorkflows reports whether the repository defines any Actions workflow; it is unsupported when the wrapped source cannot tell.
func (d *DiagSource) HasWorkflows(ctx context.Context, repo string) (bool, error) {
	p, ok := d.Source.(interface {
		HasWorkflows(context.Context, string) (bool, error)
	})
	if !ok {
		return false, errors.ErrUnsupported
	}
	return p.HasWorkflows(ctx, repo)
}

// PushedAt reads when the repository last received a push; it is unsupported when the wrapped source cannot tell.
func (d *DiagSource) PushedAt(ctx context.Context, repo string) (time.Time, error) {
	p, ok := d.Source.(interface {
		PushedAt(context.Context, string) (time.Time, error)
	})
	if !ok {
		return time.Time{}, errors.ErrUnsupported
	}
	return p.PushedAt(ctx, repo)
}

// CountRuns counts runs through the wrapped source; it reports errors.ErrUnsupported when that source cannot count.
func (d *DiagSource) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	c, ok := d.Source.(model.RunCounter)
	if !ok {
		return model.RunCount{}, errors.ErrUnsupported
	}
	return c.CountRuns(ctx, repo, since)
}

// Runners lists runners through the wrapped source; it reports errors.ErrUnsupported when that source cannot.
func (d *DiagSource) Runners(ctx context.Context, repo string) ([]model.RunnerInfo, error) {
	r, ok := d.Source.(model.RunnerSource)
	if !ok {
		return nil, errors.ErrUnsupported
	}
	return r.Runners(ctx, repo)
}

func (d *DiagSource) askLog(ctx context.Context, path string) (*http.Response, error) {
	u, err := d.c.resolve(path)
	if err != nil {
		return nil, err
	}
	if err := d.c.refusedLog(ctx, u); err != nil {
		return nil, err
	}
	resp, err := d.c.Get(ctx, path)
	d.c.refuseLog(ctx, u, err)
	return resp, err
}

// JobLog returns a job log; it fails with model.ErrLogNotReady while the job runs and model.ErrLogGone when GitHub dropped it.
// Under model.WithCachedLogsOnly it never fetches and returns model.ErrLogNotCached on a miss; under model.WithLogsWanted one request brings the logs of all of them.
func (d *DiagSource) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	if !completed {
		return model.JobLog{}, model.ErrLogNotReady
	}
	if l, ok := d.heldLog(ctx, repo, jobID); ok {
		return l, nil
	}
	if model.CachedLogsOnly(ctx) {
		return model.JobLog{}, model.ErrLogNotCached
	}
	if l, ok := d.gatheredLog(ctx, repo, jobID); ok {
		return l, nil
	}
	return d.readLog(ctx, repo, jobID)
}

func logKey(repo string, jobID int64) string { return repo + "#" + strconv.FormatInt(jobID, 10) }

func logPath(repo string, jobID int64) (string, error) {
	base, err := repoPath(repo)
	return base + "/actions/jobs/" + strconv.FormatInt(jobID, 10) + "/logs", err
}

func (d *DiagSource) heldLog(ctx context.Context, repo string, jobID int64) (model.JobLog, bool) {
	key := logKey(repo, jobID)
	if l, ok := d.logs.get(key); ok {
		return l, true
	}
	raw, ok := d.c.Saved(ctx, model.CacheKindLog, d.c.base+"|"+key)
	var rec logRecord
	if !ok || json.Unmarshal(raw, &rec) != nil {
		return model.JobLog{}, false
	}
	l := model.JobLog{Text: rec.Text, SkippedLines: rec.SkippedLines, Truncated: rec.Truncated}
	d.logs.put(key, l)
	d.c.read("/repos/"+repo+"/", ReadCached)
	return l, true
}

func (d *DiagSource) keepLog(ctx context.Context, repo string, jobID int64, l model.JobLog) {
	key := logKey(repo, jobID)
	d.logs.put(key, l)
	if raw, err := json.Marshal(logRecord{Text: l.Text, SkippedLines: l.SkippedLines, Truncated: l.Truncated}); err == nil {
		d.c.Save(ctx, model.CacheKindLog, d.c.base+"|"+key, raw)
	}
}

func (d *DiagSource) readLog(ctx context.Context, repo string, jobID int64) (model.JobLog, error) {
	path, err := logPath(repo, jobID)
	if err != nil {
		return model.JobLog{}, err
	}
	resp, err := d.askLog(ctx, path)
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) {
			switch ae.Status {
			case http.StatusNotFound, http.StatusGone:
				return model.JobLog{}, model.ErrLogGone
			case http.StatusConflict:
				return model.JobLog{}, model.ErrLogNotReady
			}
		}
		return model.JobLog{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	l, err := readTail(resp.Body, maxLogBytes)
	if err != nil {
		return model.JobLog{}, err
	}
	d.keepLog(ctx, repo, jobID, l)
	return l, nil
}
