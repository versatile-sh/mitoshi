// Package anthropic adapts the Anthropic Messages API (streaming, tool use, prompt caching, refusals) over net/http.
package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/url"
	"sort"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

// Kind is the registry name of this adapter.
const Kind = "anthropic"

// Model ids of the current generation.
const (
	ModelQuality  = "claude-opus-5-5"
	ModelBalanced = "claude-sonnet-5-5"
	ModelCheap    = "claude-haiku-5-5"
)

const (
	defaultBase       = "https://api.anthropic.com"
	defaultVersion    = "2026-10-21"
	defaultEffort     = "medium"
	defaultMaxTokens  = 8192
	fallbackBeta      = "server-side-fallback-2026-07-01"
	fallbacksDefault  = "default"
	maxToolInputBytes = 4 << 20
)

// Register adds the adapter to the provider registry.
func Register() { provider.Register(Kind, New) }

type adapter struct {
	entry  provider.Entry
	client *provider.Client
	scrub  provider.Scrubber
}

// New builds the adapter; the key is read from the named environment variable once and is never logged.
func New(e provider.Entry, d provider.Deps) (provider.Provider, error) {
	base := e.BaseURL
	if base == "" {
		base = defaultBase
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("base_url must be an http(s) URL")
	}
	if e.APIKeyEnv == "" {
		return nil, errors.New("api_key_env is required")
	}
	key := d.Getenv(e.APIKeyEnv)
	if key == "" {
		return nil, fmt.Errorf("environment variable %s is empty", e.APIKeyEnv)
	}
	if e.Fallbacks != "" && e.Fallbacks != fallbacksDefault {
		return nil, errors.New(`fallbacks must be empty or "default"`)
	}
	version := e.APIVersion
	if version == "" {
		version = defaultVersion
	}
	scrub := provider.NewScrubber(d.Redact, provider.ErrorMessageCap, key)
	headers := map[string]string{"x-api-key": key, "anthropic-version": version}
	if e.Fallbacks == fallbacksDefault {
		headers["anthropic-beta"] = fallbackBeta
	}
	return &adapter{
		entry: e, scrub: scrub,
		client: &provider.Client{Provider: e.ID, HTTP: d.HTTP, Base: base, Scrub: scrub, Headers: headers},
	}, nil
}

func (a *adapter) ID() string { return a.entry.ID }

func (a *adapter) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Kind: Kind, Locality: a.entry.Locality, Models: append([]string(nil), a.entry.Models...),
		Tools: true, Streaming: true, PromptCaching: true, OpaqueBlocks: true,
		ServerFallback: a.entry.Fallbacks == fallbacksDefault,
	}
}

type cacheControl struct {
	Type string `json:"type"`
}

type textBlock struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

type toolDef struct {
	Name                string          `json:"name"`
	Description         string          `json:"description,omitempty"`
	InputSchema         json.RawMessage `json:"input_schema"`
	Strict              bool            `json:"strict"`
	EagerInputStreaming bool            `json:"eager_input_streaming"`
}

type toolResultBlock struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	IsError   bool   `json:"is_error,omitempty"`
}

