// Package agent runs one assistant turn: model and tools in a bounded loop, every tool call under the caller's own authorization.
package agent

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/envelope"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/redact"
)

//go:embed system.md
var systemPrompt string

// SystemPrompt is the static system text; no tool result or user text is ever added to it.
func SystemPrompt() string { return systemPrompt }

// RefusalMessage is what the user sees when the model refuses.
const RefusalMessage = "I cannot help with that request."

// Registry is the tool registry a turn calls; *mcp.Core built on the caller's backend satisfies it.
type Registry interface {
	Tools() []mcp.ToolDef
	Call(ctx context.Context, name string, args json.RawMessage) (mcp.CallResult, bool)
}

// Turn is everything one run needs; Decision comes from policy.Decide and carries the limits.
type Turn struct {
	Provider provider.Provider
	Registry Registry
	Scope    Scope
	Decision policy.Decision
	Price    policy.Price
	Effort   string
	Redactor *redact.Redactor
	Sink     Sink
	Tenant   string
	User     string
	Context  conv.Context
	History  []conv.Message
	Message  string
	Now      func() time.Time
}

// VolatileContext describes the conversation context from validated identifiers only.
func VolatileContext(c conv.Context) string {
	var b strings.Builder
	b.WriteString("Conversation context (identifiers only):")
	if c.Repo != "" {
		b.WriteString(" repository " + c.Repo + ";")
	}
	if c.RunID != 0 {
		b.WriteString(" run " + strconv.FormatInt(c.RunID, 10) + ";")
	}
	if c.Attempt != 0 {
		b.WriteString(" attempt " + strconv.Itoa(c.Attempt) + ";")
	}
	if c.Job != 0 {
		b.WriteString(" job " + strconv.FormatInt(c.Job, 10) + ";")
	}
	if c.PR != 0 {
		b.WriteString(" pull request " + strconv.Itoa(c.PR) + ";")
	}
	return b.String()
}

// Cost prices usage in micro-USD per million tokens, rounded up; cache writes bill as input.
func Cost(p policy.Price, u provider.Usage) int64 {
	total := int64(u.InputTokens+u.CacheWriteTokens)*p.InputMicroUSD +
		int64(u.OutputTokens)*p.OutputMicroUSD + int64(u.CacheReadTokens)*p.CacheReadMicroUSD
	return (total + 999_999) / 1_000_000
}

type runner struct {
	t        Turn
	parent   context.Context
	ctx      context.Context
	persist  context.Context
	yield    func(Event) bool
	gone     bool
	cancel   context.CancelFunc
	msgs     []provider.Message
	tools    []provider.Tool
	defs     map[string]mcp.ToolDef
	schemas  map[string]json.RawMessage
	seen     map[string]bool
	urls     *urlFilter
	prompt   string
	answer   strings.Builder
	calls    int
	usage    TurnUsage
	seq      int
	stop     string
	model    string
	finished bool
}

// Run streams one turn; ranging stops the turn, and the work done so far is stored.
func Run(ctx context.Context, t Turn) iter.Seq[Event] {
	return func(yield func(Event) bool) {
		if t.Now == nil {
			t.Now = time.Now
		}
		limit := time.Duration(t.Decision.Limits.TurnSeconds) * time.Second
		if limit <= 0 {
			limit = 120 * time.Second
		}
		tctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		r := &runner{
			t: t, parent: ctx, ctx: tctx, persist: context.WithoutCancel(ctx), yield: yield, cancel: cancel,
			defs: map[string]mcp.ToolDef{}, schemas: map[string]json.RawMessage{}, seen: map[string]bool{},
			urls: &urlFilter{allowed: urlSet{}}, model: t.Decision.Model,
		}
		r.run()
	}
}

func (r *runner) emit(ev Event) {
	ev.Seq = r.seq
	if !r.gone && !r.yield(ev) {
		r.gone = true
		r.cancel()
	}
}

func (r *runner) audit(action, detail string) { r.t.Sink.Audit(r.persist, action, detail) }

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (r *runner) store(m conv.Message) bool {
	if m.CreatedAt.IsZero() {
		m.CreatedAt = r.t.Now().UTC()
	}
	got, err := r.t.Sink.Append(r.persist, m)
	if err != nil {
		r.emit(Event{Kind: KindError, ErrCode: CodeInternal, Cause: err})
		r.finished = true
		return false
	}
	r.seq = got.Seq
	return true
}

