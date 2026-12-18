package agent

import (
	"context"
	"encoding/json"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
)

// Kind tags an Event.
type Kind string

// The event kinds a turn yields.
const (
	KindDelta      Kind = "delta"
	KindToolCall   Kind = "tool_call"
	KindToolResult Kind = "tool_result"
	KindUsage      Kind = "usage"
	KindDone       Kind = "done"
	KindError      Kind = "error"
)

// Error codes a turn ends with.
const (
	CodeBudget      = "budget_exceeded"
	CodePolicy      = "policy"
	CodeProvider    = "provider_unavailable"
	CodeInterrupted = "interrupted"
	CodeTimeout     = "timeout"
	CodeInternal    = "internal"
)

// Tool result failure codes.
const (
	ToolNotFound = "not_found"
	ToolInvalid  = "invalid_input"
	ToolFailed   = "tool_error"
	ToolLimit    = "limit"
)

// Stop reasons a turn is done with.
const (
	StopEnd       = "end_turn"
	StopMaxTokens = "max_tokens"
	StopRefusal   = "refusal"
	StopToolLimit = "tool_limit"
)

// TurnUsage is the cumulative token use and cost of one turn.
type TurnUsage struct {
	Input        int
	Output       int
	CacheRead    int
	CostMicroUSD int64
}

// Event is one normalized item of a turn; only the fields of its Kind are set, and Seq is the last stored message sequence.
type Event struct {
	Kind    Kind
	Seq     int
	Text    string
	CallID  string
	Tool    string
	Input   json.RawMessage
	UIKind  string
	Output  string
	ErrCode string
	Stop    string
	Usage   TurnUsage
	Cause   error
}

// Sink receives what a turn stores and audits; the caller binds it to a conversation, a tenant and an actor.
type Sink interface {
	Append(ctx context.Context, m conv.Message) (conv.Message, error)
	Metered(ctx context.Context, u conv.Usage) error
	ToolCalled(ctx context.Context, tool string)
	Audit(ctx context.Context, action, detail string)
}
