package provider

import (
	"context"
	"encoding/json"
	"iter"
)

// Provider streams one model turn as normalized events.
type Provider interface {
	ID() string
	Capabilities() Capabilities
	Stream(ctx context.Context, req Request) (iter.Seq2[Event, error], error)
}

// Embedder turns texts into vectors; it is separate because not every provider offers embeddings.
type Embedder interface {
	ID() string
	Dimensions(model string) int
	Embed(ctx context.Context, model string, texts []string) ([][]float32, error)
}

// Capabilities describes what a provider supports so callers never branch on its name.
type Capabilities struct {
	Kind           string
	Locality       Locality
	Models         []string
	Tools          bool
	Streaming      bool
	PromptCaching  bool
	Embeddings     bool
	OpaqueBlocks   bool
	ServerFallback bool
}

// Locality says whether prompts leave the operator's network.
type Locality string

// The two localities an entry may declare.
const (
	External Locality = "external"
	Private  Locality = "private"
)

// Role is the author of a message.
type Role string

// The roles a conversation uses.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one append-only history entry; ProviderBlocks is opaque and replayed verbatim by the provider that produced it.
type Message struct {
	Role           Role
	Text           string
	ToolCalls      []ToolCall
	ToolResults    []ToolResult
	ProviderBlocks json.RawMessage
}

// ToolCall is a complete tool invocation whose input was validated against the tool schema.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult answers a ToolCall in the next user message.
type ToolResult struct {
	ToolCallID string
	Content    string
	IsError    bool
}

// Tool is a function offered to the model; Schema is a JSON Schema object.
type Tool struct {
	Name        string
	Description string
	Schema      json.RawMessage
}

// Request is one model turn. System and Tools must be byte-stable between turns; Volatile follows the cached prefix.
type Request struct {
	Model     string
	System    string
	Volatile  string
	Tools     []Tool
	Messages  []Message
	MaxTokens int
	Effort    string
}

// EventKind tags an Event.
type EventKind int

// The event kinds a stream yields.
const (
	EventText EventKind = iota + 1
	EventToolCall
	EventToolRejected
	EventUsage
	EventStop
)

// StopReason is why a turn ended.
type StopReason string

// The normalized stop reasons.
const (
	StopEndTurn   StopReason = "end_turn"
	StopToolUse   StopReason = "tool_use"
	StopMaxTokens StopReason = "max_tokens"
	StopRefusal   StopReason = "refusal"
)

// Usage counts tokens of one turn.
type Usage struct {
	InputTokens      int
	OutputTokens     int
	CacheReadTokens  int
	CacheWriteTokens int
}

// Event is one normalized stream item; only the fields of its Kind are set.
type Event struct {
	Kind           EventKind
	Text           string
	Call           ToolCall
	Reason         string
	Usage          Usage
	Stop           StopReason
	StopCategory   string
	ProviderBlocks json.RawMessage
}

// ValidateCall checks a parsed tool call against the schema of the named tool and returns a call or a rejection event.
func ValidateCall(tools []Tool, call ToolCall) Event {
	for _, t := range tools {
		if t.Name != call.Name {
			continue
		}
		if err := ValidateJSON(t.Schema, call.Input); err != nil {
			return Event{Kind: EventToolRejected, Call: ToolCall{ID: call.ID, Name: call.Name}, Reason: err.Error()}
		}
		return Event{Kind: EventToolCall, Call: call}
	}
	return Event{Kind: EventToolRejected, Call: ToolCall{ID: call.ID, Name: call.Name}, Reason: "unknown tool " + call.Name}
}
