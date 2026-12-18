package anthropic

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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

const testKey = "sk-ant-api03-NOT-A-REAL-KEY-0123456789"

type capture struct {
	header http.Header
	path   string
	body   map[string]any
	raw    []byte
}

func start(t *testing.T, fallbacks string, handler func(w http.ResponseWriter, c *capture)) (provider.Provider, *capture, *bytes.Buffer) {
	t.Helper()
	c := &capture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.header = r.Header.Clone()
		c.path = r.URL.RequestURI()
		c.raw, _ = io.ReadAll(r.Body)
		_ = json.Unmarshal(c.raw, &c.body)
		handler(w, c)
	}))
	t.Cleanup(srv.Close)
	var logs bytes.Buffer
	p, err := New(provider.Entry{
		ID: "anthropic", Kind: Kind, Locality: provider.External, BaseURL: srv.URL, APIKeyEnv: "ANTHROPIC_API_KEY",
		Models: []string{ModelQuality}, Fallbacks: fallbacks,
	}, provider.Deps{
		Getenv: func(string) string { return testKey }, HTTP: srv.Client(), Redact: redact.Redact,
		Log: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return p, c, &logs
}

func frame(w http.ResponseWriter, name, data string) {
	if f, ok := w.(http.Flusher); ok {
		defer f.Flush()
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data)
}

func head(w http.ResponseWriter) { w.Header().Set("Content-Type", "text/event-stream") }

func run(t *testing.T, p provider.Provider, req provider.Request) ([]provider.Event, error) {
	t.Helper()
	if req.Model == "" {
		req.Model = ModelQuality
	}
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

func textStream(w http.ResponseWriter, stop, details string, usageIn, cacheRead, cacheWrite, out int) {
	head(w)
	frame(w, "message_start", fmt.Sprintf(`{"type":"message_start","message":{"usage":{"input_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d,"output_tokens":1}}}`, usageIn, cacheRead, cacheWrite))
	frame(w, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
	frame(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hi "}}`)
	frame(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"there"}}`)
	frame(w, "content_block_stop", `{"type":"content_block_stop","index":0}`)
	frame(w, "message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q%s},"usage":{"output_tokens":%d}}`, stop, details, out))
	frame(w, "message_stop", `{"type":"message_stop"}`)
}

var lookup = provider.Tool{
	Name: "lookup", Description: "find a run",
	Schema: json.RawMessage(`{"type":"object","required":["run"],"additionalProperties":false,"properties":{"run":{"type":"integer"}}}`),
}

var zeta = provider.Tool{Name: "zeta", Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`)}

func TestRequestShape(t *testing.T) {
	p, c, _ := start(t, "", func(w http.ResponseWriter, c *capture) { textStream(w, "end_turn", "", 10, 0, 0, 3) })
	_, err := run(t, p, provider.Request{
		System: "You help.", Volatile: "chip: run 5", Effort: "high",
		Tools:    []provider.Tool{zeta, lookup},
		Messages: []provider.Message{{Role: provider.RoleUser, Text: "hello"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := string(c.raw)
	for _, banned := range []string{`"thinking"`, "budget_tokens", `"tool_choice"`, "temperature", "top_p", "top_k", "fallbacks"} {
		if strings.Contains(raw, banned) {
			t.Errorf("request must not contain %s: %s", banned, raw)
		}
	}
	if oc, _ := c.body["output_config"].(map[string]any); oc["effort"] != "high" {
		t.Fatalf("output_config = %v", c.body["output_config"])
	}
	if c.body["model"] != "claude-opus-5-5" || c.body["stream"] != true {
		t.Fatalf("body = %v", c.body)
	}
	if c.header.Get("x-api-key") != testKey || c.header.Get("anthropic-version") == "" || c.header.Get("anthropic-beta") != "" {
		t.Fatalf("headers = %v", c.header)
	}
	tools := c.body["tools"].([]any)
	if len(tools) != 2 || tools[0].(map[string]any)["name"] != "lookup" || tools[1].(map[string]any)["name"] != "zeta" {
		t.Fatalf("tools not sorted by name: %v", tools)
	}
	for _, x := range tools {
		tm := x.(map[string]any)
		if tm["strict"] != true || tm["eager_input_streaming"] != true {
			t.Fatalf("tool flags = %v", tm)
		}
	}
	sys := c.body["system"].([]any)[0].(map[string]any)
	if sys["text"] != "You help." || sys["cache_control"].(map[string]any)["type"] != "ephemeral" {
		t.Fatalf("system = %v", sys)
	}
	last := c.body["messages"].([]any)[0].(map[string]any)["content"].([]any)
	if len(last) != 2 || last[1].(map[string]any)["text"] != "chip: run 5" || last[1].(map[string]any)["cache_control"] != nil {
		t.Fatalf("volatile content must follow the breakpoint without cache_control: %v", last)
	}
}

func TestPrefixIsByteStableAcrossTurns(t *testing.T) {
	var bodies [][]byte
	p, _, _ := start(t, "", func(w http.ResponseWriter, c *capture) {
		bodies = append(bodies, c.raw)
		textStream(w, "end_turn", "", 1, 0, 0, 1)
	})
	req := provider.Request{System: "s", Tools: []provider.Tool{zeta, lookup}, Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}}
	if _, err := run(t, p, req); err != nil {
		t.Fatal(err)
	}
	req.Volatile = "changes every turn"
	req.Messages = append(req.Messages, provider.Message{Role: provider.RoleAssistant, Text: "b"}, provider.Message{Role: provider.RoleUser, Text: "c"})
	if _, err := run(t, p, req); err != nil {
		t.Fatal(err)
	}
	prefix := func(b []byte) string {
		var m struct {
			Tools  json.RawMessage `json:"tools"`
			System json.RawMessage `json:"system"`
		}
		_ = json.Unmarshal(b, &m)
		return string(m.Tools) + string(m.System)
	}
	if prefix(bodies[0]) != prefix(bodies[1]) {
		t.Fatal("tools and system changed between turns")
	}
}

func TestFallbacksDefaultSendsBetaHeaderAndField(t *testing.T) {
	p, c, _ := start(t, "default", func(w http.ResponseWriter, c *capture) { textStream(w, "end_turn", "", 1, 0, 0, 1) })
	if _, err := run(t, p, provider.Request{Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}}); err != nil {
		t.Fatal(err)
	}
	if c.body["fallbacks"] != "default" || c.header.Get("anthropic-beta") != "server-side-fallback-2026-07-01" || !strings.Contains(c.path, "beta=true") {
		t.Fatalf("fallbacks not configured: %v %v %s", c.body["fallbacks"], c.header, c.path)
	}
}

func TestUsageIncludesCacheTokens(t *testing.T) {
	p, _, _ := start(t, "", func(w http.ResponseWriter, c *capture) { textStream(w, "end_turn", "", 12, 900, 50, 33) })
	evs, err := run(t, p, provider.Request{Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var u provider.Usage
	for _, ev := range evs {
		if ev.Kind == provider.EventText {
			text += ev.Text
		}
		if ev.Kind == provider.EventUsage {
			u = ev.Usage
		}
	}
	if text != "Hi there" || u != (provider.Usage{InputTokens: 12, OutputTokens: 33, CacheReadTokens: 900, CacheWriteTokens: 50}) {
		t.Fatalf("text %q usage %+v", text, u)
	}
}

func toolStream(w http.ResponseWriter, input string) {
	head(w)
	frame(w, "message_start", `{"type":"message_start","message":{"usage":{"input_tokens":5}}}`)
	frame(w, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`)
	frame(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hmm"}}`)
	frame(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"SIG=="}}`)
	frame(w, "content_block_start", `{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"lookup","input":{}}}`)
	half := len(input) / 2
	for _, part := range []string{input[:half], input[half:]} {
		frame(w, "content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":%q}}`, part))
	}
	frame(w, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":9}}`)
	frame(w, "message_stop", `{"type":"message_stop"}`)
}

