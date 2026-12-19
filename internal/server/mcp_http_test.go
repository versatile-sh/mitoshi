package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
)

const mcpInit = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"probe","version":"1"}}}`

func mcpPostReq(h http.Handler, body string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func localMCP(t *testing.T) (http.Handler, *fakeHub, *fakeStore) {
	t.Helper()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1}, Workflow: "ci", Branch: "main"},
		{RunRef: model.RunRef{Repo: "o/r", ID: 2}, Workflow: "ci", Branch: "dev"},
	}
	st := &fakeStore{}
	s := newTestServer(t, hub, st, Options{Mode: core.ModeLocal, IngestToken: "tok"})
	return s.Handler(), hub, st
}

func withToken(r *http.Request) { r.Header.Set("Authorization", "Bearer tok") }

func rpcResult(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return m
}

func toolText(t *testing.T, rec *httptest.ResponseRecorder) (string, bool) {
	t.Helper()
	res := rpcResult(t, rec)["result"].(map[string]any)
	content := res["content"].([]any)[0].(map[string]any)
	return content["text"].(string), res["isError"] == true
}

func TestMCPHTTPRequiresCredentialInLocalMode(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	if rec := mcpPostReq(h, mcpInit, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rec.Code)
	}
	if rec := mcpPostReq(h, mcpInit, func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", rec.Code)
	}
}

func TestMCPHTTPInitializeNegotiatesAndIssuesASession(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	rec := mcpPostReq(h, mcpInit, withToken)
	if rec.Code != http.StatusOK || rec.Header().Get("Mcp-Session-Id") == "" {
		t.Fatalf("initialize: %d %v", rec.Code, rec.Header())
	}
	res := rpcResult(t, rec)["result"].(map[string]any)
	if res["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion = %v", res["protocolVersion"])
	}
	future := strings.Replace(mcpInit, "2025-06-18", "2099-01-01", 1)
	res = rpcResult(t, mcpPostReq(h, future, withToken))["result"].(map[string]any)
	if res["protocolVersion"] != "2025-11-25" {
		t.Fatalf("fallback version = %v", res["protocolVersion"])
	}
}

func TestMCPHTTPToolsListIncludesTheStdioTools(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	rec := mcpPostReq(h, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, withToken)
	tools := rpcResult(t, rec)["result"].(map[string]any)["tools"].([]any)
	have := map[string]bool{}
	for _, raw := range tools {
		have[raw.(map[string]any)["name"].(string)] = true
	}
	for _, name := range []string{"list_runs", "get_run", "analyze_run", "get_fix_prompt", "get_findings", "compare_runs"} {
		if !have[name] {
			t.Fatalf("missing %s in %v", name, have)
		}
	}
}

func TestMCPHTTPCallFiltersAndAudits(t *testing.T) {
	t.Parallel()
	h, _, st := localMCP(t)
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_runs","arguments":{"repo":"o/r","branch":"dev"}}}`
	text, isErr := toolText(t, mcpPostReq(h, call, withToken))
	if isErr || !strings.Contains(text, `"id":2`) || strings.Contains(text, `"id":1,`) {
		t.Fatalf("call = %s", text)
	}
	got := strings.Join(st.auditActions(), ",")
	if !strings.Contains(got, "mcp.tool_call") || !strings.Contains(got, "mcp.read") {
		t.Fatalf("audit = %s", got)
	}
}

func TestMCPHTTPDeniesReposOutsideTheAllowlist(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_runs","arguments":{"repo":"x/y"}}}`
	text, isErr := toolText(t, mcpPostReq(h, call, withToken))
	if !isErr || !strings.Contains(text, "not found") {
		t.Fatalf("call = %s err=%v", text, isErr)
	}
}

func TestMCPHTTPNotificationIsAccepted(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	rec := mcpPostReq(h, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, withToken)
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("notification: %d %q", rec.Code, rec.Body.String())
	}
}

func TestMCPHTTPSessionLifecycle(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	sid := mcpPostReq(h, mcpInit, withToken).Header().Get("Mcp-Session-Id")
	ping := `{"jsonrpc":"2.0","id":2,"method":"ping"}`
	with := func(id string) func(*http.Request) {
		return func(r *http.Request) { withToken(r); r.Header.Set("Mcp-Session-Id", id) }
	}
	if rec := mcpPostReq(h, ping, with(sid)); rec.Code != http.StatusOK {
		t.Fatalf("known session: %d", rec.Code)
	}
	if rec := mcpPostReq(h, ping, with("unknown")); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown session: %d", rec.Code)
	}
	del := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	withToken(del)
	del.Header.Set("Mcp-Session-Id", sid)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, del)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := mcpPostReq(h, ping, with(sid)); rec.Code != http.StatusNotFound {
		t.Fatalf("after delete: %d", rec.Code)
	}
}

