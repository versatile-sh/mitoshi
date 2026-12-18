package openaicompat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

const testKey = "sk-live-NOT-A-REAL-KEY-0123456789"

func newProvider(t *testing.T, srv *httptest.Server, logs io.Writer) provider.Provider {
	t.Helper()
	log := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	p, err := New(provider.Entry{
		ID: "local", Kind: Kind, Locality: provider.Private, BaseURL: srv.URL + "/v1",
		APIKeyEnv: "LOCAL_KEY", Models: []string{"m"},
	}, provider.Deps{
		Getenv: func(string) string { return testKey }, HTTP: srv.Client(), Redact: redact.Redact, Log: log,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func sse(w http.ResponseWriter, frames ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, f := range frames {
		fmt.Fprintf(w, "data: %s\n\n", f)
		w.(http.Flusher).Flush()
	}
}

func collect(t *testing.T, p provider.Provider, req provider.Request) ([]provider.Event, error) {
	t.Helper()
	seq, err := p.Stream(context.Background(), req)
	if err != nil {
		return nil, err
	}
	var evs []provider.Event
	for ev, err := range seq {
		if err != nil {
			return evs, err
		}
		evs = append(evs, ev)
	}
	return evs, nil
}

var weather = provider.Tool{
	Name: "weather", Description: "forecast",
	Schema: json.RawMessage(`{"type":"object","required":["city"],"additionalProperties":false,"properties":{"city":{"type":"string"}}}`),
}

func TestStreamTextAndUsage(t *testing.T) {
	var gotAuth string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&body)
		sse(w,
			`{"choices":[{"delta":{"content":"Hel"}}]}`,
			`{"choices":[{"delta":{"content":"lo"},"finish_reason":"stop"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":30,"completion_tokens":4,"prompt_tokens_details":{"cached_tokens":10}}}`,
			`[DONE]`)
	}))
	defer srv.Close()
	evs, err := collect(t, newProvider(t, srv, io.Discard), provider.Request{
		Model: "m", System: "be brief", Messages: []provider.Message{{Role: provider.RoleUser, Text: "hi"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var usage provider.Usage
	var stop provider.StopReason
	for _, ev := range evs {
		switch ev.Kind {
		case provider.EventText:
			text += ev.Text
		case provider.EventUsage:
			usage = ev.Usage
		case provider.EventStop:
			stop = ev.Stop
		}
	}
	if text != "Hello" || stop != provider.StopEndTurn {
		t.Fatalf("text %q stop %q", text, stop)
	}
	if usage != (provider.Usage{InputTokens: 20, OutputTokens: 4, CacheReadTokens: 10}) {
		t.Fatalf("usage = %+v", usage)
	}
	if gotAuth != "Bearer "+testKey {
		t.Fatal("authorization header not sent")
	}
	if body["stream"] != true || body["model"] != "m" {
		t.Fatalf("body = %v", body)
	}
}

func TestToolCallSplitAcrossChunks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"weather","arguments":""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"ci"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"ty\":\"Lis"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"bon\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`[DONE]`)
	}))
	defer srv.Close()
	evs, err := collect(t, newProvider(t, srv, io.Discard), provider.Request{Model: "m", Tools: []provider.Tool{weather}})
	if err != nil {
		t.Fatal(err)
	}
	var call *provider.ToolCall
	for _, ev := range evs {
		if ev.Kind == provider.EventToolCall {
			call = &ev.Call
		}
	}
	if call == nil || call.ID != "call_1" || call.Name != "weather" || string(call.Input) != `{"city":"Lisbon"}` {
		t.Fatalf("call = %+v", call)
	}
	if last := evs[len(evs)-1]; last.Kind != provider.EventStop || last.Stop != provider.StopToolUse {
		t.Fatalf("last = %+v", last)
	}
}

func TestToolCallViolatingSchemaIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","function":{"name":"weather","arguments":"{\"city\":7}"}}]},"finish_reason":"tool_calls"}]}`,
			`[DONE]`)
	}))
	defer srv.Close()
	evs, err := collect(t, newProvider(t, srv, io.Discard), provider.Request{Model: "m", Tools: []provider.Tool{weather}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.Kind == provider.EventToolCall {
			t.Fatal("invalid call surfaced as a complete tool call")
		}
	}
	if evs[0].Kind != provider.EventToolRejected {
		t.Fatalf("first = %+v, want rejected", evs[0])
	}
}

func TestErrorStatusNormalizedAndKeyNeverLeaks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = fmt.Fprintf(w, `{"error":{"message":"bad key %s; also Bearer abcdefghijklmnopqrstuvwxyz0123 and %s"}}`, testKey, strings.Repeat("long ", 200))
	}))
	defer srv.Close()
	var logs bytes.Buffer
	_, err := collect(t, newProvider(t, srv, &logs), provider.Request{Model: "m"})
	var pe *provider.Error
	if !errors.As(err, &pe) || pe.Kind != provider.ErrRateLimited || pe.Status != 429 || pe.RetryAfter != 7*time.Second {
		t.Fatalf("err = %#v", err)
	}
	for _, leak := range []string{testKey, "abcdefghijklmnopqrstuvwxyz0123"} {
		if strings.Contains(err.Error(), leak) || strings.Contains(logs.String(), leak) {
			t.Fatalf("secret %q leaked: err=%q logs=%q", leak, err, logs.String())
		}
	}
	if len([]rune(pe.Message)) > provider.ErrorMessageCap+3 {
		t.Fatalf("message not truncated: %d", len(pe.Message))
	}
}

func TestKeyNeverInLogsOnSuccessOrNetworkFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`, `[DONE]`)
	}))
	var logs bytes.Buffer
	p := newProvider(t, srv, &logs)
	if _, err := collect(t, p, provider.Request{Model: "m"}); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	_, err := collect(t, p, provider.Request{Model: "m"})
	if err == nil {
		t.Fatal("want a network error")
	}
	if strings.Contains(err.Error(), testKey) || strings.Contains(logs.String(), testKey) {
		t.Fatal("key leaked")
	}
}

func TestCancelledContextStopsStream(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"choices":[{"delta":{"content":"first"}}]}`)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	seq, err := newProvider(t, srv, io.Discard).Stream(ctx, provider.Request{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		var last error
		for ev, err := range seq {
			if err != nil {
				last = err
				break
			}
			if ev.Kind == provider.EventText {
				cancel()
			}
		}
		done <- last
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not stop after cancel")
	}
}

func TestEmbeddings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"data":[{"index":1,"embedding":[0,1,0]},{"index":0,"embedding":[1,0,0]}]}`)
	}))
	defer srv.Close()
	e := newProvider(t, srv, io.Discard).(provider.Embedder)
	if e.Dimensions("m") != 0 {
		t.Fatal("dimensions known before the first call")
	}
	vecs, err := e.Embed(context.Background(), "m", []string{"a", "b"})
	if err != nil || len(vecs) != 2 || vecs[0][0] != 1 || vecs[1][1] != 1 {
		t.Fatalf("vecs = %v, %v", vecs, err)
	}
	if e.Dimensions("m") != 3 {
		t.Fatalf("dimensions = %d", e.Dimensions("m"))
	}
}

func TestMissingKeyVariableFailsAtStartup(t *testing.T) {
	_, err := New(provider.Entry{ID: "x", Kind: Kind, BaseURL: "http://h/v1", APIKeyEnv: "MISSING_KEY", Models: []string{"m"}},
		provider.Deps{Getenv: func(string) string { return "" }})
	if err == nil || !strings.Contains(err.Error(), "MISSING_KEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestHistoryMapping(t *testing.T) {
	var body struct {
		Messages []map[string]any `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		sse(w, `{"choices":[{"delta":{"content":"x"},"finish_reason":"stop"}]}`, `[DONE]`)
	}))
	defer srv.Close()
	_, err := collect(t, newProvider(t, srv, io.Discard), provider.Request{
		Model: "m", System: "sys", Volatile: "ctx",
		Messages: []provider.Message{
			{Role: provider.RoleUser, Text: "q"},
			{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "c1", Name: "weather", Input: json.RawMessage(`{"city":"a"}`)}}},
			{Role: provider.RoleUser, ToolResults: []provider.ToolResult{{ToolCallID: "c1", Content: "sunny"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	roles := []string{}
	for _, m := range body.Messages {
		roles = append(roles, m["role"].(string))
	}
	if strings.Join(roles, ",") != "system,user,assistant,tool,user" {
		t.Fatalf("roles = %v", roles)
	}
}