func TestToolCallValidatedAndBlocksKept(t *testing.T) {
	p, _, _ := start(t, "", func(w http.ResponseWriter, c *capture) { toolStream(w, `{"run":42}`) })
	evs, err := run(t, p, provider.Request{Tools: []provider.Tool{lookup}, Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	var call provider.ToolCall
	var stop provider.Event
	for _, ev := range evs {
		if ev.Kind == provider.EventToolCall {
			call = ev.Call
		}
		if ev.Kind == provider.EventStop {
			stop = ev
		}
	}
	if call.ID != "toolu_1" || string(call.Input) != `{"run":42}` || stop.Stop != provider.StopToolUse {
		t.Fatalf("call %+v stop %+v", call, stop)
	}
	var blocks []map[string]any
	if err := json.Unmarshal(stop.ProviderBlocks, &blocks); err != nil || len(blocks) != 2 {
		t.Fatalf("blocks = %s, %v", stop.ProviderBlocks, err)
	}
	if blocks[0]["type"] != "thinking" || blocks[0]["thinking"] != "hmm" || blocks[0]["signature"] != "SIG==" {
		t.Fatalf("thinking block not kept: %v", blocks[0])
	}
}

func TestToolInputViolatingSchemaIsRejected(t *testing.T) {
	for name, input := range map[string]string{"wrong type": `{"run":"x"}`, "extra key": `{"run":1,"x":2}`, "truncated": `{"run":4`} {
		t.Run(name, func(t *testing.T) {
			p, _, _ := start(t, "", func(w http.ResponseWriter, c *capture) { toolStream(w, input) })
			evs, err := run(t, p, provider.Request{Tools: []provider.Tool{lookup}, Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}})
			if err != nil {
				t.Fatal(err)
			}
			rejected := false
			for _, ev := range evs {
				if ev.Kind == provider.EventToolCall {
					t.Fatal("invalid input surfaced as a complete tool call")
				}
				rejected = rejected || ev.Kind == provider.EventToolRejected
			}
			if !rejected {
				t.Fatal("no rejection event")
			}
		})
	}
}

func TestRefusalAndMaxTokensNeverRunTools(t *testing.T) {
	p, _, _ := start(t, "", func(w http.ResponseWriter, c *capture) {
		textStream(w, "refusal", `,"stop_details":{"type":"refusal","category":"cyber"}`, 1, 0, 0, 1)
	})
	evs, err := run(t, p, provider.Request{Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.Kind != provider.EventStop || last.Stop != provider.StopRefusal || last.StopCategory != "cyber" {
		t.Fatalf("last = %+v", last)
	}
	p, _, _ = start(t, "", func(w http.ResponseWriter, c *capture) {
		head(w)
		frame(w, "message_start", `{"type":"message_start","message":{"usage":{"input_tokens":1}}}`)
		frame(w, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"t","name":"lookup","input":{}}}`)
		frame(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"run\":1}"}}`)
		frame(w, "message_delta", `{"type":"message_delta","delta":{"stop_reason":"max_tokens"},"usage":{"output_tokens":9}}`)
		frame(w, "message_stop", `{"type":"message_stop"}`)
	})
	evs, err = run(t, p, provider.Request{Tools: []provider.Tool{lookup}, Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.Kind == provider.EventToolCall {
			t.Fatal("tool call surfaced on max_tokens")
		}
	}
	if evs[len(evs)-1].Stop != provider.StopMaxTokens {
		t.Fatalf("last = %+v", evs[len(evs)-1])
	}
}

func TestHistoryReplayIsVerbatimAndImmutable(t *testing.T) {
	stored := json.RawMessage(`[{"type":"thinking","thinking":"hmm","signature":"SIG=="},{"type":"tool_use","id":"toolu_1","name":"lookup","input":{"run":42}}]`)
	before := append(json.RawMessage(nil), stored...)
	history := []provider.Message{
		{Role: provider.RoleUser, Text: "a"},
		{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "toolu_1", Name: "lookup"}}, ProviderBlocks: stored},
		{Role: provider.RoleUser, ToolResults: []provider.ToolResult{{ToolCallID: "toolu_1", Content: "ok"}}},
	}
	p, c, _ := start(t, "", func(w http.ResponseWriter, c *capture) { textStream(w, "end_turn", "", 1, 0, 0, 1) })
	if _, err := run(t, p, provider.Request{Messages: history, Volatile: "v"}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, before) || !bytes.Equal(history[1].ProviderBlocks, before) {
		t.Fatal("stored provider blocks were mutated")
	}
	msgs := c.body["messages"].([]any)
	got, _ := json.Marshal(msgs[1].(map[string]any)["content"])
	var a, b any
	_ = json.Unmarshal(got, &a)
	_ = json.Unmarshal(before, &b)
	ga, _ := json.Marshal(a)
	gb, _ := json.Marshal(b)
	if string(ga) != string(gb) {
		t.Fatalf("assistant blocks replayed differently:\n%s\n%s", ga, gb)
	}
	if len(msgs) != 3 || msgs[2].(map[string]any)["content"].([]any)[0].(map[string]any)["type"] != "tool_result" {
		t.Fatalf("messages = %v", msgs)
	}
}