func (r *runner) offered() {
	defs := r.t.Registry.Tools()
	slices.SortFunc(defs, func(a, b mcp.ToolDef) int { return strings.Compare(a.Name, b.Name) })
	for _, d := range defs {
		if !d.Annotations.ReadOnly || !r.t.Decision.Offers(policy.Class(d.Annotations.DataClass)) {
			continue
		}
		schema, err := json.Marshal(d.InputSchema)
		if err != nil {
			continue
		}
		r.defs[d.Name] = d
		r.schemas[d.Name] = schema
		r.tools = append(r.tools, provider.Tool{Name: d.Name, Description: d.Description, Schema: schema})
	}
}

func (r *runner) run() {
	r.prompt = r.t.Redactor.Redact(r.t.Message)
	r.offered()
	for _, m := range r.t.History {
		for _, p := range m.Parts {
			if p.Type == conv.PartToolResult {
				r.urls.allowed.addEnvelope(p.Text)
			}
		}
	}
	r.msgs = replay(r.t.History)
	defer func() {
		r.finalAudit()
	}()
	if !r.store(conv.Message{Role: provider.RoleUser, Parts: []conv.Part{{Type: conv.PartText, Text: r.prompt}}}) {
		return
	}
	r.msgs = append(r.msgs, provider.Message{Role: provider.RoleUser, Text: r.prompt})
	for !r.finished {
		if !r.step() {
			return
		}
	}
}

func (r *runner) finalAudit() {
	d := r.t.Decision
	detail := fmt.Sprintf("provider=%s model=%s input=%d output=%d cache_read=%d cost_micro_usd=%d tool_calls=%d stop=%s prompt_sha256=%s answer_sha256=%s",
		d.Provider.ID, r.model, r.usage.Input, r.usage.Output, r.usage.CacheRead, r.usage.CostMicroUSD, r.calls, r.stop, digest(r.prompt), digest(r.answer.String()))
	if d.AuditContent == policy.AuditFull {
		detail += " prompt=" + strconv.Quote(r.prompt) + " answer=" + strconv.Quote(r.answer.String())
	}
	r.audit("ai.turn", detail)
}

func (r *runner) fail(code string, cause error) {
	r.stop = "error:" + code
	r.emit(Event{Kind: KindError, ErrCode: code, Cause: cause})
	r.finished = true
}

func (r *runner) done(reason string) {
	r.stop = reason
	r.emit(Event{Kind: KindDone, Stop: reason, Usage: r.usage})
	r.finished = true
}

func (r *runner) preflight() bool {
	d := r.t.Decision
	user := d.Spend.UserMicroUSD + r.usage.CostMicroUSD
	tenant := d.Spend.TenantMicroUSD + r.usage.CostMicroUSD
	switch {
	case d.Budgets.UserDayMicroUSD > 0 && user >= d.Budgets.UserDayMicroUSD:
		r.audit("ai.budget", fmt.Sprintf("scope=user spent=%d limit=%d", user, d.Budgets.UserDayMicroUSD))
	case d.Budgets.TenantDayMicroUSD > 0 && tenant >= d.Budgets.TenantDayMicroUSD:
		r.audit("ai.budget", fmt.Sprintf("scope=tenant spent=%d limit=%d", tenant, d.Budgets.TenantDayMicroUSD))
	default:
		return true
	}
	r.fail(CodeBudget, nil)
	return false
}

type streamed struct {
	text     string
	calls    []provider.ToolCall
	rejected map[string]string
	blocks   json.RawMessage
	usage    provider.Usage
	stop     provider.StopReason
	category string
}

func (r *runner) ended() bool {
	if r.ctx.Err() == nil {
		return false
	}
	switch {
	case r.parent.Err() != nil || r.gone:
		r.fail(CodeInterrupted, nil)
	default:
		r.fail(CodeTimeout, nil)
	}
	return true
}

