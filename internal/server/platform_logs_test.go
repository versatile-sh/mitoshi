package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/platformrt"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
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

func platformFor(t *testing.T, mode logs.Mode) (*platformrt.Runtime, *memIndex) {
	t.Helper()
	blobs, err := file.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	idx := newMemIndex()
	svc := &logs.Service{Blobs: blobs, Index: idx, Mode: mode}
	return &platformrt.Runtime{
		Blobs: blobs, Logs: svc, Log: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		Tasks: make(chan func(context.Context), platformrt.WorkerBacklog),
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
	h := diagServer(t, fake, func(s *Server) { s.deps.Platform = plat; s.resyncAPI() })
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
	h := diagServer(t, newDiagFake(), func(s *Server) { s.deps.Platform = plat; s.resyncAPI() })
	if rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=10", nil); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(plat.Tasks) != 1 {
		t.Fatalf("%d background tasks queued, want 1", len(plat.Tasks))
	}
	(<-plat.Tasks)(context.Background())
	if _, ok := idx.recs[10]; !ok {
		t.Fatal("the fetched log was not stored")
	}
	if rec := do(h, http.MethodGet, "/api/run/logs?repo=o/r&id=1&job=12", nil); rec.Code != http.StatusOK || len(plat.Tasks) != 0 {
		t.Fatalf("a passing job under the failed mode queued work: status %d, tasks %d", rec.Code, len(plat.Tasks))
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
	srv.resyncAPI()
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
	if out.Fields["level"][0].Count != 1 || len(out.Histogram) != api.LogHistBuckets {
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
	q := api.IndexQuery(api.ParseLogQuery(`timeout -flaky "exit code" -"not this" repo:web -repo:old workflow:ci job:test step:build -level:info run:42`), time.Time{}, time.Time{})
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
	got := api.ScopesOf(runs)
	if len(got) != 2 || !slices.Equal(got["acme"].Repos, []string{"Acme/web", "Acme/api"}) || !slices.Equal(got["acme"].RunIDs, []int64{1, 2, 3}) {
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
	srv.deps.Platform = &platformrt.Runtime{Blobs: signer, Presign: platformrt.PresignSettings{TTL: 2 * time.Minute, ProxyMaxBytes: 100}}
	srv.resyncAPI()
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
	plat.Sealer = sealer
	plat.Source = func(string) (sources.DiagSource, bool) { return newDiagFake(), true }
	var base int
	chained := plat.Completed(func(model.RunView) { base++ })
	chained(diagView("o/r"))
	if base != 1 {
		t.Fatal("the base callback did not run")
	}
	if len(plat.Tasks) != 2 {
		t.Fatalf("%d tasks queued, want 1 seal and 1 failed-job log", len(plat.Tasks))
	}
	for len(plat.Tasks) > 0 {
		(<-plat.Tasks)(context.Background())
	}
	if sealer.runs != 1 || plat.Sealed.Load() != 1 {
		t.Fatalf("sealed runs = %d, counted %d", sealer.runs, plat.Sealed.Load())
	}
	var nilPlat *platformrt.Runtime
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
	plat := &platformrt.Runtime{Counters: blob.NewCounters()}
	plat.Counters.Op("put", blob.ResultOK)
	plat.Sealed.Add(3)
	var b bytes.Buffer
	plat.WriteMetrics(&b)
	for _, want := range []string{`mitoshi_blob_ops_total{op="put",result="ok"} 1`, "mitoshi_samples_sealed_total 3", "mitoshi_blob_bytes_total"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("metrics lack %q:\n%s", want, b.String())
		}
	}
	var none *platformrt.Runtime
	none.WriteMetrics(&b)
}

type fakeQueue struct {
	mu       sync.Mutex
	specs    []queue.Spec
	handlers map[string]queue.Handler
	full     bool
}

func newFakeQueue() *fakeQueue { return &fakeQueue{handlers: map[string]queue.Handler{}} }

func (f *fakeQueue) Enqueue(_ context.Context, s queue.Spec) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.full {
		return false, queue.ErrPayloadTooLarge
	}
	f.specs = append(f.specs, s)
	return true, nil
}

func (f *fakeQueue) Handle(kind string, h queue.Handler) error {
	f.handlers[kind] = h
	return nil
}

func (f *fakeQueue) Run(context.Context) error                      { return nil }
func (f *fakeQueue) Stats(context.Context) ([]queue.Depth, error)   { return nil, nil }
func (f *fakeQueue) Dead(context.Context, int) ([]queue.Job, error) { return nil, nil }
func (f *fakeQueue) Retry(context.Context, int64) (bool, error)     { return false, nil }
func (f *fakeQueue) WriteMetrics(io.Writer)                         {}

func TestCompletedRunsGoThroughTheQueueWhenItIsOn(t *testing.T) {
	t.Parallel()
	plat, idx := platformFor(t, logs.ModeFailed)
	q := newFakeQueue()
	plat.Queue = q
	plat.Sealer = &countingSealer{}
	plat.Source = func(string) (sources.DiagSource, bool) { return newDiagFake(), true }
	if err := plat.RegisterHandlers(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{platformrt.KindSealRun, platformrt.KindSealIdle, platformrt.KindFetchLog, platformrt.KindSweepBlobs} {
		if q.handlers[kind] == nil {
			t.Errorf("no handler for %s", kind)
		}
	}
	plat.Completed(nil)(diagView("o/r"))
	if len(plat.Tasks) != 0 {
		t.Fatalf("%d in-process tasks queued although the queue is on", len(plat.Tasks))
	}
	if len(q.specs) != 2 {
		t.Fatalf("%d jobs enqueued, want a seal and a log fetch: %+v", len(q.specs), q.specs)
	}
	for _, s := range q.specs {
		if s.Tenant != "o" || s.DedupeKey == "" {
			t.Errorf("spec = %+v", s)
		}
	}
	for _, s := range q.specs {
		if err := q.handlers[s.Kind](context.Background(), queue.Job{Kind: s.Kind, Tenant: s.Tenant, Payload: s.Payload}); err != nil {
			t.Fatalf("handler %s: %v", s.Kind, err)
		}
	}
	if _, ok := idx.recs[10]; !ok {
		t.Fatal("the log fetch job did not store the failed job's log")
	}
	if plat.Sealer.(*countingSealer).runs != 1 {
		t.Fatal("the seal job did not seal the run")
	}
}

func TestQueueRefusalFallsBackToTheInProcessWorker(t *testing.T) {
	t.Parallel()
	plat, _ := platformFor(t, logs.ModeFailed)
	q := newFakeQueue()
	q.full = true
	plat.Queue = q
	plat.Sealer = &countingSealer{}
	plat.Completed(nil)(diagView("o/r"))
	if len(plat.Tasks) != 2 {
		t.Fatalf("%d in-process tasks, want 2 after the queue refused", len(plat.Tasks))
	}
}

func TestFetchJobRetriesWhenTheLogIsNotReady(t *testing.T) {
	t.Parallel()
	plat, _ := platformFor(t, logs.ModeFailed)
	fake := newDiagFake()
	fake.logErr = map[int64]error{10: model.ErrLogNotReady}
	plat.Source = func(string) (sources.DiagSource, bool) { return fake, true }
	run := diagView("o/r").Run
	if err := plat.FetchOnce(context.Background(), run, run.Jobs[0]); !errors.Is(err, model.ErrLogNotReady) {
		t.Fatalf("fetchOnce = %v, want the retryable error so the queue backs off", err)
	}
	fake.logErr[10] = model.ErrLogGone
	if err := plat.FetchOnce(context.Background(), run, run.Jobs[0]); err != nil {
		t.Fatalf("a log that is gone must end the job quietly: %v", err)
	}
}
