package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/ai/provider/fake"
	"github.com/versatile-sh/mitoshi/internal/mcp"
)

func okRegistry() *stubRegistry {
	return newRegistry(func(string, json.RawMessage) mcp.CallResult { return textResult(`{"runs":[{"id":1}]}`) })
}

func TestPlainAnswerStreamsStoresAndMeters(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	p := fake.New("fake", usageTurn(fake.Text("The build ", "is fine."), 100, 20))
	evs := collect(context.Background(), newTurn(sink, okRegistry(), p, "how is the build?"))
	if got := answerText(evs); got != "The build is fine." {
		t.Fatalf("answer = %q", got)
	}
	if end := last(evs); end.Kind != KindDone || end.Stop != StopEnd || end.Usage.Input != 100 || end.Usage.Output != 20 {
		t.Fatalf("last = %+v", end)
	}
	msgs := sink.Messages(t)
	if len(msgs) != 2 || msgs[0].Role != provider.RoleUser || msgs[1].Parts[0].Text != "The build is fine." {
		t.Fatalf("stored = %+v", msgs)
	}
	spent, _ := sink.store.Spent(context.Background(), testTenant, testUser, testNow)
	if spent.UserMicroUSD != Cost(newTurn(sink, nil, nil, "").Price, provider.Usage{InputTokens: 100, OutputTokens: 20}) || spent.UserMicroUSD == 0 {
		t.Errorf("spent = %+v", spent)
	}
	if got := sink.Audits("ai.turn"); len(got) != 1 || !strings.Contains(got[0], "prompt_sha256=") || strings.Contains(got[0], "how is the build") {
		t.Errorf("turn audit = %v", got)
	}
}

func TestAuditContentFullStoresTheRedactedText(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	turn := newTurn(sink, okRegistry(), fake.New("fake", fake.Text("ok")), "token ghp_abcdefghijklmnopqrstuvwxyz0123456789 please")
	turn.Decision.AuditContent = "full"
	collect(context.Background(), turn)
	got := sink.Audits("ai.turn")
	if len(got) != 1 || !strings.Contains(got[0], "prompt=") || strings.Contains(got[0], "ghp_abcdef") {
		t.Errorf("audit = %v", got)
	}
}

func TestUserMessageIsRedactedBeforeProviderAndStorage(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	p := fake.New("fake", fake.Text("ok"))
	collect(context.Background(), newTurn(sink, okRegistry(), p, "why? password=hunter2hunter2 and ghp_abcdefghijklmnopqrstuvwxyz0123456789"))
	req := p.Requests()[0]
	sent := req.Messages[len(req.Messages)-1].Text
	stored := sink.Messages(t)[0].Parts[0].Text
	for _, s := range []string{sent, stored} {
		if strings.Contains(s, "hunter2") || strings.Contains(s, "ghp_abcdef") {
			t.Errorf("secret reached %q", s)
		}
	}
	if sent != stored {
		t.Errorf("stored %q differs from sent %q", stored, sent)
	}
}

func TestToolCallRunsThroughTheRegistryAndWrapsTheResult(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	reg := okRegistry()
	p := fake.New("fake", fake.ToolCall("c1", "list_runs", `{"repo":"acme/app"}`), fake.Text("One run."))
	evs := collect(context.Background(), newTurn(sink, reg, p, "list"))
	if got := reg.Calls(); len(got) != 1 || !strings.HasPrefix(got[0], "list_runs ") {
		t.Fatalf("calls = %v", got)
	}
	if len(sink.tools) != 1 || sink.tools[0] != "list_runs" {
		t.Errorf("tool audit hook = %v", sink.tools)
	}
	var call, res *Event
	for i := range evs {
		switch evs[i].Kind {
		case KindToolCall:
			call = &evs[i]
		case KindToolResult:
			res = &evs[i]
		}
	}
	if call == nil || res == nil || res.ErrCode != "" || res.Output != `{"runs":[{"id":1}]}` || res.UIKind != "finding" {
		t.Fatalf("call=%+v result=%+v", call, res)
	}
	second := p.Requests()[1]
	tr := second.Messages[len(second.Messages)-1].ToolResults
	if len(tr) != 1 || !strings.Contains(tr[0].Content, `"untrusted":true`) {
		t.Fatalf("model saw %+v", tr)
	}
}

