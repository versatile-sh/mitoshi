package aiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/ai/agent"
	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	// ChatSchema names the chat stream schema version.
	ChatSchema     = "mitoshi.chat/1"
	maxChatBody    = 32 << 10
	maxChatMessage = 8000
	// ChatInlineMax caps a tool result carried inline in the stream.
	ChatInlineMax  = 16 << 10
	chatListMax    = 100
	turnLeaseSlack = 30 * time.Second
	sweepEvery     = time.Hour
	refRows        = 100
)

type chatContext struct {
	Repo    string `json:"repo"`
	RunID   int64  `json:"run_id"`
	Attempt int    `json:"attempt"`
	Job     int64  `json:"job"`
	PR      int    `json:"pr"`
}

type chatRequest struct {
	ConversationID string       `json:"conversation_id"`
	Message        string       `json:"message"`
	Context        *chatContext `json:"context"`
}

// ChatRef is the dashboard link that reproduces a tool call.
type ChatRef struct {
	Path  string            `json:"path"`
	Query map[string]string `json:"query"`
}

// ChatToolResult is a tool result as the chat stream carries it.
type ChatToolResult struct {
	CallID  string          `json:"call_id"`
	Tool    string          `json:"tool"`
	Kind    string          `json:"kind,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Ref     *ChatRef        `json:"ref,omitempty"`
	Omitted bool            `json:"omitted,omitempty"`
	Error   string          `json:"error,omitempty"`
}

type chatMessageView struct {
	Seq       int         `json:"seq"`
	Role      string      `json:"role"`
	Parts     []conv.Part `json:"parts"`
	Model     string      `json:"model,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
}

type chatConversationView struct {
	conv.Conversation
	Messages []chatMessageView `json:"messages"`
}

// MountAssistant registers the assistant chat endpoints.
func (s *Handlers) MountAssistant(mux httpx.Router) {
	mux.HandleFunc("POST /api/assistant/chat", s.handleChat)
	mux.HandleFunc("GET /api/assistant/conversations", s.handleChatList)
	mux.HandleFunc("GET /api/assistant/conversations/{id}", s.handleChatGet)
	mux.HandleFunc("DELETE /api/assistant/conversations/{id}", s.handleChatDelete)
}

func (s *Handlers) assistantOn() bool {
	return s.opt.Auth != nil && s.opt.Policy != nil && s.opt.AI.Assistant()
}

func (s *Handlers) chatAllow(actor string) bool {
	s.chatOnce.Do(func() {
		rpm := float64(s.opt.AI.Operator.Limits.RequestsPerMinute)
		if rpm <= 0 {
			rpm = 20
		}
		s.chatLimit = httpx.NewLimiter(rpm/60, rpm, s.now)
	})
	return s.chatLimit.Allow(actor)
}

func (s *Handlers) assistantSession(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	if !s.assistantOn() {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return auth.User{}, false
	}
	sess, ok := s.sessions.LiveSession(r)
	switch {
	case !ok:
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return auth.User{}, false
	case !sess.Linked():
		httpx.WriteProblem(w, r, http.StatusForbidden, guard.MsgLinkRequired)
		return auth.User{}, false
	}
	return s.G.UserOf(sess), true
}

func (s *Handlers) assistantTenants(ctx context.Context, u auth.User) []string {
	var out []string
	for _, t := range s.G.AuditTenants() {
		if t != rbac.SystemTenant && s.opt.Policy.Decide(guard.SubjectOf(u), rbac.Resource{Owner: t, Complete: true}, rbac.ActionUseAI).Allow {
			out = append(out, t)
			reach.AddTenant(ctx, t)
		}
	}
	return out
}

func (s *Handlers) findChat(ctx context.Context, tenants []string, owner, id string) (conv.Conversation, bool) {
	if !conv.ValidID(id) {
		return conv.Conversation{}, false
	}
	for _, t := range tenants {
		if c, ok, err := s.opt.AI.Chats.Get(ctx, t, owner, id); err == nil && ok {
			return c, true
		}
	}
	return conv.Conversation{}, false
}

func validChatContext(c *chatContext) bool {
	return c != nil && httpx.ValidRepo(c.Repo) && c.RunID >= 0 && c.Attempt >= 0 && c.Attempt <= 1000 && c.Job >= 0 && c.PR >= 0 && c.PR <= 10_000_000
}

type chatSink struct {
	s      *Handlers
	actor  string
	tenant string
	owner  string
	convID string
}

func (k *chatSink) Append(ctx context.Context, m conv.Message) (conv.Message, error) {
	return k.s.opt.AI.Chats.Append(ctx, k.tenant, k.owner, k.convID, m)
}

