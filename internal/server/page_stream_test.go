package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

func (s *Server) answered(reader, path string) {
	ctx, open := s.deps.Answers.Open(context.Background(), reader, path)
	defer open.Close()
	trail.Used(ctx, path, s.now())
}

func (r *sseReader) answer(t *testing.T) string {
	t.Helper()
	for range 50 {
		for _, line := range r.next(t) {
			if strings.Contains(line, `"type":"answer"`) {
				return line
			}
		}
	}
	t.Fatal("the page was told nothing")
	return ""
}

func (r *sseReader) ended(t *testing.T) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		for r.sc.Scan() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream goes on")
	}
}

func TestAPageLearnsFromTheStreamWhatChangedBehindItsAnswer(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/api/stream?answers=true", "/api/stream?repo=o/r"} {
		s := newTestServer(t, newFakeHub(), nil, Options{PingEvery: time.Hour})
		ts := httptest.NewServer(s.Handler())
		t.Cleanup(ts.Close)
		s.answered("", "pr?repo=o/r&number=1")
		rd, _, resp := openStream(t, ts, path, nil)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("%s: %d %q", path, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		rd.next(t)
		s.deps.Answers.Checked(t.Context(), "o/r", "pr?repo=o/r&number=1", trail.Changed)
		got := rd.answer(t)
		if !strings.Contains(got, `"data":{"path":"pr?repo=o/r\u0026number=1","at":"`) || !strings.Contains(got, `"changed":true`) {
			t.Errorf("%s: told %s", path, got)
		}
	}
}

func TestAPersonIsToldOnlyOfTheirOwnAnswersAndOfWhatTheyMayRead(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	ts := httptest.NewServer(f.h)
	t.Cleanup(ts.Close)
	cookie := auth.SessionCookie + "=" + c.Value
	alice, page := f.srv.readerOf(&http.Request{Header: http.Header{"Cookie": {cookie}}})
	if !page {
		t.Fatal("a signed-in person has no page")
	}
	for path, reader := range map[string]string{"pr?repo=o/secret&number=1": alice, "a?repo=o/web": "bob", "b?repo=%zz": alice, "runs?repo=o/web": alice} {
		f.srv.answered(reader, path)
	}
	rd, _, resp := openStream(t, ts, "/api/stream?answers=true", map[string]string{"Cookie": cookie})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	rd.next(t)
	for _, path := range []string{"a?repo=o/web", "b?repo=%zz", "pr?repo=o/secret&number=1", "runs?repo=o/web"} {
		f.srv.deps.Answers.Checked(t.Context(), "", path, trail.Changed)
	}
	if got := rd.answer(t); !strings.Contains(got, `"path":"runs?repo=o/web"`) {
		t.Errorf("told %s", got)
	}
}

func TestTheStreamOfAPageNeedsASessionAndEndsWithIt(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	f.srv.opt.PingEvery = 10 * time.Millisecond
	f.srv.resyncAPI()
	ts := httptest.NewServer(f.h)
	t.Cleanup(ts.Close)
	if rec := do(f.h, http.MethodGet, "/api/stream?answers=true", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session: %d", rec.Code)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/runs", nil)
	r.AddCookie(c)
	if _, page := f.srv.readerOf(r.WithContext(auth.WithTokenIdentity(r.Context(), auth.TokenIdentity{}))); page {
		t.Error("a caller with a token counts as a page")
	}
	rd, _, resp := openStream(t, ts, "/api/stream?answers=true", map[string]string{"Cookie": auth.SessionCookie + "=" + c.Value})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	rd.next(t)
	if n := f.auth.RevokeLogin("alice"); n != 1 {
		t.Fatalf("revoked %d sessions", n)
	}
	rd.ended(t)
}

func TestTheStreamsOfPagesLeaveRoomForTheRuns(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{PingEvery: time.Hour, MaxStreams: 2})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	for i, tc := range []struct {
		path string
		want int
	}{
		{"/api/stream?answers=true", http.StatusOK},
		{"/api/stream?answers=true", http.StatusServiceUnavailable},
		{"/api/stream?repo=o/r", http.StatusOK},
		{"/api/stream?repo=o/r", http.StatusServiceUnavailable},
	} {
		if _, _, resp := openStream(t, ts, tc.path, nil); resp.StatusCode != tc.want {
			t.Errorf("stream %d, %s: %d, want %d", i+1, tc.path, resp.StatusCode, tc.want)
		}
	}
	if got := s.metrics.Streams.Load(); got != 2 {
		t.Errorf("%d streams are counted, want 2", got)
	}
}
