package sampler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/progress"
)

type testsServer struct {
	mu      sync.Mutex
	status  int
	auth    []string
	batches []model.TestBatch
	ndjson  int
}

func (s *testsServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/api/ingest" {
		s.ndjson++
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.auth = append(s.auth, r.Header.Get("Authorization"))
	if r.URL.Path != "/api/ingest/tests" || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if s.status != 0 {
		w.WriteHeader(s.status)
		return
	}
	var b model.TestBatch
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.batches = append(s.batches, b)
	w.WriteHeader(http.StatusAccepted)
}

func res(seq int64, outcome string) model.TestResult {
	return model.TestResult{Seq: seq, Pkg: "p", Name: "T", Outcome: outcome}
}

func TestPushTestsMergesFinishedAndKeepsLatestSnapshot(t *testing.T) {
	t.Parallel()
	r := newIngest("http://x", staticToken("t"), http.DefaultClient, newClock().now, &bytes.Buffer{})
	r.PushTests(model.TestBatch{Seq: 1, Done: 1, Running: []model.LiveTest{{Name: "A"}}, Finished: []model.TestResult{res(1, "pass")}})
	r.PushTests(model.TestBatch{Seq: 2, Done: 2, Running: []model.LiveTest{{Name: "B"}}, Finished: []model.TestResult{res(2, "pass")}})
	p := r.tests.pending
	if p.Seq != 2 || p.Done != 2 || p.Running[0].Name != "B" || len(p.Finished) != 2 {
		t.Fatalf("%+v", p)
	}
}

func TestPushTestsQueueDropsPassesBeforeFailures(t *testing.T) {
	t.Parallel()
	r := newIngest("http://x", staticToken("t"), http.DefaultClient, newClock().now, &bytes.Buffer{})
	r.PushTests(model.TestBatch{Finished: []model.TestResult{res(1, "fail")}})
	for i := int64(2); i < int64(testsMaxQueue)+10; i++ {
		r.PushTests(model.TestBatch{Finished: []model.TestResult{res(i, "pass")}})
	}
	f := r.tests.pending.Finished
	if len(f) != testsMaxQueue || f[0].Outcome != "fail" {
		t.Fatalf("len %d first %+v", len(f), f[0])
	}
}

func TestFlushTestsPostsJSONWithBearer(t *testing.T) {
	t.Parallel()
	srv := &testsServer{}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	r := newIngest(ts.URL, staticToken("tok-9"), ts.Client(), newClock().now, &bytes.Buffer{})
	r.PushTests(model.TestBatch{JobID: 7, Seq: 1, Finished: []model.TestResult{res(1, "pass")}})
	r.flushTests(context.Background(), false)
	if len(srv.batches) != 1 || srv.batches[0].JobID != 7 || srv.auth[0] != "Bearer tok-9" || r.tests.pending != nil {
		t.Fatalf("%+v %v", srv.batches, srv.auth)
	}
	r.flushTests(context.Background(), false)
	if len(srv.batches) != 1 {
		t.Fatal("nothing pending must not post")
	}
}

func TestFlushTestsFailureKeepsResultsAndBacksOff(t *testing.T) {
	t.Parallel()
	srv := &testsServer{status: 500}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	clk := newClock()
	var warn bytes.Buffer
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), clk.now, &warn)
	r.PushTests(model.TestBatch{Seq: 1, Finished: []model.TestResult{res(1, "pass")}})
	r.flushTests(context.Background(), false)
	r.PushTests(model.TestBatch{Seq: 2, Finished: []model.TestResult{res(2, "fail")}})
	r.flushTests(context.Background(), false)
	if len(srv.auth) != 1 {
		t.Fatalf("must back off, posts %d", len(srv.auth))
	}
	clk.advance(10 * time.Second)
	srv.mu.Lock()
	srv.status = 0
	srv.mu.Unlock()
	r.flushTests(context.Background(), false)
	if len(srv.batches) != 1 || len(srv.batches[0].Finished) != 2 || srv.batches[0].Seq != 2 {
		t.Fatalf("%+v", srv.batches)
	}
	if strings.Count(warn.String(), "::warning::") != 1 {
		t.Fatalf("warn %q", warn.String())
	}
}

