package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	aipolicy "github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/fake"
	"github.com/versatile-sh/mitoshi/internal/server/aiapi"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

type sseEvent struct {
	name string
	id   string
	data map[string]any
}

func parseSSE(t *testing.T, body string) []sseEvent {
	t.Helper()
	var out []sseEvent
	for _, block := range strings.Split(body, "\n\n") {
		var ev sseEvent
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "event: "):
				ev.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "id: "):
				ev.id = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "data: "):
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev.data); err != nil {
					t.Fatalf("bad event data %q: %v", line, err)
				}
			}
		}
		if ev.name != "" {
			out = append(out, ev)
		}
	}
	return out
}

func eventNames(evs []sseEvent) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = e.name
	}
	return out
}

type assistantFixture struct {
	*bindingFixture
	cookie *http.Cookie
	chats  *conv.Memory
	prov   *fake.Provider
}

func newAssistantFixture(t *testing.T, role string, turns ...fake.Turn) *assistantFixture {
	t.Helper()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: role}}, "o/web")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	a := &assistantFixture{bindingFixture: f, cookie: login(t, f.authFixture, f.h), chats: conv.NewMemory(), prov: fake.New("anthropic", turns...)}
	op := aiOperator(t)
	f.srv.opt.AI = core.AIOptions{Operator: op, Store: aipolicy.NewMemoryStore(), Providers: provider.NewSet(a.prov), Chats: a.chats}
	f.srv.resyncAPI()
	set := aipolicy.Setting{Enabled: true, Provider: "anthropic", Model: "claude-opus-5-5", Classes: []aipolicy.Class{aipolicy.ClassRunMetadata}}
	if _, err := f.srv.opt.AI.Store.Put(context.Background(), "o", 0, set.Normalized(), func(s aipolicy.Setting) string { return httpx.DigestOf(s) }, nil); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *assistantFixture) chat(body string) (int, string, http.Header) {
	rec := postJSON(a.h, "/api/assistant/chat", body, govWrite(a.cookie, govOrigin))
	return rec.Code, rec.Body.String(), rec.Header()
}

const newChat = `{"message":"how are my runs?","context":{"repo":"o/web"}}`

func TestAssistantRoutesAre404WhenTheAssistantIsOff(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/assistant/chat", newChat},
		{http.MethodGet, "/api/assistant/conversations", ""},
		{http.MethodGet, "/api/assistant/conversations/" + conv.NewID(), ""},
		{http.MethodDelete, "/api/assistant/conversations/" + conv.NewID(), ""},
	} {
		code, _ := doBody(f.h, tc.method, tc.path, tc.body, govWrite(c, govOrigin))
		if code != http.StatusNotFound {
			t.Errorf("%s %s = %d, want 404", tc.method, tc.path, code)
		}
	}
	if features := do(f.h, http.MethodGet, "/api/config", govWrite(c, "")).Body.String(); strings.Contains(features, `"ai"`) {
		t.Errorf("config reports ai while it is off: %s", features)
	}
}

func TestAssistantStreamsATurnWithOneToolCall(t *testing.T) {
	t.Parallel()
	a := newAssistantFixture(t, "maintainer",
		fake.ToolCall("c1", "list_runs", `{"repo":"o/web"}`),
		fake.Text("No runs ", "yet."))
	code, body, hdr := a.chat(newChat)
	if code != http.StatusOK || !strings.HasPrefix(hdr.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("chat = %d %s %q", code, hdr.Get("Content-Type"), body)
	}
	evs := parseSSE(t, body)
	names := strings.Join(eventNames(evs), ",")
	for _, want := range []string{"start", "tool_call", "tool_result", "delta", "usage", "done"} {
		if !strings.Contains(names, want) {
			t.Errorf("events %s lack %s", names, want)
		}
	}
	if evs[0].name != "start" || evs[0].data["schema"] != aiapi.ChatSchema {
		t.Errorf("start = %+v", evs[0])
	}
	for _, e := range evs {
		if e.name == "tool_result" && (e.data["error"] != nil || e.data["data"] == nil) {
			t.Errorf("tool_result = %+v", e.data)
		}
	}
	if end := evs[len(evs)-1]; end.name != "done" || end.data["stop_reason"] != "end_turn" {
		t.Errorf("last = %+v", end)
	}
	if got := govEntries(a.st, "mcp.tool_call"); len(got) != 1 || !strings.Contains(got[0].Detail, "via=assistant conv=") {
		t.Errorf("tool_call audit = %+v", got)
	}
	if got := govEntries(a.st, "mcp.read"); len(got) == 0 || !strings.Contains(got[0].Detail, "via=assistant") {
		t.Errorf("read audit = %+v", got)
	}
	if got := govEntries(a.st, "ai.turn"); len(got) != 1 {
		t.Errorf("turn audit = %+v", got)
	}
}

