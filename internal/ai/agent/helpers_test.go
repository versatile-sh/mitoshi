package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/fake"
	"github.com/versatile-sh/mitoshi/internal/mcp"
)

const (
	testTenant = "acme"
	testUser   = "42/alice"
)

var testNow = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

type stubRegistry struct {
	mu      sync.Mutex
	defs    []mcp.ToolDef
	called  []string
	handler func(name string, args json.RawMessage) mcp.CallResult
}

func (s *stubRegistry) Tools() []mcp.ToolDef { return append([]mcp.ToolDef(nil), s.defs...) }

func (s *stubRegistry) Call(_ context.Context, name string, args json.RawMessage) (mcp.CallResult, bool) {
	s.mu.Lock()
	s.called = append(s.called, name+" "+string(args))
	s.mu.Unlock()
	return s.handler(name, args), true
}

func (s *stubRegistry) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.called...)
}

func textResult(s string) mcp.CallResult {
	return mcp.CallResult{Content: []mcp.Content{{Type: "text", Text: s}}}
}

func schema(required []string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

func str() map[string]any { return map[string]any{"type": "string"} }

func newRegistry(handler func(string, json.RawMessage) mcp.CallResult) *stubRegistry {
	ro := func(class string) mcp.Annotations {
		return mcp.Annotations{ReadOnly: true, DataClass: class, UIKind: "finding"}
	}
	return &stubRegistry{handler: handler, defs: []mcp.ToolDef{
		{Name: "list_runs", Description: "List runs", InputSchema: schema([]string{"repo"}, map[string]any{"repo": str()}), Annotations: ro(mcp.ClassRunMetadata)},
		{Name: "get_insights", Description: "Insights", InputSchema: schema(nil, map[string]any{"repo": str()}), Annotations: ro(mcp.ClassFindings)},
		{Name: "get_diagnosis", Description: "Diagnosis", InputSchema: schema([]string{"url"}, map[string]any{"url": str()}), Annotations: ro(mcp.ClassDiagnostics)},
		{Name: "compare_runs", Description: "Compare", InputSchema: schema([]string{"url_a", "url_b"}, map[string]any{"url_a": str(), "url_b": str()}), Annotations: ro(mcp.ClassRunMetadata)},
		{Name: "rerun_workflow", Description: "Writes", InputSchema: schema(nil, map[string]any{}), Annotations: mcp.Annotations{ReadOnly: false, DataClass: mcp.ClassRunMetadata}},
	}}
}

type memSink struct {
	store  *conv.Memory
	convID string
	mu     sync.Mutex
	audits []string
	tools  []string
}

func newSink(t *testing.T) *memSink {
	t.Helper()
	s := &memSink{store: conv.NewMemory(), convID: conv.NewID()}
	err := s.store.Create(context.Background(), conv.Conversation{ID: s.convID, Tenant: testTenant, Owner: testUser, CreatedAt: testNow, UpdatedAt: testNow})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (m *memSink) Append(ctx context.Context, msg conv.Message) (conv.Message, error) {
	return m.store.Append(ctx, testTenant, testUser, m.convID, msg)
}

func (m *memSink) Metered(ctx context.Context, u conv.Usage) error { return m.store.Add(ctx, u) }

func (m *memSink) ToolCalled(_ context.Context, tool string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tools = append(m.tools, tool)
}

func (m *memSink) Audit(_ context.Context, action, detail string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits = append(m.audits, action+" "+detail)
}

func (m *memSink) Audits(action string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, a := range m.audits {
		if strings.HasPrefix(a, action+" ") {
			out = append(out, a)
		}
	}
	return out
}

func (m *memSink) Messages(t *testing.T) []conv.Message {
	t.Helper()
	msgs, err := m.store.Messages(context.Background(), testTenant, testUser, m.convID)
	if err != nil {
		t.Fatal(err)
	}
	return msgs
}

func testDecision() policy.Decision {
	return policy.Decision{
		Allow: true, Code: policy.CodeOK, Model: "m1", Classes: policy.AllClasses,
		Provider: provider.Entry{ID: "fake", Kind: "fake", Locality: provider.Private, Models: []string{"m1"}},
		Limits:   policy.Limits{MaxToolCalls: 3, TurnSeconds: 5, MaxTurnTokens: 1000, RequestsPerMinute: 20, ActiveTurns: 2},
		Budgets:  policy.Budgets{UserDayMicroUSD: 1_000_000, TenantDayMicroUSD: 10_000_000},
	}
}

func newTurn(sink *memSink, reg Registry, p provider.Provider, message string) Turn {
	return Turn{
		Provider: p, Registry: reg, Scope: Scope{Tenant: testTenant, Repo: testTenant + "/app"}, Decision: testDecision(),
		Price: policy.Price{InputMicroUSD: 1_000_000, OutputMicroUSD: 5_000_000}, Sink: sink, Tenant: testTenant, User: testUser,
		Context: conv.Context{Repo: testTenant + "/app"}, Message: message, Now: func() time.Time { return testNow },
	}
}

func collect(ctx context.Context, t Turn) []Event {
	var out []Event
	for ev := range Run(ctx, t) {
		out = append(out, ev)
	}
	return out
}

func kinds(evs []Event) []Kind {
	out := make([]Kind, len(evs))
	for i, e := range evs {
		out[i] = e.Kind
	}
	return out
}

func last(evs []Event) Event { return evs[len(evs)-1] }

func answerText(evs []Event) string {
	var b strings.Builder
	for _, e := range evs {
		if e.Kind == KindDelta {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

func usageTurn(t fake.Turn, in, out int) fake.Turn {
	ev := provider.Event{Kind: provider.EventUsage, Usage: provider.Usage{InputTokens: in, OutputTokens: out}}
	t.Events = append([]provider.Event{ev}, t.Events...)
	return t
}