func TestOnlyReadOnlyToolsOfGrantedClassesAreOffered(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	turn := newTurn(sink, okRegistry(), fake.New("fake", fake.Text("ok")), "hi")
	turn.Decision.Classes = []policy.Class{policy.ClassRunMetadata}
	p := turn.Provider.(*fake.Provider)
	collect(context.Background(), turn)
	var names []string
	for _, tl := range p.Requests()[0].Tools {
		names = append(names, tl.Name)
	}
	if strings.Join(names, ",") != "compare_runs,list_runs" {
		t.Errorf("offered = %v", names)
	}
}

func TestToolForAnotherTenantAnswersNotFoundWithoutRunning(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	reg := okRegistry()
	p := fake.New("fake", fake.ToolCall("c1", "list_runs", `{"repo":"rival/app"}`), fake.Text("I cannot see it."))
	evs := collect(context.Background(), newTurn(sink, reg, p, "list rival"))
	if len(reg.Calls()) != 0 {
		t.Fatalf("a foreign repository reached the backend: %v", reg.Calls())
	}
	for _, e := range evs {
		if e.Kind == KindToolResult && e.ErrCode != ToolNotFound {
			t.Errorf("result = %+v", e)
		}
	}
}

func TestOmittedRepoIsFilledWithTheContextRepository(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	reg := okRegistry()
	p := fake.New("fake", fake.ToolCall("c1", "get_insights", `{}`), fake.Text("done"))
	collect(context.Background(), newTurn(sink, reg, p, "insights"))
	if got := reg.Calls(); len(got) != 1 || got[0] != `get_insights {"repo":"acme/app"}` {
		t.Errorf("calls = %v", got)
	}
}

func TestToolCallCapEndsTheTurnAndAnswersEveryCall(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	reg := okRegistry()
	many := fake.Turn{Events: []provider.Event{
		{Kind: provider.EventToolCall, Call: provider.ToolCall{ID: "a", Name: "list_runs", Input: []byte(`{"repo":"acme/a"}`)}},
		{Kind: provider.EventToolCall, Call: provider.ToolCall{ID: "b", Name: "list_runs", Input: []byte(`{"repo":"acme/b"}`)}},
		{Kind: provider.EventToolCall, Call: provider.ToolCall{ID: "c", Name: "list_runs", Input: []byte(`{"repo":"acme/c"}`)}},
		{Kind: provider.EventToolCall, Call: provider.ToolCall{ID: "d", Name: "list_runs", Input: []byte(`{"repo":"acme/d"}`)}},
		{Kind: provider.EventStop, Stop: provider.StopToolUse},
	}}
	evs := collect(context.Background(), newTurn(sink, reg, fake.New("fake", many), "go"))
	if len(reg.Calls()) != 3 {
		t.Fatalf("executed %d calls, want the cap of 3", len(reg.Calls()))
	}
	if end := last(evs); end.Kind != KindDone || end.Stop != StopToolLimit {
		t.Fatalf("last = %+v", end)
	}
	msgs := sink.Messages(t)
	results := msgs[len(msgs)-1].Parts
	if len(results) != 4 || results[3].Type != conv.PartToolResult || !results[3].IsError {
		t.Fatalf("results = %+v", results)
	}
}

func TestRepeatedIdenticalCallIsNotExecutedTwice(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	reg := okRegistry()
	p := fake.New("fake",
		fake.ToolCall("c1", "list_runs", `{"repo":"acme/app"}`),
		fake.ToolCall("c2", "list_runs", `{"repo": "acme/app"}`),
		fake.Text("done"))
	collect(context.Background(), newTurn(sink, reg, p, "go"))
	if len(reg.Calls()) != 1 {
		t.Errorf("calls = %v", reg.Calls())
	}
}

func TestTurnTimeoutEndsWithATimeoutError(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	turn := newTurn(sink, okRegistry(), fake.New("fake", fake.Slow(fake.Text("a", "b"), 3*time.Second)), "go")
	turn.Decision.Limits.TurnSeconds = 1
	start := time.Now()
	evs := collect(context.Background(), turn)
	if end := last(evs); end.Kind != KindError || end.ErrCode != CodeTimeout {
		t.Fatalf("last = %+v", end)
	}
	if time.Since(start) > 2500*time.Millisecond {
		t.Errorf("timeout took %v", time.Since(start))
	}
}

