// Package conv stores assistant conversations, their messages, token usage and active turns per tenant and owner.
package conv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
)

const (
	// MaxMessages is the most messages one conversation holds.
	MaxMessages = 400
	// MaxPartsBytes is the largest encoded size of one message's parts.
	MaxPartsBytes = 256 << 10
	// MaxTitle is the longest conversation title, in bytes.
	MaxTitle = 120
	maxIdent = 512
)

var (
	// ErrNotFound reports a conversation that does not exist or belongs to someone else.
	ErrNotFound = errors.New("conv: not found")
	// ErrInvalid reports a conversation, message or usage row the store refuses.
	ErrInvalid = errors.New("conv: invalid input")
	// ErrFull reports a conversation that reached MaxMessages.
	ErrFull = errors.New("conv: conversation is full")

	idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// Context holds the identifiers a conversation was opened on; it never holds CI text.
type Context struct {
	Repo    string `json:"repo,omitempty"`
	RunID   int64  `json:"run_id,omitempty"`
	Attempt int    `json:"attempt,omitempty"`
	Job     int64  `json:"job,omitempty"`
	PR      int    `json:"pr,omitempty"`
}

// Conversation belongs to one tenant and is readable only by its owner.
type Conversation struct {
	ID        string    `json:"id"`
	Tenant    string    `json:"tenant"`
	Owner     string    `json:"-"`
	Title     string    `json:"title"`
	Context   Context   `json:"context"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Part is one piece of a message: text, a tool call, a tool result or a stop marker; its text is always the redacted text that was sent.
type Part struct {
	Type    string          `json:"type"`
	Text    string          `json:"text,omitempty"`
	CallID  string          `json:"call_id,omitempty"`
	Tool    string          `json:"tool,omitempty"`
	Input   json.RawMessage `json:"input,omitempty"`
	IsError bool            `json:"is_error,omitempty"`
}

// Part types.
const (
	PartText       = "text"
	PartToolCall   = "tool_call"
	PartToolResult = "tool_result"
	PartStop       = "stop"
)

// Message is one append-only history entry; ProviderBlocks holds the model's content blocks verbatim.
type Message struct {
	Seq            int             `json:"seq"`
	Role           provider.Role   `json:"role"`
	Parts          []Part          `json:"parts"`
	ProviderBlocks json.RawMessage `json:"provider_blocks,omitempty"`
	Model          string          `json:"model,omitempty"`
	TokensIn       int             `json:"tokens_in,omitempty"`
	TokensOut      int             `json:"tokens_out,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

// Usage is the metered use of one model on one UTC day; Add sums rows with the same key.
type Usage struct {
	Tenant       string
	User         string
	Day          time.Time
	Model        string
	Input        int64
	Output       int64
	CacheRead    int64
	CostMicroUSD int64
}

// Swept counts what one retention sweep removed.
type Swept struct {
	Messages      int
	Conversations int
}

// Conversations is the per-owner conversation store; every call names the tenant and the owner and never reaches another person's data.
type Conversations interface {
	Create(ctx context.Context, c Conversation) error
	Get(ctx context.Context, tenant, owner, id string) (Conversation, bool, error)
	List(ctx context.Context, tenant, owner string, limit int) ([]Conversation, error)
	Messages(ctx context.Context, tenant, owner, id string) ([]Message, error)
	Append(ctx context.Context, tenant, owner, id string, m Message) (Message, error)
	Delete(ctx context.Context, tenant, owner, id string) (bool, error)
	Sweep(ctx context.Context, tenant string, before time.Time) (Swept, error)
}

// Meter records spending and reports it for the budget pre-check; it satisfies policy.UsageMeter.
type Meter interface {
	policy.UsageMeter
	Add(ctx context.Context, u Usage) error
}

// Turns caps the turns one person runs at once; a lease that expires frees its slot after a crash.
type Turns interface {
	BeginTurn(ctx context.Context, now time.Time, tenant, owner string, max int, ttl time.Duration) (id string, ok bool, err error)
	EndTurn(ctx context.Context, tenant, id string) error
}

// Store is everything the assistant persists.
type Store interface {
	Conversations
	Meter
	Turns
}

// NewID returns a random conversation or turn id.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// ValidID reports whether id has the shape NewID returns.
func ValidID(id string) bool { return idPattern.MatchString(id) }

func validIdent(s string) bool { return s != "" && len(s) <= maxIdent }

// ValidateConversation checks the fields a store keys and filters by.
func ValidateConversation(c Conversation) error {
	if !ValidID(c.ID) || !validIdent(c.Tenant) || !validIdent(c.Owner) || len(c.Title) > MaxTitle || len(c.Context.Repo) > maxIdent {
		return ErrInvalid
	}
	return nil
}

// ValidateMessage checks a message before it is stored.
func ValidateMessage(m Message) error {
	if m.Role != provider.RoleUser && m.Role != provider.RoleAssistant {
		return ErrInvalid
	}
	raw, err := json.Marshal(m.Parts)
	if err != nil || len(raw) > MaxPartsBytes || m.TokensIn < 0 || m.TokensOut < 0 {
		return ErrInvalid
	}
	return nil
}

// ValidateUsage checks a usage row before it is added.
func ValidateUsage(u Usage) error {
	if !validIdent(u.Tenant) || !validIdent(u.User) || u.Model == "" || len(u.Model) > maxIdent ||
		u.Input < 0 || u.Output < 0 || u.CacheRead < 0 || u.CostMicroUSD < 0 {
		return ErrInvalid
	}
	return nil
}

// Day truncates t to its UTC day.
func Day(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

// Title derives a conversation title from the first user message, cut at MaxTitle bytes on a rune boundary.
func Title(text string) string {
	out := make([]rune, 0, MaxTitle)
	n := 0
	for _, r := range text {
		if r == '\n' || r == '\r' || r == '\t' {
			r = ' '
		}
		size := len(string(r))
		if n+size > MaxTitle {
			break
		}
		n += size
		out = append(out, r)
	}
	return string(out)
}