func (k *chatSink) Metered(ctx context.Context, u conv.Usage) error {
	return k.s.opt.AI.Chats.Add(ctx, u)
}

func (k *chatSink) ToolCalled(ctx context.Context, tool string) {
	k.s.G.Audit(ctx, k.actor, "mcp.tool_call", tool, "")
}

func (k *chatSink) Audit(ctx context.Context, action, detail string) {
	k.s.G.Audit(ctx, k.actor, action, k.convID, detail)
}

func (s *Handlers) handleChat(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok || !s.G.MutationAllowed(w, r) {
		return
	}
	actor := auth.ActorOf(user)
	if !s.chatAllow(actor) {
		w.Header().Set("Retry-After", "3")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	var body chatRequest
	if !httpx.DecodeJSON(w, r, maxChatBody, true, &body, "the body is not a valid chat request") {
		return
	}
	msg := strings.TrimSpace(body.Message)
	if msg == "" || len(msg) > maxChatMessage || !utf8.ValidString(msg) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "message must be 1 to 8000 characters of text")
		return
	}
	ctx := r.Context()
	tenants := s.assistantTenants(ctx, user)
	c, existing, ok := s.chatTarget(w, r, body, tenants, actor, msg)
	if !ok {
		return
	}
	if code, _ := s.G.Check(r, c.Context.Repo, rbac.ActionReadRuns, rbac.ActionUseAI); code != 0 {
		if code == http.StatusUnauthorized {
			httpx.WriteProblem(w, r, code, "login required")
		} else {
			httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		}
		return
	}
	setting, err := s.opt.AI.Store.Get(ctx, c.Tenant)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the assistant is unavailable")
		return
	}
	d := policy.Decide(ctx, policy.Input{
		Operator: s.opt.AI.Operator, Setting: setting.Setting, Meter: s.opt.AI.Chats, Now: s.now(),
		Caller: policy.Caller{Tenant: c.Tenant, User: actor, UseAI: true},
	})
	if !d.Allow {
		s.chatDenied(w, r, actor, c, d)
		return
	}
	prov, ok := s.opt.AI.Providers.Provider(d.Provider.ID)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "the assistant is unavailable")
		return
	}
	lease := time.Duration(d.Limits.TurnSeconds)*time.Second + turnLeaseSlack
	turnID, granted, err := s.opt.AI.Chats.BeginTurn(ctx, s.now(), c.Tenant, actor, d.Limits.ActiveTurns, lease)
	switch {
	case err != nil:
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the assistant is unavailable")
		return
	case !granted:
		w.Header().Set("Retry-After", "5")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "too many active turns")
		return
	}
	defer s.endTurn(ctx, c.Tenant, turnID)
	var history []conv.Message
	if existing {
		if history, err = s.opt.AI.Chats.Messages(ctx, c.Tenant, actor, c.ID); err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "the conversation could not be read")
			return
		}
	} else if err := s.opt.AI.Chats.Create(ctx, c); err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the conversation could not be created")
		return
	}
	r = r.WithContext(context.WithValue(ctx, httpx.ViaKey{}, "via=assistant conv="+c.ID))
	s.streamChat(w, r, agent.Turn{
		Provider: prov,
		Registry: mcp.NewCore(s.mcp.Backend(r, actor, c.Tenant), mcp.ServerVersion()),
		Scope:    agent.Scope{Tenant: c.Tenant, Repo: c.Context.Repo},
		Decision: d, Price: s.opt.AI.Operator.Prices[d.Model], Effort: s.opt.AI.Operator.Default.Effort,
		Sink:   &chatSink{s: s, actor: actor, tenant: c.Tenant, owner: actor, convID: c.ID},
		Tenant: c.Tenant, User: actor, Context: c.Context, History: history, Message: msg, Now: s.now,
	}, c, turnID)
}

func (s *Handlers) endTurn(ctx context.Context, tenant, turnID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), core.StateTimeout)
	defer cancel()
	_ = s.opt.AI.Chats.EndTurn(ctx, tenant, turnID)
}

func (s *Handlers) chatTarget(w http.ResponseWriter, r *http.Request, body chatRequest, tenants []string, actor, msg string) (conv.Conversation, bool, bool) {
	if body.ConversationID != "" {
		c, found := s.findChat(r.Context(), tenants, actor, body.ConversationID)
		if !found {
			httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		}
		return c, true, found
	}
	if !validChatContext(body.Context) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "context.repo is required and must be owner/name")
		return conv.Conversation{}, false, false
	}
	owner, _, _ := strings.Cut(body.Context.Repo, "/")
	tenant := strings.ToLower(owner)
	if !slices.Contains(tenants, tenant) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return conv.Conversation{}, false, false
	}
	now := s.now().UTC()
	return conv.Conversation{
		ID: conv.NewID(), Tenant: tenant, Owner: actor, Title: conv.Title(msg), CreatedAt: now, UpdatedAt: now,
		Context: conv.Context{Repo: body.Context.Repo, RunID: body.Context.RunID, Attempt: body.Context.Attempt, Job: body.Context.Job, PR: body.Context.PR},
	}, false, true
}