func TestFlushTestsSendsALongQueueInPartsTheServerTakes(t *testing.T) {
	t.Parallel()
	var got []model.TestBatch
	refuse := true
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b model.TestBatch
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil || len(b.Finished) > model.MaxBatchResults {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if refuse && len(got) == 1 {
			refuse = false
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		got = append(got, b)
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(ts.Close)
	clk := newClock()
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), clk.now, &bytes.Buffer{})
	n := int64(0)
	for seq := int64(1); seq <= 3; seq++ {
		b := model.TestBatch{JobID: 7, Seq: seq}
		for range model.MaxBatchResults {
			n++
			b.Finished = append(b.Finished, res(n, "pass"))
		}
		r.PushTests(b)
	}
	r.flushTests(context.Background(), false)
	clk.advance(time.Minute)
	r.flushTests(context.Background(), false)
	if len(got) != 3 || r.tests.pending != nil {
		t.Fatalf("%d batches arrived", len(got))
	}
	next := int64(1)
	for i, b := range got {
		if b.Seq != int64(i)+1 {
			t.Fatalf("batch %d has number %d", i, b.Seq)
		}
		for _, x := range b.Finished {
			if x.Seq != next {
				t.Fatalf("result %d, want %d", x.Seq, next)
			}
			next++
		}
	}
	if next != n+1 {
		t.Fatalf("%d of %d results arrived", next-1, n)
	}
}

func TestFlushTestsStopsOnOldServerButSamplesKeepFlowing(t *testing.T) {
	t.Parallel()
	srv := &testsServer{status: http.StatusNotFound}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	clk := newClock()
	var warn bytes.Buffer
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), clk.now, &warn)
	for i := 0; i < ingestMaxDeny+2; i++ {
		r.PushTests(model.TestBatch{Seq: int64(i), Finished: []model.TestResult{res(int64(i), "pass")}})
		clk.advance(2 * time.Minute)
		r.flushTests(context.Background(), false)
	}
	if !r.tests.off || len(srv.auth) != ingestMaxDeny || strings.Count(warn.String(), "per-test relay stopped") != 1 {
		t.Fatalf("off %v posts %d %q", r.tests.off, len(srv.auth), warn.String())
	}
	r.Push(mk(0, 1, 1))
	r.flush(context.Background())
	if srv.ndjson != 1 || r.off {
		t.Fatalf("samples must still flow: %d off=%v", srv.ndjson, r.off)
	}
}

func TestFlushTestsConflictIsRetriedNotCounted(t *testing.T) {
	t.Parallel()
	srv := &testsServer{status: http.StatusConflict}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	clk := newClock()
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), clk.now, &bytes.Buffer{})
	for i := 0; i < ingestMaxDeny+2; i++ {
		r.PushTests(model.TestBatch{Seq: int64(i)})
		clk.advance(2 * time.Minute)
		r.flushTests(context.Background(), false)
	}
	if r.tests.off {
		t.Fatal("409 means run not known yet and must stay retryable")
	}
}

func TestIngestCloseFlushesTestsOnce(t *testing.T) {
	t.Parallel()
	srv := &testsServer{}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	relay := NewIngestRelay(ts.URL, staticToken("t"), ts.Client(), newClock().now, &bytes.Buffer{})
	relay.(TestsRelay).PushTests(model.TestBatch{Seq: 1, Finished: []model.TestResult{res(1, "fail")}})
	relay.Close(context.Background())
	if len(srv.batches) != 1 {
		t.Fatalf("batches %d", len(srv.batches))
	}
}

type testsRecorder struct {
	recordRelay
	tests []model.TestBatch
}

func (r *testsRecorder) PushTests(b model.TestBatch) { r.tests = append(r.tests, b) }

func TestLoopPushesPerTestBatchesWithJobID(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.json")
	lines := `{"Action":"run","Package":"p","Test":"TestA"}` + "\n" + `{"Action":"run","Package":"p","Test":"TestB"}` + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := &testsRecorder{}
	l := newTestLoop(t, dir, &fakeCollector{}, rec)
	l.jobID = 42
	l.tail = progress.NewTailer(progress.Options{Path: path})
	l.tick()
	l.tick()
	if len(rec.tests) != 1 || rec.tests[0].JobID != 42 || len(rec.tests[0].Running) != 2 {
		t.Fatalf("%+v", rec.tests)
	}
}
