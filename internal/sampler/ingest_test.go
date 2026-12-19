package sampler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type ingestServer struct {
	mu      sync.Mutex
	auth    []string
	batches [][]model.Sample
	status  int
}

func (s *ingestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auth = append(s.auth, r.Header.Get("Authorization"))
	if r.URL.Path != "/api/ingest" || r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-ndjson" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if s.status != 0 && s.status != 200 {
		w.WriteHeader(s.status)
		return
	}
	var batch []model.Sample
	sc := bufio.NewScanner(r.Body)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var m model.Sample
		if json.Unmarshal(sc.Bytes(), &m) == nil {
			batch = append(batch, m)
		}
	}
	s.batches = append(s.batches, batch)
	w.WriteHeader(http.StatusNoContent)
}

func TestIngestPostsNDJSONWithBearer(t *testing.T) {
	t.Parallel()
	srv := &ingestServer{}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	clk := newClock()
	r := newIngest(ts.URL+"/", staticToken("tok-1"), ts.Client(), clk.now, &bytes.Buffer{})
	r.Push(mk(0, 1, 1))
	r.Push(mk(1, 2, 2))
	r.flush(context.Background())
	if len(srv.batches) != 1 || len(srv.batches[0]) != 2 || srv.auth[0] != "Bearer tok-1" {
		t.Fatalf("batches %d auth %v", len(srv.batches), srv.auth)
	}
	r.flush(context.Background())
	if len(srv.batches) != 1 {
		t.Fatal("an empty queue must not post")
	}
}

func TestIngestCadenceAndQueueBound(t *testing.T) {
	t.Parallel()
	clk := newClock()
	r := newIngest("http://unused", staticToken("t"), http.DefaultClient, clk.now, &bytes.Buffer{})
	r.max = 3
	r.Push(mk(0, 1, 1))
	if len(r.kick) != 0 {
		t.Fatal("kicked before 5 s")
	}
	clk.advance(6 * time.Second)
	for i := 1; i <= 5; i++ {
		r.Push(mk(i, 1, 1))
	}
	if len(r.kick) != 1 {
		t.Fatal("not kicked after 5 s")
	}
	if len(r.queue) != 3 || r.queue[0].Seq != 3 {
		t.Fatalf("queue must keep the newest 3: %+v", r.queue)
	}
}

func TestIngestFailureRequeuesAndWarnsOnce(t *testing.T) {
	t.Parallel()
	srv := &ingestServer{status: 500}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	var warn bytes.Buffer
	r := newIngest(ts.URL, staticToken("secret-token"), ts.Client(), newClock().now, &warn)
	r.Push(mk(0, 1, 1))
	r.flush(context.Background())
	r.flush(context.Background())
	if len(r.queue) != 1 {
		t.Fatalf("queue = %d", len(r.queue))
	}
	if strings.Count(warn.String(), "::warning::") != 1 || strings.Contains(warn.String(), "secret-token") {
		t.Fatalf("warnings: %q", warn.String())
	}
	srv.mu.Lock()
	srv.status = 0
	srv.mu.Unlock()
	r.flush(context.Background())
	if len(srv.batches) != 1 || len(r.queue) != 0 {
		t.Fatalf("recovery: batches %d queue %d", len(srv.batches), len(r.queue))
	}
}

func TestIngestCloseFlushes(t *testing.T) {
	t.Parallel()
	srv := &ingestServer{}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	relay := NewIngestRelay(ts.URL, staticToken("t"), ts.Client(), newClock().now, &bytes.Buffer{})
	relay.Push(mk(0, 1, 1))
	relay.Close(context.Background())
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.batches) != 1 {
		t.Fatalf("batches = %d", len(srv.batches))
	}
}

func jwt(exp int64) string {
	p, _ := json.Marshal(map[string]int64{"exp": exp})
	return "h." + base64.RawURLEncoding.EncodeToString(p) + ".s"
}

