package server

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

func TestTheRoutesWithTheirOwnTimeExistAndTheRestIsBounded(t *testing.T) {
	t.Parallel()
	known := strings.Split(renderRoutes(t), "\n")
	for pattern, limit := range routePatience {
		if !slices.Contains(known, pattern) {
			t.Errorf("%s has a time of its own and is no route", pattern)
		}
		if limit != httpx.Endless && limit <= httpx.RequestPatience {
			t.Errorf("%s has %s, less than every other route", pattern, limit)
		}
		if limit == httpx.Endless && pattern != "GET /api/stream" {
			t.Errorf("%s never ends", pattern)
		}
	}
	doc, err := os.ReadFile("../../docs/SECURITY-MODEL.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"28 seconds for the server to answer", "takes nothing for 15 seconds",
		"10 minutes for a video, a trace and a recording", "5 minutes for the check of the audit log", "30 minutes for its download",
		"16 minutes for an erasure", "11 minutes for a turn of the assistant",
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("docs/SECURITY-MODEL.md does not say %q", want)
		}
	}
}

func TestTheServerSaysThatAnAnswerTookTooLong(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		s := New(Deps{Hub: slowHub{fakeHub: newFakeHub(), delay: time.Hour}, UI: testUI}, Options{Repos: []string{"o/r"}, IngestToken: "tok"})
		start := time.Now()
		rec := do(s.Handler(), http.MethodGet, "/api/run?repo=o/r&id=7&attempt=1", nil)
		var p model.Problem
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took != httpx.RequestPatience || rec.Code != http.StatusGatewayTimeout || p.Code != model.CodeTimedOut {
			t.Errorf("after %s: %d %+v", took, rec.Code, p)
		}
		call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_run","arguments":{"url":"https://github.com/o/r/actions/runs/7"}}}`
		if text, failed := toolText(t, mcpPostReq(s.Handler(), call, withToken)); !failed || !strings.Contains(text, "this took too long") {
			t.Errorf("the tool says %q, failed %v", text, failed)
		}
	})
}

type callers chan net.Conn

func (l callers) Accept() (net.Conn, error) {
	if c, ok := <-l; ok {
		return c, nil
	}
	return nil, net.ErrClosed
}

func (l callers) Close() error {
	close(l)
	return nil
}

func (callers) Addr() net.Addr { return &net.TCPAddr{} }

func TestAStreamThatNobodyReadsGivesItsPlaceBack(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/api/stream?repo=o/r", "/api/stream?answers=true"} {
		synctest.Test(t, func(t *testing.T) {
			s := newTestServer(t, newFakeHub(), nil, Options{})
			srv, l := &http.Server{Handler: s.Handler()}, make(callers, 1)
			go func() { _ = srv.Serve(l) }()
			near, far := net.Pipe()
			l <- far
			if _, err := io.WriteString(near, "GET "+path+" HTTP/1.1\r\nHost: mitoshi.test\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			time.Sleep(httpx.StreamPatience - time.Millisecond)
			if n := s.metrics.Streams.Load(); n != 1 {
				t.Errorf("%s: %d streams are open while the reader has time left, want 1", path, n)
			}
			time.Sleep(2 * time.Millisecond)
			if n := s.metrics.Streams.Load(); n != 0 {
				t.Errorf("%s: a stream that nobody reads keeps its place", path)
			}
			_ = near.Close()
			_ = srv.Close()
		})
	}
}
