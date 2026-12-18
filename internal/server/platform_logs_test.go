package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/blob"
	"github.com/versatile-sh/mitoshi/internal/platform/blob/file"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type memIndex struct {
	mu      sync.Mutex
	recs    map[int64]logs.Record
	indexed map[logs.JobKey]bool
	lines   []model.LogLine
	queries []logs.Query
}

func newMemIndex() *memIndex {
	return &memIndex{recs: map[int64]logs.Record{}, indexed: map[logs.JobKey]bool{}}
}

func (m *memIndex) PutJobLog(_ context.Context, p logs.Put) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.recs[p.JobID]; ok {
		return false, nil
	}
	m.recs[p.JobID] = logs.Record{Ref: p.Ref, JobID: p.JobID, BlobKey: p.Blob.Key, SkippedLines: p.SkippedLines, Truncated: p.Truncated, Indexed: p.Indexed}
	return true, nil
}

func (m *memIndex) JobLog(_ context.Context, _ model.RunRef, jobID int64) (logs.Record, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.recs[jobID]
	return r, ok, nil
}

func (m *memIndex) IndexedJobs(context.Context, string, []string, []int64) (map[logs.JobKey]bool, error) {
	return m.indexed, nil
}

func (m *memIndex) SearchLogs(_ context.Context, q logs.Query, fn func(model.LogLine) bool) error {
	m.mu.Lock()
	m.queries = append(m.queries, q)
	lines := slices.Clone(m.lines)
	m.mu.Unlock()
	for _, l := range lines {
		if !fn(l) {
			return nil
		}
	}
	return nil
}

func platformFor(t *testing.T, mode logs.Mode) (*PlatformRuntime, *memIndex) {
	t.Helper()
	blobs, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	idx := newMemIndex()
	svc := &logs.Service{Blobs: blobs, Index: idx, Mode: mode}
	return &PlatformRuntime{
		Blobs: blobs, Logs: svc, log: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		tasks: make(chan func(context.Context), workerBacklog),
	}, idx
}

func TestRunLogsAreServedFromTheBlobStoreWhenStored(t *testing.T) {
	t.Parallel()
	plat, _ := platformFor(t, logs.ModeFailed)
	view := diagView("o/r")
	if _, err := plat.Logs.Ingest(context.Background(), view.Run, view.Run.Jobs[0], model.JobLog{Text: diagLog, SkippedLines: 4, Truncated: true}); err != nil {
		t.Fatal(err)
	}
	fake := newDiagFake()
	fake.logErr = map[int64]error{10: model.ErrLogGone}
	h := diagServer(t, fake, func(s *Server) { s.deps.Platform = plat })
	rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "--- FAIL: TestRetry") || strings.Contains(body, "\x1b") {
		t.Fatalf("body = %q", body)
	}
	if rec.Header().Get("X-Log-Skipped-Lines") != "4" || rec.Header().Get("X-Log-Truncated") != "true" {
		t.Fatalf("headers = %v", rec.Header())
	}
	if fake.logCalls.Load() != 0 {
		t.Fatal("the source was called although the log is stored")
	}
	part := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", func(r *http.Request) { r.Header.Set("Range", "bytes=0-9") })
	if part.Code != http.StatusPartialContent || part.Body.Len() != 10 {
		t.Fatalf("range: status %d, %d bytes", part.Code, part.Body.Len())
	}
}

func TestRunLogsFromTheSourceAreStoredLater(t *testing.T) {
	t.Parallel()
	plat, idx := platformFor(t, logs.ModeFailed)
	h := diagServer(t, newDiagFake(), func(s *Server) { s.deps.Platform = plat })
	if rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(plat.tasks) != 1 {
		t.Fatalf("%d background tasks queued, want 1", len(plat.tasks))
	}
	(<-plat.tasks)(context.Background())
	if _, ok := idx.recs[10]; !ok {
		t.Fatal("the fetched log was not stored")
	}
	if rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=12", nil); rec.Code != http.StatusOK || len(plat.tasks) != 0 {
		t.Fatalf("a passing job under the failed mode queued work: status %d, tasks %d", rec.Code, len(plat.tasks))
	}
}

