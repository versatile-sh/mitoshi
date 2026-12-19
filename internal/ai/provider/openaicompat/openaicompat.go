// Package openaicompat adapts any OpenAI-compatible chat and embeddings endpoint (vLLM, Ollama, LiteLLM, hosted) over net/http.
package openaicompat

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
	"sync"

	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

// Kind is the registry name of this adapter.
const Kind = "openai_compat"

const (
	maxToolInputBytes = 4 << 20
	maxToolCalls      = 128
)

// Register adds the adapter to the provider registry.
func Register() { provider.Register(Kind, New) }

type adapter struct {
	entry  provider.Entry
	client *provider.Client
	scrub  provider.Scrubber
	mu     sync.Mutex
	dims   map[string]int
}

// New builds the adapter; the key is read from the named environment variable once and is never logged.
func New(e provider.Entry, d provider.Deps) (provider.Provider, error) {
	u, err := url.Parse(e.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("base_url must be an http(s) URL")
	}
	key := ""
	if e.APIKeyEnv != "" {
		if key = d.Getenv(e.APIKeyEnv); key == "" {
			return nil, fmt.Errorf("environment variable %s is empty", e.APIKeyEnv)
		}
	}
	scrub := provider.NewScrubber(d.Redact, provider.ErrorMessageCap, key)
	headers := map[string]string{}
	if key != "" {
		headers["Authorization"] = "Bearer " + key
	}
	return &adapter{
		entry: e, scrub: scrub, dims: map[string]int{},
		client: &provider.Client{Provider: e.ID, HTTP: d.HTTP, Base: e.BaseURL, Headers: headers, Scrub: scrub},
	}, nil
}

func (a *adapter) ID() string { return a.entry.ID }

func (a *adapter) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Kind: Kind, Locality: a.entry.Locality, Models: append([]string(nil), a.entry.Models...),
		Tools: true, Streaming: true, Embeddings: true,
	}
}

type chatMessage struct {
	Role       string     `json:"role"`
	Content    *string    `json:"content,omitempty"`
	ToolCalls  []wireCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type wireCall struct {
	Index    int      `json:"index"`
	ID       string   `json:"id,omitempty"`
	Type     string   `json:"type,omitempty"`
	Function wireFunc `json:"function"`
}

type wireFunc struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type wireTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

const maxEmbedBatch = 2048

func str(s string) *string { return &s }

func buildMessages(req provider.Request) []chatMessage {
	var out []chatMessage
	if req.System != "" {
		out = append(out, chatMessage{Role: "system", Content: str(req.System)})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case provider.RoleAssistant:
			cm := chatMessage{Role: "assistant"}
			if m.Text != "" {
				cm.Content = str(m.Text)
			}
			for _, c := range m.ToolCalls {
				args := string(c.Input)
				if strings.TrimSpace(args) == "" {
					args = "{}"
				}
				cm.ToolCalls = append(cm.ToolCalls, wireCall{ID: c.ID, Type: "function", Function: wireFunc{Name: c.Name, Arguments: args}})
			}
			out = append(out, cm)
		default:
			for _, r := range m.ToolResults {
				out = append(out, chatMessage{Role: "tool", ToolCallID: r.ToolCallID, Content: str(r.Content)})
			}
			if m.Text != "" || len(m.ToolResults) == 0 {
				out = append(out, chatMessage{Role: "user", Content: str(m.Text)})
			}
		}
	}
	if req.Volatile != "" {
		if n := len(out); n > 0 && out[n-1].Role == "user" {
			out[n-1].Content = str(*out[n-1].Content + "\n\n" + req.Volatile)
		} else {
			out = append(out, chatMessage{Role: "user", Content: str(req.Volatile)})
		}
	}
	return out
}

func buildTools(tools []provider.Tool) []wireTool {
	sorted := append([]provider.Tool(nil), tools...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	out := make([]wireTool, 0, len(sorted))
	for _, t := range sorted {
		var w wireTool
		w.Type = "function"
		w.Function.Name = t.Name
		w.Function.Description = t.Description
		w.Function.Parameters = t.Schema
		if len(w.Function.Parameters) == 0 {
			w.Function.Parameters = json.RawMessage(`{"type":"object"}`)
		}
		out = append(out, w)
	}
	return out
}

func extractMessage(raw string) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	return "error response without a readable message"
}