type toolUseBlock struct {
	Type  string          `json:"type"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

type wireMessage struct {
	Role    string `json:"role"`
	Content []any  `json:"content"`
}

func buildMessages(req provider.Request) []wireMessage {
	out := make([]wireMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		if m.Role == provider.RoleAssistant {
			out = append(out, wireMessage{Role: "assistant", Content: assistantBlocks(m)})
			continue
		}
		var blocks []any
		for _, r := range m.ToolResults {
			blocks = append(blocks, toolResultBlock{Type: "tool_result", ToolUseID: r.ToolCallID, Content: r.Content, IsError: r.IsError})
		}
		if m.Text != "" || len(blocks) == 0 {
			blocks = append(blocks, textBlock{Type: "text", Text: m.Text})
		}
		out = append(out, wireMessage{Role: "user", Content: blocks})
	}
	if req.Volatile != "" {
		if n := len(out); n > 0 && out[n-1].Role == "user" {
			out[n-1].Content = append(out[n-1].Content, textBlock{Type: "text", Text: req.Volatile})
		} else {
			out = append(out, wireMessage{Role: "user", Content: []any{textBlock{Type: "text", Text: req.Volatile}}})
		}
	}
	return out
}

func assistantBlocks(m provider.Message) []any {
	if len(m.ProviderBlocks) > 0 {
		var raw []json.RawMessage
		if json.Unmarshal(m.ProviderBlocks, &raw) == nil {
			blocks := make([]any, len(raw))
			for i, r := range raw {
				blocks[i] = r
			}
			return blocks
		}
	}
	var blocks []any
	if m.Text != "" {
		blocks = append(blocks, textBlock{Type: "text", Text: m.Text})
	}
	for _, c := range m.ToolCalls {
		in := c.Input
		if len(in) == 0 {
			in = json.RawMessage(`{}`)
		}
		blocks = append(blocks, toolUseBlock{Type: "tool_use", ID: c.ID, Name: c.Name, Input: in})
	}
	return blocks
}

func buildTools(tools []provider.Tool) []toolDef {
	sorted := append([]provider.Tool(nil), tools...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	out := make([]toolDef, 0, len(sorted))
	for _, t := range sorted {
		schema := t.Schema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
		}
		out = append(out, toolDef{Name: t.Name, Description: t.Description, InputSchema: schema, Strict: true, EagerInputStreaming: true})
	}
	return out
}

func (a *adapter) body(req provider.Request) map[string]any {
	effort := req.Effort
	if effort == "" {
		effort = defaultEffort
	}
	max := req.MaxTokens
	if max <= 0 {
		max = defaultMaxTokens
	}
	body := map[string]any{
		"model":         req.Model,
		"max_tokens":    max,
		"stream":        true,
		"output_config": map[string]string{"effort": effort},
		"messages":      buildMessages(req),
	}
	if req.System != "" {
		body["system"] = []textBlock{{Type: "text", Text: req.System, CacheControl: &cacheControl{Type: "ephemeral"}}}
	}
	if len(req.Tools) > 0 {
		body["tools"] = buildTools(req.Tools)
	}
	if a.entry.Fallbacks == fallbacksDefault {
		body["fallbacks"] = fallbacksDefault
	}
	return body
}

func extractMessage(raw string) string {
	var e struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &e) == nil && e.Error.Type != "" {
		return e.Error.Type + ": " + e.Error.Message
	}
	return "error response without a readable message"
}

type streamEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message struct {
		Usage usage `json:"usage"`
	} `json:"message"`
	ContentBlock map[string]any `json:"content_block"`
	Delta        struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		Signature   string `json:"signature"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
		StopDetails *struct {
			Category string `json:"category"`
		} `json:"stop_details"`
	} `json:"delta"`
	Usage usage `json:"usage"`
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

type usage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

type block struct {
	fields map[string]any
	text   strings.Builder
	think  strings.Builder
	json   strings.Builder
	sig    string
}

func (b *block) kind() string { s, _ := b.fields["type"].(string); return s }

func (b *block) finish() (map[string]any, json.RawMessage, bool) {
	switch b.kind() {
	case "text":
		b.fields["text"] = b.text.String()
	case "thinking":
		b.fields["thinking"] = b.think.String()
		if b.sig != "" {
			b.fields["signature"] = b.sig
		}
	case "tool_use":
		raw := strings.TrimSpace(b.json.String())
		if raw == "" {
			raw = "{}"
		}
		if json.Valid([]byte(raw)) {
			b.fields["input"] = json.RawMessage(raw)
			return b.fields, json.RawMessage(raw), true
		}
		b.fields["input"] = json.RawMessage(`{}`)
		return b.fields, nil, false
	}
	return b.fields, nil, true
}