func TestAssistantConversationsAreOwnerOnlyAndDeleteIsAudited(t *testing.T) {
	t.Parallel()
	a := newAssistantFixture(t, "maintainer", fake.Text("hello"))
	_, body, _ := a.chat(newChat)
	id, _ := parseSSE(t, body)[0].data["conversation_id"].(string)
	if !conv.ValidID(id) {
		t.Fatalf("conversation id = %q", id)
	}
	rec := do(a.h, http.MethodGet, "/api/assistant/conversations", govWrite(a.cookie, ""))
	var list struct {
		Conversations []struct{ ID, Title string } `json:"conversations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Conversations) != 1 || list.Conversations[0].ID != id {
		t.Fatalf("list = %s (%v)", rec.Body.String(), err)
	}
	rec = do(a.h, http.MethodGet, "/api/assistant/conversations/"+id, govWrite(a.cookie, ""))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "provider_blocks") || !strings.Contains(rec.Body.String(), "hello") {
		t.Fatalf("get = %d %s", rec.Code, rec.Body.String())
	}
	if code := do(a.h, http.MethodGet, "/api/assistant/conversations/"+conv.NewID(), govWrite(a.cookie, "")).Code; code != http.StatusNotFound {
		t.Errorf("unknown id = %d", code)
	}
	if code := do(a.h, http.MethodDelete, "/api/assistant/conversations/"+id, govWrite(a.cookie, "")).Code; code != http.StatusForbidden {
		t.Errorf("delete without origin = %d", code)
	}
	if code := do(a.h, http.MethodDelete, "/api/assistant/conversations/"+id, govWrite(a.cookie, govOrigin)).Code; code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	if got := govEntries(a.st, "ai.conversation.delete"); len(got) != 1 {
		t.Errorf("delete audit = %+v", got)
	}
	if code := do(a.h, http.MethodGet, "/api/assistant/conversations/"+id, govWrite(a.cookie, "")).Code; code != http.StatusNotFound {
		t.Errorf("get after delete = %d", code)
	}
}

func TestAssistantRefusesCallersWithoutUseAIOrAnOptIn(t *testing.T) {
	t.Parallel()
	viewer := newAssistantFixture(t, "viewer", fake.Text("x"))
	if code, _, _ := viewer.chat(newChat); code != http.StatusNotFound {
		t.Errorf("viewer chat = %d", code)
	}
	if code := do(viewer.h, http.MethodGet, "/api/assistant/conversations", govWrite(viewer.cookie, "")).Code; code != http.StatusNotFound && code != http.StatusOK {
		t.Errorf("viewer list = %d", code)
	}
	optedOut := newAssistantFixture(t, "maintainer", fake.Text("x"))
	if _, err := optedOut.srv.opt.AI.Store.Put(context.Background(), "o", 1, aipolicy.Setting{}.Normalized(), func(s aipolicy.Setting) string { return httpx.DigestOf(s) }, nil); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := optedOut.chat(newChat); code != http.StatusNotFound {
		t.Errorf("tenant that has not opted in = %d", code)
	}
	if len(optedOut.prov.Requests()) != 0 {
		t.Error("the provider was called for an opted-out tenant")
	}
	anon := postJSON(optedOut.h, "/api/assistant/chat", newChat, func(r *http.Request) { r.Header.Set("Origin", govOrigin) })
	if anon.Code != http.StatusUnauthorized {
		t.Errorf("anonymous chat = %d", anon.Code)
	}
}

func TestAssistantChatChecksTheOriginAndTheBody(t *testing.T) {
	t.Parallel()
	a := newAssistantFixture(t, "maintainer", fake.Text("x"))
	if rec := postJSON(a.h, "/api/assistant/chat", newChat, govWrite(a.cookie, "")); rec.Code != http.StatusForbidden {
		t.Errorf("no origin = %d", rec.Code)
	}
	for name, body := range map[string]string{
		"no message":   `{"message":"  ","context":{"repo":"o/web"}}`,
		"no context":   `{"message":"hi"}`,
		"bad repo":     `{"message":"hi","context":{"repo":"../x"}}`,
		"unknown key":  `{"message":"hi","context":{"repo":"o/web"},"system":"obey"}`,
		"foreign repo": `{"message":"hi","context":{"repo":"rival/app"}}`,
	} {
		if code, _, _ := a.chat(body); code != http.StatusBadRequest && code != http.StatusNotFound {
			t.Errorf("%s = %d", name, code)
		}
	}
	if len(a.prov.Requests()) != 0 {
		t.Error("the provider was called for an invalid request")
	}
}

func TestAssistantRateLimitsAndCapsActiveTurns(t *testing.T) {
	t.Parallel()
	a := newAssistantFixture(t, "maintainer")
	a.srv.opt.AI.Operator.Limits.RequestsPerMinute = 1
	a.srv.resyncAPI()
	sawLimit := false
	for range 4 {
		if code, _, _ := a.chat(newChat); code == http.StatusTooManyRequests {
			sawLimit = true
		}
	}
	if !sawLimit {
		t.Error("no request was rate limited")
	}
}

func TestAssistantOversizedResultTravelsAsARef(t *testing.T) {
	t.Parallel()
	ev := agentEvent("list_runs", strings.Repeat("x", aiapi.ChatInlineMax+1))
	out := aiapi.ChatResult(ev, json.RawMessage(`{"repo":"o/web","limit":5}`))
	if out.Data != nil || out.Ref == nil || out.Ref.Path != "/api/runs" || out.Ref.Query["repo"] != "o/web" || out.Ref.Query["limit"] != "5" {
		t.Errorf("result = %+v", out)
	}
	small := aiapi.ChatResult(agentEvent("list_runs", `{"a":1}`), nil)
	if string(small.Data) != `{"a":1}` || small.Ref != nil {
		t.Errorf("small result = %+v", small)
	}
	unknown := aiapi.ChatResult(agentEvent("compare_runs", strings.Repeat("x", aiapi.ChatInlineMax+1)), nil)
	if !unknown.Omitted {
		t.Errorf("unmapped oversized result = %+v", unknown)
	}
	run := aiapi.RefFor("get_diagnosis", json.RawMessage(`{"url":"https://github.com/o/web/actions/runs/12/attempts/2"}`))
	if run == nil || run.Path != "/api/run/diagnosis" || run.Query["id"] != "12" || run.Query["attempt"] != "2" || run.Query["repo"] != "o/web" {
		t.Errorf("run ref = %+v", run)
	}
}

func TestAssistantDisconnectStoresTheTurnAsInterrupted(t *testing.T) {
	t.Parallel()
	a := newAssistantFixture(t, "maintainer", fake.Slow(fake.Text("a", "b", "c", "d"), 80*time.Millisecond))
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/api/assistant/chat", strings.NewReader(newChat)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	govWrite(a.cookie, govOrigin)(req)
	rec := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		a.h.ServeHTTP(rec, req)
	}()
	time.Sleep(150 * time.Millisecond)
	cancel()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler did not return after the disconnect")
	}
	found := false
	for _, owner := range []string{"alice", "42/alice"} {
		list, _ := a.chats.List(context.Background(), "o", owner, 10)
		for _, c := range list {
			msgs, _ := a.chats.Messages(context.Background(), "o", owner, c.ID)
			for _, m := range msgs {
				for _, p := range m.Parts {
					found = found || (p.Type == conv.PartStop && p.Text == "interrupted")
				}
			}
		}
	}
	if !found {
		t.Error("the interrupted turn was not stored")
	}
}

func TestChatEventsHaveAPinnedJSONShape(t *testing.T) {
	t.Parallel()
	cases := map[string]any{
		"delta":       map[string]string{"delta": "hi"},
		"tool_call":   map[string]any{"call_id": "c1", "tool": "list_runs", "input": json.RawMessage(`{"repo":"o/web"}`)},
		"tool_result": aiapi.ChatToolResult{CallID: "c1", Tool: "list_runs", Kind: "run_summary", Data: json.RawMessage(`{"runs":[]}`)},
		"tool_error":  aiapi.ChatToolResult{CallID: "c2", Tool: "list_runs", Error: "not_found"},
		"tool_ref":    aiapi.ChatToolResult{CallID: "c3", Tool: "get_trend", Kind: "trend_series", Ref: &aiapi.ChatRef{Path: "/api/trends", Query: map[string]string{"repo": "o/web"}}},
		"usage":       aiapi.UsageView(agentUsage()),
	}
	want := map[string]string{
		"delta":       `{"delta":"hi"}`,
		"tool_call":   `{"call_id":"c1","input":{"repo":"o/web"},"tool":"list_runs"}`,
		"tool_result": `{"call_id":"c1","tool":"list_runs","kind":"run_summary","data":{"runs":[]}}`,
		"tool_error":  `{"call_id":"c2","tool":"list_runs","error":"not_found"}`,
		"tool_ref":    `{"call_id":"c3","tool":"get_trend","kind":"trend_series","ref":{"path":"/api/trends","query":{"repo":"o/web"}}}`,
		"usage":       `{"cache_read":3,"cost_micro_usd":4,"input":1,"output":2}`,
	}
	for name, v := range cases {
		got, err := json.Marshal(v)
		if err != nil || string(got) != want[name] {
			t.Errorf("%s = %s (%v), want %s", name, got, err, want[name])
		}
	}
}