func TestCancellationStopsTheStreamAndStoresInterrupted(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := fake.New("fake", fake.Slow(fake.Text("a", "b", "c"), 50*time.Millisecond))
	var evs []Event
	for ev := range Run(ctx, newTurn(sink, okRegistry(), p, "go")) {
		evs = append(evs, ev)
		if ev.Kind == KindDelta {
			cancel()
		}
	}
	if end := last(evs); end.Kind != KindError || end.ErrCode != CodeInterrupted {
		t.Fatalf("last = %+v", end)
	}
	msgs := sink.Messages(t)
	tail := msgs[len(msgs)-1]
	if tail.Role != provider.RoleAssistant || tail.Parts[len(tail.Parts)-1].Text != CodeInterrupted {
		t.Errorf("stored tail = %+v", tail)
	}
}

func TestConsumerThatStopsRangingStillStoresTheTurn(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	p := fake.New("fake", fake.Slow(fake.Text("a", "b", "c"), 10*time.Millisecond))
	for ev := range Run(context.Background(), newTurn(sink, okRegistry(), p, "go")) {
		if ev.Kind == KindDelta {
			break
		}
	}
	if msgs := sink.Messages(t); len(msgs) < 1 {
		t.Fatalf("stored = %+v", msgs)
	}
}

func TestRefusalEndsWithANeutralMessageAndAnAuditRow(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	evs := collect(context.Background(), newTurn(sink, okRegistry(), fake.New("fake", fake.Refusal("cyber")), "go"))
	if end := last(evs); end.Kind != KindDone || end.Stop != StopRefusal || answerText(evs) != RefusalMessage {
		t.Fatalf("events = %+v", evs)
	}
	if got := sink.Audits("ai.denied"); len(got) != 1 || !strings.Contains(got[0], "category=cyber") {
		t.Errorf("denied audit = %v", got)
	}
}

func TestBudgetStopsTheTurnBeforeTheNextModelCall(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	turn := newTurn(sink, okRegistry(), fake.New("fake", usageTurn(fake.ToolCall("c1", "list_runs", `{"repo":"acme/app"}`), 1_000_000, 0), fake.Text("never")), "go")
	turn.Decision.Budgets.UserDayMicroUSD = 500_000
	evs := collect(context.Background(), turn)
	if end := last(evs); end.Kind != KindError || end.ErrCode != CodeBudget {
		t.Fatalf("last = %+v", end)
	}
	if got := sink.Audits("ai.budget"); len(got) != 1 {
		t.Errorf("budget audit = %v", got)
	}
}

func TestProviderFailureIsAGenericError(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	err := &provider.Error{Provider: "fake", Kind: provider.ErrServer, Status: 500, Message: "boom"}
	evs := collect(context.Background(), newTurn(sink, okRegistry(), fake.New("fake", fake.Fail(err)), "go"))
	end := last(evs)
	if end.Kind != KindError || end.ErrCode != CodeProvider || !errors.Is(end.Cause, err) {
		t.Fatalf("last = %+v", end)
	}
}

func TestOutputTokenCapEndsWithMaxTokens(t *testing.T) {
	t.Parallel()
	sink := newSink(t)
	turn := newTurn(sink, okRegistry(), fake.New("fake", usageTurn(fake.ToolCall("c1", "list_runs", `{"repo":"acme/app"}`), 10, 1000), fake.Text("never")), "go")
	evs := collect(context.Background(), turn)
	if end := last(evs); end.Kind != KindDone || end.Stop != StopMaxTokens {
		t.Fatalf("last = %+v", end)
	}
}

func TestHistoryReplaysAndDropsUnansweredToolCalls(t *testing.T) {
	t.Parallel()
	hist := []conv.Message{
		{Role: provider.RoleUser, Parts: []conv.Part{{Type: conv.PartText, Text: "first"}}},
		{Role: provider.RoleAssistant, Parts: []conv.Part{{Type: conv.PartText, Text: "calling"}, {Type: conv.PartToolCall, CallID: "x", Tool: "list_runs", Input: []byte(`{}`)}}},
		{Role: provider.RoleUser, Parts: []conv.Part{{Type: conv.PartText, Text: "second"}}},
	}
	got := replay(hist)
	if len(got) != 3 {
		t.Fatalf("replay = %+v", got)
	}
	for _, m := range got {
		if len(m.ToolCalls) != 0 {
			t.Errorf("unanswered tool call replayed: %+v", m)
		}
	}
}

func TestCostRoundsUp(t *testing.T) {
	t.Parallel()
	price := newTurn(newSink(t), nil, nil, "").Price
	if got := Cost(price, provider.Usage{InputTokens: 1}); got != 1 {
		t.Errorf("cost of one token = %d", got)
	}
	if got := Cost(price, provider.Usage{InputTokens: 2_000_000, OutputTokens: 1_000_000}); got != 7_000_000 {
		t.Errorf("cost = %d", got)
	}
}