func TestLogSearchUsesTheIndexAndKeepsTheResponseShape(t *testing.T) {
	t.Parallel()
	plat, idx := platformFor(t, logs.ModeFailed)
	at := time.Date(2026, 12, 1, 10, 0, 20, 0, time.UTC)
	idx.indexed[logs.JobKey{Repo: "o/r", RunID: 1, Attempt: 1, JobID: 11}] = true
	idx.lines = []model.LogLine{
		{T: at, Repo: "o/r", Workflow: "ci", RunID: 1, Attempt: 1, Job: "test", JobID: 11, Step: "Run tests", Level: model.LevelError, Text: "--- FAIL: TestRetry"},
		{T: at.Add(-time.Second), Repo: "o/r", Workflow: "ci", RunID: 1, Attempt: 1, Job: "test", JobID: 11, Step: "Run tests", Level: model.LevelWarn, Text: "warning: retry"},
	}
	fake := &logFake{
		cached: map[int64]string{},
		byID: map[int64]model.Run{
			1: logRun(1, model.ConclusionFailure, 11),
			2: logRun(2, model.ConclusionFailure, 22),
		},
	}
	srv := logServer(t, fake, []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 2, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
	})
	srv.deps.Platform = plat
	rec := do(srv.Handler(), "GET", `/api/logs?query=retry+-flaky+%22exit+code%22+repo:o+level:error&limit=10`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var out model.LogSearch
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 2 || len(out.Lines) != 2 || out.Lines[0].Text != "--- FAIL: TestRetry" {
		t.Fatalf("total=%d lines=%+v", out.Total, out.Lines)
	}
	c := out.Coverage
	if c.Source != "index" || c.JobsSearched != 1 || c.JobsNotCached != 1 || c.RunsScanned != 2 {
		t.Fatalf("coverage = %+v", c)
	}
	if out.Fields["level"][0].Count != 1 || len(out.Histogram) != logHistBuckets {
		t.Fatalf("facets = %v histogram %d", out.Fields, len(out.Histogram))
	}
	if len(idx.queries) != 1 {
		t.Fatalf("%d index queries, want 1 (one tenant)", len(idx.queries))
	}
	q := idx.queries[0]
	if q.Tenant != "o" || !slices.Equal(q.Repos, []string{"o/r"}) || len(q.RunIDs) != 2 {
		t.Fatalf("query scope = %+v", q)
	}
	if q.Text != `retry -flaky "exit code"` && q.Text != `retry -flaky exit code` {
		t.Fatalf("text = %q", q.Text)
	}
	if !slices.Equal(q.Repo.Include, []string{"o"}) || !slices.Equal(q.Level.Include, []string{"error"}) {
		t.Fatalf("filters = %+v", q)
	}
}

func TestIndexQueryMapsFieldsAndNegations(t *testing.T) {
	t.Parallel()
	q := indexQuery(parseLogQuery(`timeout -flaky "exit code" -"not this" repo:web -repo:old workflow:ci job:test step:build -level:info run:42`), time.Time{}, time.Time{})
	want := `timeout -flaky "exit code" -"not this"`
	if q.Text != want {
		t.Errorf("text = %q, want %q", q.Text, want)
	}
	for name, got := range map[string]logs.Filter{"repo": q.Repo, "workflow": q.Workflow, "job": q.Job, "step": q.Step, "level": q.Level, "run": q.Run} {
		switch name {
		case "repo":
			if !slices.Equal(got.Include, []string{"web"}) || !slices.Equal(got.Exclude, []string{"old"}) {
				t.Errorf("repo = %+v", got)
			}
		case "level":
			if len(got.Include) != 0 || !slices.Equal(got.Exclude, []string{"info"}) {
				t.Errorf("level = %+v", got)
			}
		case "run":
			if !slices.Equal(got.Include, []string{"42"}) {
				t.Errorf("run = %+v", got)
			}
		}
	}
}

func TestScopesGroupRunsByLowerCasedOwner(t *testing.T) {
	t.Parallel()
	runs := []model.Run{
		{RunRef: model.RunRef{Repo: "Acme/web", ID: 1}}, {RunRef: model.RunRef{Repo: "Acme/api", ID: 2}},
		{RunRef: model.RunRef{Repo: "Acme/web", ID: 3}}, {RunRef: model.RunRef{Repo: "other/x", ID: 4}}, {RunRef: model.RunRef{Repo: "noslash", ID: 5}},
	}
	got := scopesOf(runs)
	if len(got) != 2 || !slices.Equal(got["acme"].repos, []string{"Acme/web", "Acme/api"}) || !slices.Equal(got["acme"].runIDs, []int64{1, 2, 3}) {
		t.Fatalf("scopes = %+v", got)
	}
}

