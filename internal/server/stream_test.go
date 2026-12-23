package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func mustPrefixes(t *testing.T, cidrs ...string) []netip.Prefix {
	t.Helper()
	var out []netip.Prefix
	for _, c := range cidrs {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

func httpRequest(remote, xff string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = remote
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	return r
}

type sseReader struct {
	sc *bufio.Scanner
}

func (r *sseReader) next(t *testing.T) []string {
	t.Helper()
	var lines []string
	for r.sc.Scan() {
		line := r.sc.Text()
		if line == "" {
			return lines
		}
		lines = append(lines, line)
	}
	t.Fatalf("stream ended: %v", r.sc.Err())
	return nil
}

func openStream(t *testing.T, ts *httptest.Server, path string, hdr map[string]string) (*sseReader, context.CancelFunc, *http.Response) {
	t.Helper()
	return openStreamAt(t, ts.Client(), ts.URL+path, hdr)
}

func openStreamAt(t *testing.T, client *http.Client, address string, hdr map[string]string) (*sseReader, context.CancelFunc, *http.Response) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = resp.Body.Close() })
	return &sseReader{sc: bufio.NewScanner(resp.Body)}, cancel, resp
}

func TestStreamRunsSnapshotThenEvents(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{{RunRef: model.RunRef{ID: 5}, Workflow: "ci"}}
	s := newTestServer(t, hub, nil, Options{PingEvery: 10 * time.Millisecond})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	rd, cancel, resp := openStream(t, ts, "/api/stream?repo=o/r", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("headers: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	first := rd.next(t)
	if len(first) != 1 || !strings.HasPrefix(first[0], "data: ") || !strings.Contains(first[0], `"type":"runs"`) || !strings.Contains(first[0], `"workflow":"ci"`) {
		t.Fatalf("first message = %v", first)
	}

	hub.events <- model.Event{Seq: 42, Rev: 1, Type: model.EventRuns, Data: []model.RunSummary{}}
	var got []string
	for range 20 {
		got = rd.next(t)
		if len(got) > 0 && got[0] != ": ping" {
			break
		}
	}
	if len(got) != 2 || got[0] != "id: 42" || !strings.Contains(got[1], `"seq":42`) {
		t.Fatalf("event message = %v", got)
	}

	cancel()
	select {
	case <-hub.cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("subscription not cancelled after client disconnect")
	}
}

func TestStreamPing(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{PingEvery: 5 * time.Millisecond})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	rd, _, _ := openStream(t, ts, "/api/stream?repo=o/r", nil)
	rd.next(t)
	if got := rd.next(t); len(got) != 1 || got[0] != ": ping" {
		t.Fatalf("ping = %v", got)
	}
}

func TestStreamRunLastEventIDGetsCurrentSnapshot(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.view = model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 7, Attempt: 1}}, Rev: 9}
	s := newTestServer(t, hub, nil, Options{PingEvery: time.Hour})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	rd, _, _ := openStream(t, ts, "/api/stream?repo=o/r&id=7&attempt=1", map[string]string{"Last-Event-ID": "100"})
	first := rd.next(t)
	if len(first) != 1 || !strings.Contains(first[0], `"type":"run.view"`) || !strings.Contains(first[0], `"rev":9`) {
		t.Fatalf("snapshot = %v", first)
	}
	hub.events <- model.Event{Seq: 1, Rev: 3, Type: model.EventRunView}
	hub.events <- model.Event{Seq: 2, Rev: 10, Type: model.EventRunView}
	next := rd.next(t)
	if len(next) != 2 || next[0] != "id: 2" {
		t.Fatalf("stale event not skipped: %v", next)
	}
}

func TestStreamRejectsUnknownRepoAndBadSnapshot(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	s := newTestServer(t, hub, nil, Options{})
	if rec := do(s.Handler(), http.MethodGet, "/api/stream?repo=o/nope", nil); rec.Code != 404 {
		t.Fatalf("unknown repo: %d", rec.Code)
	}
	hub.viewErr = context.DeadlineExceeded
	if rec := do(s.Handler(), http.MethodGet, "/api/stream?repo=o/r&id=7", nil); rec.Code != http.StatusBadGateway {
		t.Fatalf("snapshot error: %d", rec.Code)
	}
}
