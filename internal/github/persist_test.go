package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type memCache struct {
	mu sync.Mutex
	m  map[string]model.CacheEntry
}

func (c *memCache) GetCache(_ context.Context, kind, key string) (model.CacheEntry, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[kind+"|"+key]
	return e, ok, nil
}

func (c *memCache) PutCache(_ context.Context, kind, key string, e model.CacheEntry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]model.CacheEntry{}
	}
	c.m[kind+"|"+key] = e
	return nil
}

func TestCompletedRunAndJobsAreFetchedOnceAcrossRestarts(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Path, "/jobs"):
			_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"status":"completed"}]}`)
		default:
			_, _ = fmt.Fprint(w, `{"id":5,"status":"completed","conclusion":"success"}`)
		}
	}))
	defer srv.Close()
	cache := &memCache{}
	for i := 0; i < 2; i++ {
		c := NewClient("tok", srv.URL)
		c.SetCache(cache)
		var hits atomic.Int32
		c.OnRead(func(repo string, kind ReadKind) {
			if repo == "o/r" && kind == ReadCached {
				hits.Add(1)
			}
		})
		var out map[string]any
		if err := c.GetJSON(context.Background(), "/repos/o/r/actions/runs/5/attempts/1", &out); err != nil {
			t.Fatal(err)
		}
		if err := c.GetJSON(context.Background(), "/repos/o/r/actions/runs/5/attempts/1/jobs?per_page=100", &out); err != nil {
			t.Fatal(err)
		}
		if i == 1 && hits.Load() != 2 {
			t.Fatalf("restart hits = %d, want 2", hits.Load())
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("GitHub calls = %d, want 2 (one per URL, none after the restart)", calls.Load())
	}
}

func TestRunningRunIsRevalidatedNotFrozen(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("ETag", `"a"`)
		_, _ = fmt.Fprint(w, `{"id":5,"status":"in_progress"}`)
	}))
	defer srv.Close()
	c := NewClient("tok", srv.URL)
	c.SetCache(&memCache{})
	var out map[string]any
	for i := 0; i < 2; i++ {
		if err := c.GetJSON(context.Background(), "/repos/o/r/actions/runs/5/attempts/1", &out); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2", calls.Load())
	}
}

func TestHistoryJobsAreImmutableOnceTheListMarkedTheRunDone(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if strings.HasSuffix(r.URL.Path, "/runs") {
			w.Header().Set("ETag", `"l"`)
			_, _ = fmt.Fprint(w, `{"workflow_runs":[{"id":7,"run_attempt":1,"status":"completed","conclusion":"success"}]}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"jobs":[{"id":1,"status":"completed"}]}`)
	}))
	defer srv.Close()
	cache := &memCache{}
	for i := 0; i < 2; i++ {
		c := NewClient("tok", srv.URL)
		c.SetCache(cache)
		var out map[string]any
		if i == 0 {
			if err := c.GetJSON(context.Background(), "/repos/o/r/actions/workflows/ci.yml/runs?per_page=5", &out); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.GetJSON(context.Background(), "/repos/o/r/actions/runs/7/attempts/1/jobs?per_page=100", &out); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 (list once, jobs once)", calls.Load())
	}
}

func TestARunThatWaitsForAnApprovalIsNotOver(t *testing.T) {
	var approved atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		run, jobs := `{"id":7,"run_attempt":1,"status":"completed","conclusion":"action_required"}`, `[]`
		if approved.Load() {
			run, jobs = `{"id":7,"run_attempt":1,"status":"in_progress","conclusion":null}`, `[{"id":1,"name":"build","status":"in_progress"}]`
		}
		w.Header().Set("ETag", strconv.Quote(strconv.FormatBool(approved.Load())))
		switch r.URL.Path {
		case "/repos/o/r/actions/runs":
			_, _ = fmt.Fprintf(w, `{"workflow_runs":[%s]}`, run)
		case "/repos/o/r/actions/runs/7/attempts/1/jobs":
			_, _ = fmt.Fprintf(w, `{"jobs":%s}`, jobs)
		default:
			_, _ = fmt.Fprint(w, run)
		}
	}))
	defer srv.Close()
	c := NewClient("tok", srv.URL)
	c.SetCache(&memCache{})
	src := NewSource(c)
	read := func() model.Run {
		t.Helper()
		if _, err := src.ListRuns(t.Context(), "o/r", model.ListOptions{}); err != nil {
			t.Fatal(err)
		}
		run, err := src.GetRun(t.Context(), "o/r", 7, 1)
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	if run := read(); run.Conclusion != "action_required" || len(run.Jobs) != 0 {
		t.Fatalf("before the approval: %s, %d jobs", run.Conclusion, len(run.Jobs))
	}
	approved.Store(true)
	if run := read(); run.Status != model.StatusInProgress || len(run.Jobs) != 1 {
		t.Fatalf("after the approval the run is still %s %s with %d jobs, want it in progress with its job", run.Status, run.Conclusion, len(run.Jobs))
	}
}

func TestStaleReadServesPersistedBodyAndRevalidates(t *testing.T) {
	var calls atomic.Int32
	done := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		defer func() { done <- struct{}{} }()
		if r.Header.Get("If-None-Match") == `"a"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"a"`)
		_, _ = fmt.Fprint(w, `{"n":1}`)
	}))
	defer srv.Close()
	cache := &memCache{}
	first := NewClient("tok", srv.URL)
	first.SetCache(cache)
	var out map[string]any
	if err := first.GetJSON(context.Background(), "/repos/o/r/branches", &out); err != nil {
		t.Fatal(err)
	}
	<-done
	second := NewClient("tok", srv.URL)
	second.now = func() time.Time { return time.Now().Add(checkGap) }
	second.SetCache(cache)
	if err := second.GetJSON(WithStale(context.Background()), "/repos/o/r/branches", &out); err != nil {
		t.Fatal(err)
	}
	if out["n"] != float64(1) {
		t.Fatalf("stale body = %v", out)
	}
	<-done
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 (one fetch, one background revalidation)", calls.Load())
	}
}

func TestAnAnswerThatGrewTooBigForTheMemoryLeavesNoOlderOneThere(t *testing.T) {
	c := NewClient("tok", "https://github.test")
	small, other := cacheEntry{body: []byte("old")}, cacheEntry{body: []byte("other")}
	c.remember("a", small)
	c.remember("b", other)
	c.remember("a", cacheEntry{body: make([]byte, maxEntryBytes+1)})
	if _, held := c.cache["a"]; held || c.bytes != len(other.body) || !slices.Equal(c.order, []string{"b"}) {
		t.Fatalf("held %v, %d bytes in the order %v; want only the other answer", held, c.bytes, c.order)
	}
	c.remember("a", small)
	if got, held := c.cache["a"]; !held || string(got.body) != "old" || c.bytes != len(small.body)+len(other.body) {
		t.Fatalf("held %v, %d bytes; want the answer that fits again", held, c.bytes)
	}
}

func TestNotFoundIsRemembered(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c := NewClient("tok", srv.URL)
	var out map[string]any
	for i := 0; i < 3; i++ {
		var ae *APIError
		if err := c.GetJSON(context.Background(), "/repos/o/r/branches/main/protection/required_status_checks", &out); !errors.As(err, &ae) || ae.Status != 404 {
			t.Fatalf("err = %v", err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}