func (s *Handlers) chatDenied(w http.ResponseWriter, r *http.Request, actor string, c conv.Conversation, d policy.Decision) {
	ctx := r.Context()
	switch d.Code {
	case policy.CodeBudgetUser, policy.CodeBudgetTenant:
		s.G.Audit(ctx, actor, "ai.budget", c.Tenant, "code="+string(d.Code))
		sse := httpx.NewSSE(w)
		_ = sse.Send("error", 0, map[string]string{"code": agent.CodeBudget})
	case policy.CodeMeter:
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "the assistant is unavailable")
	default:
		s.G.Audit(ctx, actor, "ai.denied", c.Tenant, "code="+string(d.Code))
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	}
}

func (s *Handlers) streamChat(w http.ResponseWriter, r *http.Request, turn agent.Turn, c conv.Conversation, turnID string) {
	rctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	events := make(chan agent.Event)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(events)
		for ev := range agent.Run(rctx, turn) {
			select {
			case events <- ev:
			case <-rctx.Done():
				return
			}
		}
	}()
	defer func() { cancel(); <-done }()
	sse := httpx.NewSSE(w)
	if sse.Send("start", 0, map[string]string{"schema": ChatSchema, "conversation_id": c.ID, "turn_id": turnID, "model": turn.Decision.Model}) != nil {
		return
	}
	inputs := map[string]json.RawMessage{}
	ping := time.NewTicker(s.opt.PingEvery)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if sse.Comment("ping") != nil {
				return
			}
		case ev, open := <-events:
			if !open {
				return
			}
			if ev.Kind == agent.KindToolCall {
				inputs[ev.CallID] = ev.Input
			}
			name, data := s.chatEvent(ev, c, inputs[ev.CallID])
			if sse.Send(name, int64(ev.Seq), data) != nil {
				return
			}
		}
	}
}

func (s *Handlers) chatEvent(ev agent.Event, c conv.Conversation, input json.RawMessage) (string, any) {
	switch ev.Kind {
	case agent.KindDelta:
		return "delta", map[string]string{"delta": ev.Text}
	case agent.KindToolCall:
		return "tool_call", map[string]any{"call_id": ev.CallID, "tool": ev.Tool, "input": ev.Input}
	case agent.KindToolResult:
		return "tool_result", ChatResult(ev, input)
	case agent.KindUsage:
		return "usage", UsageView(ev.Usage)
	case agent.KindDone:
		return "done", map[string]any{"stop_reason": ev.Stop, "conversation_id": c.ID, "usage": UsageView(ev.Usage)}
	}
	if ev.Cause != nil {
		s.log.Warn("assistant turn failed", "code", ev.ErrCode, "err", ev.Cause.Error())
	}
	return "error", map[string]string{"code": ev.ErrCode}
}

// UsageView renders a turn usage as the wire counters.
func UsageView(u agent.TurnUsage) map[string]int64 {
	return map[string]int64{"input": int64(u.Input), "output": int64(u.Output), "cache_read": int64(u.CacheRead), "cost_micro_usd": u.CostMicroUSD}
}

// ChatResult shapes a tool event into an inline result, or a reference when it is too large.
func ChatResult(ev agent.Event, input json.RawMessage) ChatToolResult {
	out := ChatToolResult{CallID: ev.CallID, Tool: ev.Tool, Kind: ev.UIKind}
	switch {
	case ev.ErrCode != "":
		out.Error = ev.ErrCode
	case len(ev.Output) <= ChatInlineMax && json.Valid([]byte(ev.Output)):
		out.Data = json.RawMessage(ev.Output)
	case RefFor(ev.Tool, input) != nil:
		out.Ref = RefFor(ev.Tool, input)
	default:
		out.Omitted = true
	}
	return out
}