func TestTypedErrorsMapped(t *testing.T) {
	cases := []struct {
		status int
		typ    string
		kind   provider.ErrorKind
	}{
		{429, "rate_limit_error", provider.ErrRateLimited},
		{529, "overloaded_error", provider.ErrOverloaded},
		{401, "authentication_error", provider.ErrUnauthorized},
		{400, "invalid_request_error", provider.ErrInvalidRequest},
	}
	for _, tc := range cases {
		t.Run(tc.typ, func(t *testing.T) {
			p, _, logs := start(t, "", func(w http.ResponseWriter, c *capture) {
				w.Header().Set("Retry-After", "11")
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"type":"error","error":{"type":%q,"message":"nope %s"}}`, tc.typ, testKey)
			})
			_, err := run(t, p, provider.Request{Messages: []provider.Message{{Role: provider.RoleUser, Text: "SECRET PROMPT BODY"}}})
			var pe *provider.Error
			if !errors.As(err, &pe) || pe.Kind != tc.kind || pe.Status != tc.status {
				t.Fatalf("err = %#v", err)
			}
			if tc.kind == provider.ErrRateLimited && pe.RetryAfter != 11*time.Second {
				t.Fatalf("retry after = %v", pe.RetryAfter)
			}
			for _, leak := range []string{testKey, "SECRET PROMPT BODY"} {
				if strings.Contains(err.Error(), leak) || strings.Contains(logs.String(), leak) {
					t.Fatalf("%q leaked", leak)
				}
			}
		})
	}
}

func TestStreamErrorEventMapped(t *testing.T) {
	p, _, _ := start(t, "", func(w http.ResponseWriter, c *capture) {
		head(w)
		frame(w, "message_start", `{"type":"message_start","message":{"usage":{"input_tokens":1}}}`)
		frame(w, "error", `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)
	})
	_, err := run(t, p, provider.Request{Messages: []provider.Message{{Role: provider.RoleUser, Text: "a"}}})
	if !provider.IsKind(err, provider.ErrOverloaded) {
		t.Fatalf("err = %v", err)
	}
}

func TestCancelledContextStopsStream(t *testing.T) {
	p, _, _ := start(t, "", func(w http.ResponseWriter, c *capture) {
		head(w)
		frame(w, "message_start", `{"type":"message_start","message":{"usage":{"input_tokens":1}}}`)
		frame(w, "content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		frame(w, "content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"x"}}`)
		time.Sleep(3 * time.Second)
	})
	ctx, cancel := context.WithCancel(context.Background())
	seq, err := p.Stream(ctx, provider.Request{Model: ModelQuality})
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
			t.Fatalf("err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stream did not stop")
	}
}

func TestStartupErrors(t *testing.T) {
	d := provider.Deps{Getenv: func(string) string { return "" }}
	if _, err := New(provider.Entry{ID: "a", Kind: Kind}, d); err == nil {
		t.Fatal("api_key_env is required")
	}
	if _, err := New(provider.Entry{ID: "a", Kind: Kind, APIKeyEnv: "ANTHROPIC_API_KEY"}, d); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Fatalf("err = %v", err)
	}
	d.Getenv = func(string) string { return testKey }
	if _, err := New(provider.Entry{ID: "a", Kind: Kind, APIKeyEnv: "ANTHROPIC_API_KEY", Fallbacks: "opus"}, d); err == nil {
		t.Fatal("fallbacks other than default must be refused")
	}
}

func TestLiveSmoke(t *testing.T) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("ANTHROPIC_API_KEY is not set")
	}
	p, err := New(provider.Entry{ID: "anthropic", Kind: Kind, Locality: provider.External, APIKeyEnv: "ANTHROPIC_API_KEY", Models: []string{ModelCheap}},
		provider.Deps{Getenv: os.Getenv, HTTP: http.DefaultClient, Redact: redact.Redact})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	seq, err := p.Stream(ctx, provider.Request{
		Model: ModelCheap, Effort: "low", MaxTokens: 256,
		Messages: []provider.Message{{Role: provider.RoleUser, Text: "Reply with the single word: pong"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var stop provider.StopReason
	for ev, err := range seq {
		if err != nil {
			t.Fatal(err)
		}
		if ev.Kind == provider.EventStop {
			stop = ev.Stop
		}
	}
	if stop != provider.StopEndTurn {
		t.Fatalf("stop = %q", stop)
	}
}

func TestMapStopAcceptsPauseAndContextWindowReasons(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]provider.StopReason{
		"pause_turn":                    provider.StopEndTurn,
		"model_context_window_exceeded": provider.StopMaxTokens,
		"end_turn":                      provider.StopEndTurn,
	} {
		if got, ok := mapStop(in); !ok || got != want {
			t.Errorf("mapStop(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := mapStop("nope"); ok {
		t.Error("an unknown reason must stay unknown")
	}
}