type chunk struct {
	Choices []struct {
		Delta struct {
			Content   string     `json:"content"`
			ToolCalls []wireCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int `json:"prompt_tokens"`
		CompletionTokens    int `json:"completion_tokens"`
		PromptTokensDetails *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
}

type pendingCall struct {
	id, name string
	args     strings.Builder
}

func (a *adapter) Stream(ctx context.Context, req provider.Request) (iter.Seq2[provider.Event, error], error) {
	body := map[string]any{
		"model":          req.Model,
		"messages":       buildMessages(req),
		"stream":         true,
		"stream_options": map[string]bool{"include_usage": true},
	}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if len(req.Tools) > 0 {
		body["tools"] = buildTools(req.Tools)
	}
	resp, err := a.client.Post(ctx, "/chat/completions", body, extractMessage)
	if err != nil {
		return nil, err
	}
	return func(yield func(provider.Event, error) bool) {
		defer func() { _ = resp.Body.Close() }()
		fail := func(err error) { yield(provider.Event{}, err) }
		sse := provider.NewSSEReader(resp.Body)
		calls := map[int]*pendingCall{}
		var finish string
		var usage *provider.Usage
		sawDone := false
		for !sawDone {
			if ctx.Err() != nil {
				fail(ctx.Err())
				return
			}
			ev, err := sse.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				if ctx.Err() != nil {
					fail(ctx.Err())
				} else {
					fail(provider.StreamReadError(a.entry.ID, err, a.scrub))
				}
				return
			}
			if strings.TrimSpace(ev.Data) == "[DONE]" {
				sawDone = true
				break
			}
			var c chunk
			if err := json.Unmarshal([]byte(ev.Data), &c); err != nil {
				fail(&provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "malformed stream chunk"})
				return
			}
			if c.Usage != nil {
				u := provider.Usage{InputTokens: c.Usage.PromptTokens, OutputTokens: c.Usage.CompletionTokens}
				if d := c.Usage.PromptTokensDetails; d != nil {
					u.CacheReadTokens = d.CachedTokens
					u.InputTokens -= d.CachedTokens
				}
				usage = &u
			}
			for _, ch := range c.Choices {
				if ch.Delta.Content != "" && !yield(provider.Event{Kind: provider.EventText, Text: ch.Delta.Content}, nil) {
					return
				}
				for _, tc := range ch.Delta.ToolCalls {
					p := calls[tc.Index]
					if p == nil {
						if len(calls) >= maxToolCalls {
							fail(&provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "too many tool calls"})
							return
						}
						p = &pendingCall{}
						calls[tc.Index] = p
					}
					if p.args.Len()+len(tc.Function.Arguments) > maxToolInputBytes {
						fail(&provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "tool input too large"})
						return
					}
					if tc.ID != "" {
						p.id = tc.ID
					}
					if tc.Function.Name != "" {
						p.name = tc.Function.Name
					}
					p.args.WriteString(tc.Function.Arguments)
				}
				if ch.FinishReason != nil && *ch.FinishReason != "" {
					finish = *ch.FinishReason
				}
			}
		}
		if finish == "" && !sawDone {
			fail(&provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "stream ended before a finish reason"})
			return
		}
		if finish == "" && len(calls) > 0 {
			finish = "tool_calls"
		}
		stop, ok := mapStop(finish)
		if !ok {
			fail(&provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "unknown finish reason " + a.scrub(finish)})
			return
		}
		if stop == provider.StopToolUse {
			idx := make([]int, 0, len(calls))
			for i := range calls {
				idx = append(idx, i)
			}
			sort.Ints(idx)
			for _, i := range idx {
				p := calls[i]
				args := p.args.String()
				if strings.TrimSpace(args) == "" {
					args = "{}"
				}
				ev := provider.ValidateCall(req.Tools, provider.ToolCall{ID: p.id, Name: p.name, Input: json.RawMessage(args)})
				if !yield(ev, nil) {
					return
				}
			}
		}
		if usage != nil && !yield(provider.Event{Kind: provider.EventUsage, Usage: *usage}, nil) {
			return
		}
		yield(provider.Event{Kind: provider.EventStop, Stop: stop}, nil)
	}, nil
}

func mapStop(finish string) (provider.StopReason, bool) {
	switch finish {
	case "", "stop":
		return provider.StopEndTurn, true
	case "tool_calls", "function_call":
		return provider.StopToolUse, true
	case "length":
		return provider.StopMaxTokens, true
	case "content_filter":
		return provider.StopRefusal, true
	}
	return "", false
}

func (a *adapter) Dimensions(model string) int {
	if a.entry.Dimensions > 0 {
		return a.entry.Dimensions
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dims[model]
}

func (a *adapter) Embed(ctx context.Context, model string, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if len(texts) > maxEmbedBatch {
		return nil, &provider.Error{Provider: a.entry.ID, Kind: provider.ErrInvalidRequest, Message: "too many texts in one embeddings request"}
	}
	resp, err := a.client.Post(ctx, "/embeddings", map[string]any{"model": model, "input": texts}, extractMessage)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&out); err != nil {
		return nil, &provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "malformed embeddings response"}
	}
	if len(out.Data) != len(texts) {
		return nil, &provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "embeddings count does not match the input"}
	}
	vecs := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(vecs) || vecs[d.Index] != nil {
			return nil, &provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "embeddings index out of range"}
		}
		vecs[d.Index] = d.Embedding
	}
	want := a.entry.Dimensions
	if want == 0 {
		want = len(vecs[0])
	}
	for _, v := range vecs {
		if len(v) == 0 || len(v) != want {
			return nil, &provider.Error{Provider: a.entry.ID, Kind: provider.ErrProtocol, Message: "embeddings are empty or differ in dimension"}
		}
	}
	a.mu.Lock()
	a.dims[model] = len(vecs[0])
	a.mu.Unlock()
	return vecs, nil
}