func (a *adapter) Stream(ctx context.Context, req provider.Request) (iter.Seq2[provider.Event, error], error) {
	path := "/v1/messages"
	if a.entry.Fallbacks == fallbacksDefault {
		path += "?beta=true"
	}
	resp, err := a.client.Post(ctx, path, a.body(req), extractMessage)
	if err != nil {
		return nil, err
	}
	return func(yield func(provider.Event, error) bool) {
		defer func() { _ = resp.Body.Close() }()
		fail := func(err error) { yield(provider.Event{}, err) }
		protocol := func(msg string) {
			fail(&provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: msg})
		}
		sse := provider.NewSSEReader(resp.Body)
		blocks := map[int]*block{}
		var order []int
		var u usage
		var stop, category string
		done := false
		for !done {
			ev, err := sse.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				if ctx.Err() != nil {
					fail(ctx.Err())
				} else {
					fail(&provider.Error{Provider: a.entry.ID, Kind: provider.ErrNetwork, Message: a.scrub(err.Error())})
				}
				return
			}
			var se streamEvent
			if err := json.Unmarshal([]byte(ev.Data), &se); err != nil {
				protocol("malformed stream event")
				return
			}
			switch se.Type {
			case "message_start":
				u = se.Message.Usage
			case "content_block_start":
				if se.ContentBlock == nil {
					protocol("content block without a body")
					return
				}
				blocks[se.Index] = &block{fields: se.ContentBlock}
				order = append(order, se.Index)
			case "content_block_delta":
				b := blocks[se.Index]
				if b == nil {
					protocol("delta for an unknown content block")
					return
				}
				switch se.Delta.Type {
				case "text_delta":
					b.text.WriteString(se.Delta.Text)
					if !yield(provider.Event{Kind: provider.EventText, Text: se.Delta.Text}, nil) {
						return
					}
				case "thinking_delta":
					b.think.WriteString(se.Delta.Thinking)
				case "signature_delta":
					b.sig = se.Delta.Signature
				case "input_json_delta":
					if b.json.Len()+len(se.Delta.PartialJSON) > maxToolInputBytes {
						protocol("tool input too large")
						return
					}
					b.json.WriteString(se.Delta.PartialJSON)
				}
			case "message_delta":
				stop = se.Delta.StopReason
				if se.Delta.StopDetails != nil {
					category = se.Delta.StopDetails.Category
				}
				if se.Usage.OutputTokens > 0 {
					u.OutputTokens = se.Usage.OutputTokens
				}
				if se.Usage.InputTokens > 0 {
					u.InputTokens = se.Usage.InputTokens
				}
				if se.Usage.CacheReadInputTokens > 0 {
					u.CacheReadInputTokens = se.Usage.CacheReadInputTokens
				}
				if se.Usage.CacheCreationInputTokens > 0 {
					u.CacheCreationInputTokens = se.Usage.CacheCreationInputTokens
				}
			case "message_stop":
				done = true
			case "error":
				fail(a.streamError(se.Error.Type, se.Error.Message))
				return
			}
		}
		if stop == "" {
			protocol("stream ended before a stop reason")
			return
		}
		normalized, ok := mapStop(stop)
		if !ok {
			protocol("unknown stop reason " + a.scrub(stop))
			return
		}
		content := make([]map[string]any, 0, len(order))
		var calls []provider.ToolCall
		valid := map[string]bool{}
		for _, i := range order {
			b := blocks[i]
			fields, input, ok := b.finish()
			content = append(content, fields)
			if b.kind() == "tool_use" {
				id, _ := fields["id"].(string)
				name, _ := fields["name"].(string)
				valid[id] = ok
				calls = append(calls, provider.ToolCall{ID: id, Name: name, Input: input})
			}
		}
		if normalized == provider.StopToolUse {
			for _, c := range calls {
				var ev provider.Event
				if valid[c.ID] {
					ev = provider.ValidateCall(req.Tools, c)
				} else {
					ev = provider.Event{Kind: provider.EventToolRejected, Call: provider.ToolCall{ID: c.ID, Name: c.Name}, Reason: "tool input is not complete JSON"}
				}
				if !yield(ev, nil) {
					return
				}
			}
		}
		if !yield(provider.Event{Kind: provider.EventUsage, Usage: provider.Usage{
			InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
			CacheReadTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheCreationInputTokens,
		}}, nil) {
			return
		}
		blocksJSON, _ := json.Marshal(content)
		yield(provider.Event{Kind: provider.EventStop, Stop: normalized, StopCategory: category, ProviderBlocks: blocksJSON}, nil)
	}, nil
}

func (a *adapter) streamError(typ, msg string) error {
	kind := provider.ErrServer
	switch typ {
	case "rate_limit_error":
		kind = provider.ErrRateLimited
	case "overloaded_error":
		kind = provider.ErrOverloaded
	case "authentication_error", "permission_error":
		kind = provider.ErrUnauthorized
	case "invalid_request_error", "not_found_error", "request_too_large":
		kind = provider.ErrInvalidRequest
	}
	return &provider.Error{Provider: a.entry.ID, Kind: kind, Message: a.scrub(typ + ": " + msg)}
}

func mapStop(s string) (provider.StopReason, bool) {
	switch s {
	case "end_turn", "stop_sequence", "pause_turn":
		return provider.StopEndTurn, true
	case "tool_use":
		return provider.StopToolUse, true
	case "max_tokens", "model_context_window_exceeded":
		return provider.StopMaxTokens, true
	case "refusal":
		return provider.StopRefusal, true
	}
	return "", false
}