type presignStore struct {
	blob.Store
	url string
	ttl time.Duration
}

func (p *presignStore) Presign(_ context.Context, key string, ttl time.Duration, _ blob.PresignOptions) (string, error) {
	p.ttl = ttl
	return p.url + key, nil
}

func (p *presignStore) List(context.Context, string) iter.Seq2[blob.Info, error] { return nil }
func (p *presignStore) Put(context.Context, string, io.Reader, blob.PutOptions) (blob.Info, error) {
	return blob.Info{}, nil
}

func TestPresignBlobOnlyAboveTheProxyLimitAndWritesAnAuditRow(t *testing.T) {
	t.Parallel()
	st, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	hub := newFakeHub()
	srv := newTestServer(t, hub, st, Options{})
	signer := &presignStore{url: "https://s3.example/"}
	srv.deps.Platform = &PlatformRuntime{Blobs: signer, Presign: PresignSettings{TTL: 2 * time.Minute, ProxyMaxBytes: 100}}
	ctx := context.Background()
	if _, ok := srv.PresignBlob(ctx, "ana", "o/r", "t/o/logs/aa", 100, blob.PresignOptions{}); ok {
		t.Fatal("a download at the proxy limit was redirected")
	}
	u, ok := srv.PresignBlob(ctx, "ana", "o/r", "t/o/logs/aa", 101, blob.PresignOptions{})
	if !ok || u != "https://s3.example/t/o/logs/aa" || signer.ttl != 2*time.Minute {
		t.Fatalf("PresignBlob = %q, %v, ttl %v", u, ok, signer.ttl)
	}
	entries, err := st.(store.Reader).AuditEntries(ctx, "o")
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range entries {
		if e.Action == auditBlobPresign && e.Actor == "ana" && e.Target == "o/r" && strings.Contains(e.Detail, "key=t/o/logs/aa") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no presign audit row in %+v", entries)
	}
	var nilServer = newTestServer(t, newFakeHub(), nil, Options{})
	if _, ok := nilServer.PresignBlob(ctx, "ana", "o/r", "k", 1<<30, blob.PresignOptions{}); ok {
		t.Fatal("presigned without a platform runtime")
	}
}

func TestCompletedRunsQueueSealingAndLogStorage(t *testing.T) {
	t.Parallel()
	plat, _ := platformFor(t, logs.ModeFailed)
	sealer := &countingSealer{}
	plat.sealer = sealer
	plat.source = func(string) (diagSource, bool) { return newDiagFake(), true }
	var base int
	chained := plat.Completed(func(model.RunView) { base++ })
	chained(diagView("o/r"))
	if base != 1 {
		t.Fatal("the base callback did not run")
	}
	if len(plat.tasks) != 2 {
		t.Fatalf("%d tasks queued, want 1 seal and 1 failed-job log", len(plat.tasks))
	}
	for len(plat.tasks) > 0 {
		(<-plat.tasks)(context.Background())
	}
	if sealer.runs != 1 || plat.sealed.Load() != 1 {
		t.Fatalf("sealed runs = %d, counted %d", sealer.runs, plat.sealed.Load())
	}
	var nilPlat *PlatformRuntime
	if got := nilPlat.Completed(nil); got != nil {
		t.Fatal("a nil runtime must return the base callback")
	}
}

type countingSealer struct{ runs int }

func (c *countingSealer) SealRun(context.Context, model.RunRef) (int, error) {
	c.runs++
	return 1, nil
}

func (c *countingSealer) SealIdle(context.Context, time.Time, time.Duration) (int, error) {
	return 0, nil
}

func TestWriteMetricsListsTheBlobAndSealCounters(t *testing.T) {
	t.Parallel()
	plat := &PlatformRuntime{Counters: blob.NewCounters()}
	plat.Counters.Op("put", blob.ResultOK)
	plat.sealed.Add(3)
	var b bytes.Buffer
	plat.writeMetrics(&b)
	for _, want := range []string{`mitoshi_blob_ops_total{op="put",result="ok"} 1`, "mitoshi_samples_sealed_total 3", "mitoshi_blob_bytes_total"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("metrics lack %q:\n%s", want, b.String())
		}
	}
	var none *PlatformRuntime
	none.writeMetrics(&b)
}