func TestMCPHTTPRejectsBadTransportInput(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	cases := map[string]struct {
		body   string
		mutate func(*http.Request)
		want   int
	}{
		"content type":  {mcpInit, func(r *http.Request) { withToken(r); r.Header.Set("Content-Type", "text/plain") }, http.StatusUnsupportedMediaType},
		"version":       {mcpInit, func(r *http.Request) { withToken(r); r.Header.Set("MCP-Protocol-Version", "1999-01-01") }, http.StatusBadRequest},
		"foreign":       {mcpInit, func(r *http.Request) { withToken(r); r.Header.Set("Origin", "https://evil.example") }, http.StatusForbidden},
		"empty":         {"", withToken, http.StatusBadRequest},
		"empty batch":   {"[]", withToken, http.StatusBadRequest},
		"oversize body": {`{"jsonrpc":"2.0","id":1,"method":"` + strings.Repeat("a", mcpapi.MaxRequest) + `"}`, withToken, http.StatusRequestEntityTooLarge},
	}
	for name, c := range cases {
		if rec := mcpPostReq(h, c.body, c.mutate); rec.Code != c.want {
			t.Errorf("%s: %d want %d", name, rec.Code, c.want)
		}
	}
	get := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	withToken(get)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("get: %d", rec.Code)
	}
}

func TestMCPHTTPBatchAndStreamedReply(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	rec := mcpPostReq(h, `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"ping"}]`, withToken)
	var out []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out) != 2 {
		t.Fatalf("batch %q: %v", rec.Body.String(), err)
	}
	rec = mcpPostReq(h, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, func(r *http.Request) { withToken(r); r.Header.Set("Accept", "text/event-stream") })
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" || !strings.HasPrefix(rec.Body.String(), "event: message\ndata: {") {
		t.Fatalf("sse: %q %q", ct, rec.Body.String())
	}
}

func TestMCPHTTPClientsAreListedWithTransport(t *testing.T) {
	t.Parallel()
	h, _, _ := localMCP(t)
	sid := mcpPostReq(h, mcpInit, withToken).Header().Get("Mcp-Session-Id")
	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_runs","arguments":{"repo":"o/r"}}}`
	mcpPostReq(h, call, func(r *http.Request) { withToken(r); r.Header.Set("Mcp-Session-Id", sid) })
	doc := decode(t, send(h, http.MethodGet, "/api/integrations", ""))
	mcpDoc := doc["mcp"].(map[string]any)
	httpView, ok := mcpDoc["http"].(map[string]any)
	if !ok || !strings.HasSuffix(httpView["url"].(string), "/mcp") || httpView["auth"] != "bearer" {
		t.Fatalf("http = %v", mcpDoc["http"])
	}
	clients := mcpDoc["clients"].([]any)
	if len(clients) != 1 {
		t.Fatalf("clients = %v", clients)
	}
	c := clients[0].(map[string]any)
	if c["transport"] != "http" || c["name"] != "probe" || c["calls"] != float64(1) {
		t.Fatalf("client = %v", c)
	}
	if strings.Contains(c["id"].(string), sid) {
		t.Fatal("session id leaked into the client list")
	}
}

func TestMCPHTTPTeamModeAuthorizesPerRepository(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	f.readable["tok-alice|o/r"] = true
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/r", ID: 9}}}
	hub.runs["o/secret"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/secret", ID: 8}}}
	s := f.server(t, hub, "o/r", "o/secret")
	h := s.Handler()
	if rec := mcpPostReq(h, mcpInit, nil); rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	c := login(t, f, h)
	as := func(r *http.Request) { r.AddCookie(c); r.Header.Set("Origin", "https://va.example.com") }
	allowed := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_runs","arguments":{"repo":"o/r"}}}`
	if text, isErr := toolText(t, mcpPostReq(h, allowed, as)); isErr || !strings.Contains(text, `"id":9`) {
		t.Fatalf("allowed = %s", text)
	}
	denied := strings.Replace(allowed, `"o/r"`, `"o/secret"`, 1)
	if text, isErr := toolText(t, mcpPostReq(h, denied, as)); !isErr || strings.Contains(text, `"id":8`) {
		t.Fatalf("denied = %s", text)
	}
	cross := func(r *http.Request) { as(r); r.Header.Set("Origin", "https://evil.example") }
	if rec := mcpPostReq(h, allowed, cross); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin cookie: %d", rec.Code)
	}
}