func (r *runner) step() bool {
	if r.ended() {
		return r.interrupted("")
	}
	if !r.preflight() {
		return false
	}
	remaining := r.t.Decision.Limits.MaxTurnTokens - r.usage.Output
	if remaining <= 0 {
		r.done(StopMaxTokens)
		return true
	}
	req := provider.Request{
		Model: r.t.Decision.Model, System: systemPrompt, Volatile: VolatileContext(r.t.Context),
		Tools: r.tools, Messages: r.msgs, MaxTokens: remaining, Effort: r.t.Effort,
	}
	events, err := r.t.Provider.Stream(r.ctx, req)
	if err != nil {
		r.providerFailed(err, "")
		return false
	}
	res, err := r.consume(events)
	if err != nil {
		r.providerFailed(err, res.text)
		return false
	}
	r.addUsage(res.usage)
	if !r.meter(res.usage) {
		return false
	}
	return r.afterStream(res)
}

func (r *runner) providerFailed(err error, partial string) {
	if r.ctx.Err() != nil {
		r.interrupted(partial)
		r.ended()
		return
	}
	if partial != "" {
		r.store(conv.Message{Role: provider.RoleAssistant, Model: r.model, Parts: []conv.Part{{Type: conv.PartText, Text: partial}, {Type: conv.PartStop, Text: "error"}}})
	}
	r.fail(CodeProvider, err)
}

func (r *runner) interrupted(partial string) bool {
	parts := []conv.Part{}
	if partial != "" {
		parts = append(parts, conv.Part{Type: conv.PartText, Text: partial})
	}
	parts = append(parts, conv.Part{Type: conv.PartStop, Text: CodeInterrupted})
	r.store(conv.Message{Role: provider.RoleAssistant, Model: r.model, Parts: parts})
	return false
}

func (r *runner) consume(events iter.Seq2[provider.Event, error]) (streamed, error) {
	res := streamed{rejected: map[string]string{}}
	var text strings.Builder
	for ev, err := range events {
		if err != nil {
			text.WriteString(r.urls.flush())
			res.text = text.String()
			return res, err
		}
		switch ev.Kind {
		case provider.EventText:
			if out := r.urls.write(ev.Text); out != "" {
				text.WriteString(out)
				r.emit(Event{Kind: KindDelta, Text: out})
			}
		case provider.EventToolCall:
			res.calls = append(res.calls, ev.Call)
		case provider.EventToolRejected:
			res.calls = append(res.calls, provider.ToolCall{ID: ev.Call.ID, Name: ev.Call.Name, Input: json.RawMessage("{}")})
			res.rejected[ev.Call.ID] = ev.Reason
		case provider.EventUsage:
			res.usage = addUsage(res.usage, ev.Usage)
		case provider.EventStop:
			res.stop, res.category = ev.Stop, ev.StopCategory
		}
		if len(ev.ProviderBlocks) > 0 {
			res.blocks = ev.ProviderBlocks
		}
		if r.gone {
			break
		}
	}
	if out := r.urls.flush(); out != "" {
		text.WriteString(out)
		r.emit(Event{Kind: KindDelta, Text: out})
	}
	res.text = text.String()
	if res.stop == "" && r.ctx.Err() == nil {
		return res, errors.New("stream ended without a stop reason")
	}
	if r.ctx.Err() != nil {
		return res, r.ctx.Err()
	}
	return res, nil
}

func addUsage(a, b provider.Usage) provider.Usage {
	a.InputTokens += b.InputTokens
	a.OutputTokens += b.OutputTokens
	a.CacheReadTokens += b.CacheReadTokens
	a.CacheWriteTokens += b.CacheWriteTokens
	return a
}

func (r *runner) addUsage(u provider.Usage) {
	r.usage.Input += u.InputTokens + u.CacheWriteTokens
	r.usage.Output += u.OutputTokens
	r.usage.CacheRead += u.CacheReadTokens
	r.usage.CostMicroUSD += Cost(r.t.Price, u)
}

func (r *runner) meter(u provider.Usage) bool {
	row := conv.Usage{
		Tenant: r.t.Tenant, User: r.t.User, Day: r.t.Now(), Model: r.model,
		Input: int64(u.InputTokens + u.CacheWriteTokens), Output: int64(u.OutputTokens), CacheRead: int64(u.CacheReadTokens), CostMicroUSD: Cost(r.t.Price, u),
	}
	if err := r.t.Sink.Metered(r.persist, row); err != nil {
		r.fail(CodeInternal, err)
		return false
	}
	r.emit(Event{Kind: KindUsage, Usage: r.usage})
	return true
}