func TestOIDCTokenFetchCachesAndRefreshesBeforeExpiry(t *testing.T) {
	t.Parallel()
	clk := newClock()
	var mu sync.Mutex
	var hits int
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return hits
	}
	var gotAuth, gotQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		n := hits
		gotAuth, gotQuery = r.Header.Get("Authorization"), r.URL.RawQuery
		mu.Unlock()
		fmt.Fprintf(w, `{"value":%q}`, jwt(epoch.Add(time.Duration(n)*10*time.Minute).Unix()))
	}))
	t.Cleanup(ts.Close)
	env := map[string]string{"ACTIONS_ID_TOKEN_REQUEST_URL": ts.URL + "/token?api-version=2", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": "req-tok"}
	src, err := NewTokenSource(func(k string) string { return env[k] }, ts.Client(), clk.now, "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := src.Token(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	auth, query := gotAuth, gotQuery
	mu.Unlock()
	if auth != "Bearer req-tok" || !strings.Contains(query, "audience=mitoshi") || !strings.Contains(query, "api-version=2") {
		t.Fatalf("request: %q %q", auth, query)
	}
	b, _ := src.Token(context.Background())
	if a != b || count() != 1 {
		t.Fatalf("not cached: hits %d", count())
	}
	clk.advance(9*time.Minute + 30*time.Second)
	c, _ := src.Token(context.Background())
	if c == a || count() != 2 {
		t.Fatalf("not refreshed before expiry: hits %d", count())
	}
}

func TestTokenSourceEnvOverrideAndMissing(t *testing.T) {
	t.Parallel()
	src, err := NewTokenSource(func(k string) string {
		if k == IngestTokenEnv {
			return "local"
		}
		return ""
	}, nil, newClock().now, "")
	if err != nil {
		t.Fatal(err)
	}
	if tok, _ := src.Token(context.Background()); tok != "local" {
		t.Fatalf("token = %q", tok)
	}
	if _, err := NewTokenSource(func(string) string { return "" }, nil, newClock().now, ""); err == nil {
		t.Fatal("missing OIDC variables accepted")
	}
}

func TestOIDCRejectsBadStatus(t *testing.T) {
	t.Parallel()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	t.Cleanup(ts.Close)
	src := &oidcToken{requestURL: ts.URL, requestToken: "t", client: ts.Client(), now: newClock().now}
	if _, err := src.Token(context.Background()); err == nil || strings.Contains(err.Error(), ts.URL) {
		t.Fatalf("err = %v", err)
	}
}

func TestTokenExpiryFallback(t *testing.T) {
	t.Parallel()
	now := epoch
	if got := tokenExpiry("not-a-jwt", now); !got.Equal(now.Add(5 * time.Minute)) {
		t.Fatalf("got %v", got)
	}
}

func TestIngestBacksOffOnFailureAndResetsOnSuccess(t *testing.T) {
	t.Parallel()
	srv := &ingestServer{status: 503}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), newClock().now, &bytes.Buffer{})
	for _, want := range []time.Duration{10 * time.Second, 20 * time.Second, 40 * time.Second, time.Minute, time.Minute} {
		r.Push(mk(0, 1, 1))
		r.flush(context.Background())
		if r.every != want {
			t.Fatalf("every = %v, want %v", r.every, want)
		}
	}
	srv.mu.Lock()
	srv.status = 0
	srv.mu.Unlock()
	r.flush(context.Background())
	if r.every != ingestEvery || len(r.queue) != 0 {
		t.Fatalf("every = %v queue = %d", r.every, len(r.queue))
	}
}

func TestIngestSendsLargeQueueInBoundedChunks(t *testing.T) {
	t.Parallel()
	srv := &ingestServer{}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), newClock().now, &bytes.Buffer{})
	for i := 0; i < ingestChunk*2+10; i++ {
		r.Push(mk(i, 1, 1))
	}
	r.flush(context.Background())
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if len(srv.batches) != 3 || len(srv.batches[0]) != ingestChunk || len(srv.batches[2]) != 10 {
		t.Fatalf("batches = %d", len(srv.batches))
	}
}

func TestIngestKeepsUnsentChunksWhenOneFails(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(ts.Close)
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), newClock().now, &bytes.Buffer{})
	for i := 0; i < ingestChunk*3; i++ {
		r.Push(mk(i, 1, 1))
	}
	r.flush(context.Background())
	if len(r.queue) != ingestChunk*2 || r.queue[0].Seq != ingestChunk {
		t.Fatalf("queue = %d first seq %d", len(r.queue), r.queue[0].Seq)
	}
}

func TestTokenSourceUsesConfiguredAudience(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var query string
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		query = r.URL.RawQuery
		mu.Unlock()
		fmt.Fprintf(w, `{"value":%q}`, jwt(time.Now().Add(10*time.Minute).Unix()))
	}))
	t.Cleanup(ts.Close)
	env := map[string]string{"ACTIONS_ID_TOKEN_REQUEST_URL": ts.URL + "/token", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": "req-tok"}
	src, err := NewTokenSource(func(k string) string { return env[k] }, ts.Client(), time.Now, "https://mitoshi.example.org")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Token(context.Background()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(query, "audience=https%3A%2F%2Fmitoshi.example.org") {
		t.Fatalf("query = %q", query)
	}
}

func TestIngestStopsAfterRepeatedPermanentRejections(t *testing.T) {
	t.Parallel()
	srv := &ingestServer{status: http.StatusUnauthorized}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	var warn bytes.Buffer
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), newClock().now, &warn)
	for i := 0; i < ingestMaxDeny+3; i++ {
		r.Push(mk(0, 1, 1))
		r.flush(context.Background())
	}
	srv.mu.Lock()
	hits := len(srv.auth)
	srv.mu.Unlock()
	if hits != ingestMaxDeny || !r.off || len(r.queue) != 0 {
		t.Fatalf("hits %d off %v queue %d", hits, r.off, len(r.queue))
	}
	if !strings.Contains(warn.String(), "ingest relay stopped") {
		t.Fatalf("warnings: %q", warn.String())
	}
}

func TestIngestKeepsRetryingTransientStatuses(t *testing.T) {
	t.Parallel()
	srv := &ingestServer{status: http.StatusTooManyRequests}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	r := newIngest(ts.URL, staticToken("t"), ts.Client(), newClock().now, &bytes.Buffer{})
	for i := 0; i < ingestMaxDeny+2; i++ {
		r.Push(mk(0, 1, 1))
		r.flush(context.Background())
	}
	if r.off {
		t.Fatal("relay stopped on 429")
	}
}
