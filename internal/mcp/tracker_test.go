package mcp

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type sink struct {
	mu   sync.Mutex
	seen []Session
}

func (s *sink) Report(_ context.Context, x Session) {
	s.mu.Lock()
	s.seen = append(s.seen, x)
	s.mu.Unlock()
}

func (s *sink) all() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Session(nil), s.seen...)
}

func TestSessionTracksClientAndCalls(t *testing.T) {
	t.Parallel()
	rep := &sink{}
	in := strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"claude-code","version":"2.1"}}}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_runs","arguments":{"repo":"o/r"}}}` + "\n")
	if err := serveWith(context.Background(), in, io.Discard, &fakeBackend{}, "test", rep); err != nil {
		t.Fatal(err)
	}
	got := rep.all()
	if len(got) < 3 {
		t.Fatalf("reports = %d, want initialize, call and close", len(got))
	}
	last := got[len(got)-1]
	if !last.Closed || last.ClientName != "claude-code" || last.ClientVersion != "2.1" || last.Calls != 1 || last.LastTool != "list_runs" {
		t.Fatalf("last report = %+v", last)
	}
	if last.Transport != "stdio" || last.ID == "" || last.LastCallAt == nil {
		t.Fatalf("last report = %+v", last)
	}
}

func TestSessionWithoutReporterStillServes(t *testing.T) {
	t.Parallel()
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")
	if err := serveWith(context.Background(), in, io.Discard, &fakeBackend{}, "test", nil); err != nil {
		t.Fatal(err)
	}
}

func TestTrackerClipsClientStrings(t *testing.T) {
	t.Parallel()
	tr := newTracker(time.Now, nil)
	tr.initialized(strings.Repeat("a", 500), "1", "p")
	if got := len(tr.snapshot().ClientName); got != maxFieldLen {
		t.Fatalf("name length = %d", got)
	}
}

func TestToolsListsEveryTool(t *testing.T) {
	t.Parallel()
	got := Tools()
	names := map[string]bool{}
	for _, x := range got {
		if x.Description == "" {
			t.Fatalf("tool %s has no description", x.Name)
		}
		names[x.Name] = true
	}
	for _, want := range []string{"list_runs", "get_run", "analyze_run", "get_fix_prompt", "get_findings", "compare_runs"} {
		if !names[want] {
			t.Fatalf("missing tool %s", want)
		}
	}
}

func TestReportEndpointValidatesTheServer(t *testing.T) {
	t.Parallel()
	none := func(string) string { return "" }
	if got, err := reportEndpoint("", none); err != nil || got == "" {
		t.Fatalf("default = %q, %v", got, err)
	}
	if _, err := reportEndpoint("http://example.com:7788", none); err == nil {
		t.Fatal("a non-loopback server must be refused")
	}
	env := func(k string) string {
		if k == "MITOSHI_SERVER" {
			return "http://127.0.0.1:9000"
		}
		return ""
	}
	if got, err := reportEndpoint("", env); err != nil || got != "http://127.0.0.1:9000" {
		t.Fatalf("env = %q, %v", got, err)
	}
}