func (r *runner) afterStream(res streamed) bool {
	acting := res.stop == provider.StopToolUse && len(res.calls) > 0
	msg := conv.Message{Role: provider.RoleAssistant, Model: r.model, TokensIn: res.usage.InputTokens, TokensOut: res.usage.OutputTokens}
	if res.text != "" {
		msg.Parts = append(msg.Parts, conv.Part{Type: conv.PartText, Text: res.text})
		r.answer.WriteString(res.text)
	}
	if acting {
		msg.ProviderBlocks = res.blocks
		for _, c := range res.calls {
			msg.Parts = append(msg.Parts, conv.Part{Type: conv.PartToolCall, CallID: c.ID, Tool: c.Name, Input: c.Input})
		}
	}
	switch res.stop {
	case provider.StopRefusal:
		msg.Parts = append(msg.Parts, conv.Part{Type: conv.PartText, Text: RefusalMessage}, conv.Part{Type: conv.PartStop, Text: StopRefusal})
		r.answer.WriteString(RefusalMessage)
		r.emit(Event{Kind: KindDelta, Text: RefusalMessage})
		r.audit("ai.denied", "reason=refusal category="+cleanCategory(res.category))
	case provider.StopMaxTokens:
		msg.Parts = append(msg.Parts, conv.Part{Type: conv.PartStop, Text: StopMaxTokens})
	}
	if len(msg.Parts) == 0 {
		msg.Parts = []conv.Part{{Type: conv.PartStop, Text: StopEnd}}
	}
	if !r.store(msg) {
		return false
	}
	switch {
	case res.stop == provider.StopRefusal:
		r.done(StopRefusal)
	case res.stop == provider.StopMaxTokens:
		r.done(StopMaxTokens)
	case !acting:
		r.done(StopEnd)
	default:
		r.msgs = append(r.msgs, provider.Message{Role: provider.RoleAssistant, Text: res.text, ToolCalls: res.calls, ProviderBlocks: res.blocks})
		return r.runTools(res)
	}
	return true
}

func cleanCategory(c string) string {
	if len(c) > 64 {
		c = c[:64]
	}
	return strings.Map(func(r rune) rune {
		if r == ' ' || r < 0x20 || r > 0x7e {
			return '_'
		}
		return r
	}, c)
}

type outcome struct {
	text    string
	isError bool
	code    string
}

func (r *runner) runTools(res streamed) bool {
	max := r.t.Decision.Limits.MaxToolCalls
	var parts []conv.Part
	var results []provider.ToolResult
	limitHit := false
	for _, c := range res.calls {
		var out outcome
		switch {
		case limitHit || r.calls >= max:
			limitHit = true
			out = outcome{text: "tool call limit reached for this turn", isError: true, code: ToolLimit}
		case r.ctx.Err() != nil:
			out = outcome{text: "interrupted", isError: true, code: ToolFailed}
		default:
			r.calls++
			out = r.execute(c, res.rejected[c.ID])
		}
		wrapped := envelope.Wrap(c.ID, out.text, out.isError, envelope.Options{Redactor: r.t.Redactor})
		r.urls.allowed.addText(out.text)
		parts = append(parts, conv.Part{Type: conv.PartToolResult, CallID: c.ID, Tool: c.Name, Text: wrapped.Content, IsError: out.isError})
		results = append(results, provider.ToolResult{ToolCallID: c.ID, Content: wrapped.Content, IsError: out.isError})
		ev := Event{Kind: KindToolResult, CallID: c.ID, Tool: c.Name, UIKind: r.defs[c.Name].Annotations.UIKind}
		if out.isError {
			ev.ErrCode = out.code
		} else {
			ev.Output = r.t.Redactor.Redact(out.text)
		}
		r.emit(ev)
	}
	if !r.store(conv.Message{Role: provider.RoleUser, Parts: parts}) {
		return false
	}
	r.msgs = append(r.msgs, provider.Message{Role: provider.RoleUser, ToolResults: results})
	switch {
	case r.ended():
		return false
	case limitHit:
		r.done(StopToolLimit)
	}
	return true
}