// RefFor maps a tool call to the dashboard link that reproduces it.
func RefFor(tool string, input json.RawMessage) *ChatRef {
	var in map[string]any
	if json.Unmarshal(input, &in) != nil {
		return nil
	}
	pick := func(keys ...string) map[string]string {
		q := map[string]string{}
		for _, k := range keys {
			switch v := in[k].(type) {
			case string:
				if v != "" {
					q[k] = v
				}
			case float64:
				if k == "limit" {
					v = min(max(v, 1), refRows)
				}
				q[k] = strconv.FormatInt(int64(v), 10)
			}
		}
		return q
	}
	switch tool {
	case "list_runs":
		return &ChatRef{Path: "/api/runs", Query: pick("repo", "branch", "workflow", "limit")}
	case "get_trend":
		return &ChatRef{Path: "/api/trends", Query: pick("repo", "workflow", "limit", "since", "until")}
	case "get_insights":
		return &ChatRef{Path: "/api/findings", Query: pick("repo", "since", "until")}
	case "get_cost":
		return &ChatRef{Path: "/api/cost", Query: pick("repo", "since", "until")}
	case "get_tuning":
		return &ChatRef{Path: "/api/tuning", Query: pick("repo", "since", "until")}
	case "get_delivery":
		return &ChatRef{Path: "/api/delivery", Query: pick("repo", "deploy", "since", "until")}
	case "search_logs":
		q := pick("query", "limit", "since", "until")
		if repo, _ := in["repo"].(string); repo != "" {
			q["query"] += ` repo:"` + repo + `"`
		}
		return &ChatRef{Path: "/api/logs", Query: q}
	case "get_pr":
		return &ChatRef{Path: "/api/pr", Query: pick("repo", "number")}
	}
	paths := map[string]string{"get_run": "/api/run", "get_diagnosis": "/api/run/diagnosis", "analyze_run": "/api/run/analysis", "get_findings": "/api/run/analysis"}
	path, known := paths[tool]
	raw, _ := in["url"].(string)
	repo, id, attempt, err := github.ParseRunURL(raw)
	if !known || err != nil {
		return nil
	}
	q := url.Values{"repo": {repo}, "id": {strconv.FormatInt(id, 10)}}
	if attempt > 0 {
		q.Set("attempt", strconv.Itoa(attempt))
	}
	flat := map[string]string{}
	for k := range q {
		flat[k] = q.Get(k)
	}
	return &ChatRef{Path: path, Query: flat}
}

func (s *Handlers) handleChatList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok {
		return
	}
	actor := auth.ActorOf(user)
	out := []conv.Conversation{}
	for _, t := range s.assistantTenants(r.Context(), user) {
		list, err := s.opt.AI.Chats.List(r.Context(), t, actor, chatListMax)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "the conversations could not be listed")
			return
		}
		out = append(out, list...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if len(out) > chatListMax {
		out = out[:chatListMax]
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversations": out})
}

func (s *Handlers) handleChatGet(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok {
		return
	}
	actor := auth.ActorOf(user)
	c, found := s.findChat(r.Context(), s.assistantTenants(r.Context(), user), actor, r.PathValue("id"))
	if !found {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	msgs, err := s.opt.AI.Chats.Messages(r.Context(), c.Tenant, actor, c.ID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	view := chatConversationView{Conversation: c, Messages: make([]chatMessageView, 0, len(msgs))}
	for _, m := range msgs {
		view.Messages = append(view.Messages, chatMessageView{Seq: m.Seq, Role: string(m.Role), Parts: m.Parts, Model: m.Model, CreatedAt: m.CreatedAt})
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

func (s *Handlers) handleChatDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok {
		return
	}
	if !s.sessions.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	actor := auth.ActorOf(user)
	ctx, done := httpx.Finish(r.Context())
	defer done()
	c, found := s.findChat(ctx, s.assistantTenants(ctx, user), actor, r.PathValue("id"))
	if !found {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	if !s.G.Required(w, r, ctx, actor, "ai.conversation.delete", c.ID, "tenant="+c.Tenant) {
		return
	}
	if _, err := s.opt.AI.Chats.Delete(ctx, c.Tenant, actor, c.ID); err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the conversation could not be deleted")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Handlers) sweepAssistant(ctx context.Context) {
	run := func() {
		for _, t := range s.G.AuditTenants() {
			if t == rbac.SystemTenant {
				continue
			}
			set, err := s.opt.AI.Store.Get(ctx, t)
			if err != nil {
				continue
			}
			days := set.Setting.Normalized().RetentionDays
			swept, err := s.opt.AI.Chats.Sweep(ctx, t, s.now().AddDate(0, 0, -days))
			if err != nil {
				s.log.Warn("assistant retention sweep failed", "tenant", t, "err", err.Error())
				continue
			}
			if swept.Conversations+swept.Messages > 0 {
				s.log.Info("assistant retention sweep", "tenant", t, "conversations", swept.Conversations, "messages", swept.Messages)
			}
		}
	}
	run()
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			run()
		}
	}
}

// StartAssistantSweeper runs the conversation retention sweep until ctx ends; it does nothing while the assistant is off.
func (s *Handlers) StartAssistantSweeper(ctx context.Context) {
	if s.opt.AI.Assistant() {
		go s.sweepAssistant(ctx)
	}
}