func (r *runner) execute(c provider.ToolCall, rejected string) outcome {
	r.emit(Event{Kind: KindToolCall, CallID: c.ID, Tool: c.Name, Input: c.Input})
	schema, offered := r.schemas[c.Name]
	switch {
	case !offered:
		return outcome{text: "unknown tool", isError: true, code: ToolNotFound}
	case rejected != "":
		return outcome{text: "invalid arguments: " + rejected, isError: true, code: ToolInvalid}
	}
	args, err := r.t.Scope.Rewrite(schema, c.Input)
	if err == nil {
		err = provider.ValidateJSON(schema, args)
	}
	switch {
	case errors.Is(err, errNotFound):
		return outcome{text: "not found", isError: true, code: ToolNotFound}
	case err != nil:
		return outcome{text: "invalid arguments", isError: true, code: ToolInvalid}
	}
	key := c.Name + "\x00" + canonical(args)
	if r.seen[key] {
		return outcome{text: "this exact call was already made in this turn; use its earlier result", isError: true, code: ToolInvalid}
	}
	r.seen[key] = true
	r.t.Sink.ToolCalled(r.persist, c.Name)
	res, ok := r.t.Registry.Call(r.ctx, c.Name, args)
	if !ok {
		return outcome{text: "unknown tool", isError: true, code: ToolNotFound}
	}
	var sb strings.Builder
	for _, p := range res.Content {
		sb.WriteString(p.Text)
	}
	text := sb.String()
	if res.IsError {
		code := ToolFailed
		if strings.Contains(text, `"not found"`) {
			code = ToolNotFound
		}
		return outcome{text: text, isError: true, code: code}
	}
	return outcome{text: text}
}

func canonical(args json.RawMessage) string {
	var v any
	if json.Unmarshal(args, &v) != nil {
		return string(args)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func replay(history []conv.Message) []provider.Message {
	var out []provider.Message
	for i, m := range history {
		pm := provider.Message{Role: m.Role, ProviderBlocks: m.ProviderBlocks}
		for _, p := range m.Parts {
			switch p.Type {
			case conv.PartText:
				pm.Text += p.Text
			case conv.PartToolCall:
				pm.ToolCalls = append(pm.ToolCalls, provider.ToolCall{ID: p.CallID, Name: p.Tool, Input: p.Input})
			case conv.PartToolResult:
				pm.ToolResults = append(pm.ToolResults, provider.ToolResult{ToolCallID: p.CallID, Content: p.Text, IsError: p.IsError})
			}
		}
		if len(pm.ToolCalls) > 0 && !answered(history, i, pm.ToolCalls) {
			pm.ToolCalls, pm.ProviderBlocks = nil, nil
		}
		if len(pm.ToolResults) > 0 && !asked(history, i, pm.ToolResults) {
			pm.ToolResults = nil
		}
		if pm.Text == "" && len(pm.ToolCalls) == 0 && len(pm.ToolResults) == 0 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Role == pm.Role && len(pm.ToolCalls) == 0 && len(pm.ToolResults) == 0 &&
			len(out[n-1].ToolCalls) == 0 && len(out[n-1].ToolResults) == 0 {
			out[n-1].Text += "\n\n" + pm.Text
			out[n-1].ProviderBlocks = nil
			continue
		}
		out = append(out, pm)
	}
	return out
}

func answered(h []conv.Message, i int, calls []provider.ToolCall) bool {
	if i+1 >= len(h) {
		return false
	}
	have := map[string]bool{}
	for _, p := range h[i+1].Parts {
		if p.Type == conv.PartToolResult {
			have[p.CallID] = true
		}
	}
	for _, c := range calls {
		if !have[c.ID] {
			return false
		}
	}
	return true
}

func asked(h []conv.Message, i int, results []provider.ToolResult) bool {
	if i == 0 {
		return false
	}
	have := map[string]bool{}
	for _, p := range h[i-1].Parts {
		if p.Type == conv.PartToolCall {
			have[p.CallID] = true
		}
	}
	for _, r := range results {
		if !have[r.ToolCallID] {
			return false
		}
	}
	return true
}
