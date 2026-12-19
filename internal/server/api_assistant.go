package server

import (
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/mcp"
)

const (
	chatSchema     = "mitoshi.chat/1"
	maxChatBody    = 32 << 10
	maxChatMessage = 8000
	chatInlineMax  = 16 << 10
	chatListMax    = 100
	turnLeaseSlack = 30 * time.Second
	sweepEvery     = time.Hour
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

type chatRef struct {
	Path  string            `json:"path"`
	Query map[string]string `json:"query"`
}

type chatToolResult struct {
	CallID  string          `json:"call_id"`
	Tool    string          `json:"tool"`
	Kind    string          `json:"kind,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Ref     *chatRef        `json:"ref,omitempty"`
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

type featuresView struct {
	config.Features
	AI bool `json:"ai,omitempty"`
}

func (s *Server) mountAssistant(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/assistant/chat", s.handleChat)
	mux.HandleFunc("GET /api/assistant/conversations", s.handleChatList)
	mux.HandleFunc("GET /api/assistant/conversations/{id}", s.handleChatGet)
	mux.HandleFunc("DELETE /api/assistant/conversations/{id}", s.handleChatDelete)
}

func (s *Server) assistantOn() bool {
	return s.opt.Auth != nil && s.opt.Policy != nil && s.opt.AI.assistant()
}

func (s *Server) chatAllow(actor string) bool {
	s.chatOnce.Do(func() {
		rpm := float64(s.opt.AI.Operator.Limits.RequestsPerMinute)
		if rpm <= 0 {
			rpm = 20
		}
		s.chatLimit = newLimiter(rpm/60, rpm, s.now)
	})
	return s.chatLimit.allow(actor)
}

func (s *Server) assistantSession(w http.ResponseWriter, r *http.Request) (User, bool) {
	if !s.assistantOn() {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return User{}, false
	}
	sess, ok := s.liveSession(r)
	switch {
	case !ok:
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return User{}, false
	case !sess.linked:
		writeProblem(w, r, http.StatusForbidden, msgLinkRequired)
		return User{}, false
	}
	return s.userOf(sess), true
}

func (s *Server) assistantTenants(u User) []string {
	var out []string
	for _, t := range s.auditTenants() {
		if t != systemTenant && s.opt.Policy.Decide(subjectOf(u), Resource{Owner: t, Complete: true}, ActionUseAI).Allow {
			out = append(out, t)
		}
	}
	return out
}

func (s *Server) findChat(ctx context.Context, tenants []string, owner, id string) (conv.Conversation, bool) {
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
	return c != nil && validRepo(c.Repo) && c.RunID >= 0 && c.Attempt >= 0 && c.Attempt <= 1000 && c.Job >= 0 && c.PR >= 0 && c.PR <= 10_000_000
}

type sseWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func newSSE(w http.ResponseWriter) *sseWriter {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	return &sseWriter{w: w, rc: rc}
}

func (e *sseWriter) send(event string, id int, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if id > 0 {
		if _, err := fmt.Fprintf(e.w, "id: %d\n", id); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(e.w, "event: %s\ndata: %s\n\n", event, b); err != nil {
		return err
	}
	return e.rc.Flush()
}

func (e *sseWriter) ping() error {
	if _, err := fmt.Fprint(e.w, ": ping\n\n"); err != nil {
		return err
	}
	return e.rc.Flush()
}

type chatSink struct {
	s      *Server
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
	k.s.audit(ctx, k.actor, "mcp.tool_call", tool, "")
}

func (k *chatSink) Audit(ctx context.Context, action, detail string) {
	k.s.audit(ctx, k.actor, action, k.convID, detail)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok || !s.mutationAllowed(w, r) {
		return
	}
	actor := actorOf(user)
	if !s.chatAllow(actor) {
		w.Header().Set("Retry-After", "3")
		writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	var body chatRequest
	if !decodeJSON(w, r, maxChatBody, true, &body, "the body is not a valid chat request") {
		return
	}
	msg := strings.TrimSpace(body.Message)
	if msg == "" || len(msg) > maxChatMessage || !utf8.ValidString(msg) {
		writeProblem(w, r, http.StatusBadRequest, "message must be 1 to 8000 characters of text")
		return
	}
	ctx := r.Context()
	tenants := s.assistantTenants(user)
	c, existing, ok := s.chatTarget(w, r, body, tenants, actor, msg)
	if !ok {
		return
	}
	if code, _ := s.check(r, c.Context.Repo, ActionReadRuns, ActionUseAI); code != 0 {
		if code == http.StatusUnauthorized {
			writeProblem(w, r, code, "login required")
		} else {
			writeProblem(w, r, http.StatusNotFound, "not found")
		}
		return
	}
	setting, err := s.opt.AI.Store.Get(ctx, c.Tenant)
	if err != nil {
		writeProblem(w, r, http.StatusInternalServerError, "the assistant is unavailable")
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
		writeProblem(w, r, http.StatusServiceUnavailable, "the assistant is unavailable")
		return
	}
	lease := time.Duration(d.Limits.TurnSeconds)*time.Second + turnLeaseSlack
	turnID, granted, err := s.opt.AI.Chats.BeginTurn(ctx, s.now(), c.Tenant, actor, d.Limits.ActiveTurns, lease)
	switch {
	case err != nil:
		writeProblem(w, r, http.StatusInternalServerError, "the assistant is unavailable")
		return
	case !granted:
		w.Header().Set("Retry-After", "5")
		writeProblem(w, r, http.StatusTooManyRequests, "too many active turns")
		return
	}
	defer func() { _ = s.opt.AI.Chats.EndTurn(context.WithoutCancel(ctx), c.Tenant, turnID) }()
	var history []conv.Message
	if existing {
		if history, err = s.opt.AI.Chats.Messages(ctx, c.Tenant, actor, c.ID); err != nil {
			writeProblem(w, r, http.StatusInternalServerError, "the conversation could not be read")
			return
		}
	} else if err := s.opt.AI.Chats.Create(ctx, c); err != nil {
		writeProblem(w, r, http.StatusInternalServerError, "the conversation could not be created")
		return
	}
	r = r.WithContext(context.WithValue(ctx, viaKey{}, "via=assistant conv="+c.ID))
	s.streamChat(w, r, agent.Turn{
		Provider: prov,
		Registry: mcp.NewCore(&mcpBackend{s: s, r: r, actor: actor, tenant: c.Tenant}, mcp.ServerVersion()),
		Scope:    agent.Scope{Tenant: c.Tenant, Repo: c.Context.Repo},
		Decision: d, Price: s.opt.AI.Operator.Prices[d.Model], Effort: s.opt.AI.Operator.Default.Effort,
		Sink:   &chatSink{s: s, actor: actor, tenant: c.Tenant, owner: actor, convID: c.ID},
		Tenant: c.Tenant, User: actor, Context: c.Context, History: history, Message: msg, Now: s.now,
	}, c, turnID)
}

func (s *Server) chatTarget(w http.ResponseWriter, r *http.Request, body chatRequest, tenants []string, actor, msg string) (conv.Conversation, bool, bool) {
	if body.ConversationID != "" {
		c, found := s.findChat(r.Context(), tenants, actor, body.ConversationID)
		if !found {
			writeProblem(w, r, http.StatusNotFound, "not found")
		}
		return c, true, found
	}
	if !validChatContext(body.Context) {
		writeProblem(w, r, http.StatusBadRequest, "context.repo is required and must be owner/name")
		return conv.Conversation{}, false, false
	}
	owner, _, _ := strings.Cut(body.Context.Repo, "/")
	tenant := strings.ToLower(owner)
	if !slices.Contains(tenants, tenant) {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return conv.Conversation{}, false, false
	}
	now := s.now().UTC()
	return conv.Conversation{
		ID: conv.NewID(), Tenant: tenant, Owner: actor, Title: conv.Title(msg), CreatedAt: now, UpdatedAt: now,
		Context: conv.Context{Repo: body.Context.Repo, RunID: body.Context.RunID, Attempt: body.Context.Attempt, Job: body.Context.Job, PR: body.Context.PR},
	}, false, true
}

func (s *Server) chatDenied(w http.ResponseWriter, r *http.Request, actor string, c conv.Conversation, d policy.Decision) {
	ctx := r.Context()
	switch d.Code {
	case policy.CodeBudgetUser, policy.CodeBudgetTenant:
		s.audit(ctx, actor, "ai.budget", c.Tenant, "code="+string(d.Code))
		sse := newSSE(w)
		_ = sse.send("error", 0, map[string]string{"code": agent.CodeBudget})
	case policy.CodeMeter:
		writeProblem(w, r, http.StatusServiceUnavailable, "the assistant is unavailable")
	default:
		s.audit(ctx, actor, "ai.denied", c.Tenant, "code="+string(d.Code))
		writeProblem(w, r, http.StatusNotFound, "not found")
	}
}

func (s *Server) streamChat(w http.ResponseWriter, r *http.Request, turn agent.Turn, c conv.Conversation, turnID string) {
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
	sse := newSSE(w)
	if sse.send("start", 0, map[string]string{"schema": chatSchema, "conversation_id": c.ID, "turn_id": turnID, "model": turn.Decision.Model}) != nil {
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
			if sse.ping() != nil {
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
			if sse.send(name, ev.Seq, data) != nil {
				return
			}
		}
	}
}

func (s *Server) chatEvent(ev agent.Event, c conv.Conversation, input json.RawMessage) (string, any) {
	switch ev.Kind {
	case agent.KindDelta:
		return "delta", map[string]string{"delta": ev.Text}
	case agent.KindToolCall:
		return "tool_call", map[string]any{"call_id": ev.CallID, "tool": ev.Tool, "input": ev.Input}
	case agent.KindToolResult:
		return "tool_result", chatResult(ev, input)
	case agent.KindUsage:
		return "usage", usageView(ev.Usage)
	case agent.KindDone:
		return "done", map[string]any{"stop_reason": ev.Stop, "conversation_id": c.ID, "usage": usageView(ev.Usage)}
	}
	if ev.Cause != nil {
		s.log.Warn("assistant turn failed", "code", ev.ErrCode, "err", ev.Cause.Error())
	}
	return "error", map[string]string{"code": ev.ErrCode}
}

func usageView(u agent.TurnUsage) map[string]int64 {
	return map[string]int64{"input": int64(u.Input), "output": int64(u.Output), "cache_read": int64(u.CacheRead), "cost_micro_usd": u.CostMicroUSD}
}

func chatResult(ev agent.Event, input json.RawMessage) chatToolResult {
	out := chatToolResult{CallID: ev.CallID, Tool: ev.Tool, Kind: ev.UIKind}
	switch {
	case ev.ErrCode != "":
		out.Error = ev.ErrCode
	case len(ev.Output) <= chatInlineMax && json.Valid([]byte(ev.Output)):
		out.Data = json.RawMessage(ev.Output)
	case refFor(ev.Tool, input) != nil:
		out.Ref = refFor(ev.Tool, input)
	default:
		out.Omitted = true
	}
	return out
}

func refFor(tool string, input json.RawMessage) *chatRef {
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
				q[k] = strconv.FormatInt(int64(v), 10)
			}
		}
		return q
	}
	switch tool {
	case "list_runs":
		return &chatRef{Path: "/api/runs", Query: pick("repo", "branch", "workflow", "limit")}
	case "get_trend":
		return &chatRef{Path: "/api/trends", Query: pick("repo", "workflow", "limit", "since", "until")}
	case "get_insights":
		return &chatRef{Path: "/api/findings", Query: pick("repo", "since", "until")}
	case "search_logs":
		return &chatRef{Path: "/api/logs", Query: pick("query", "repo", "limit", "since", "until")}
	case "get_pr":
		return &chatRef{Path: "/api/pr", Query: pick("repo", "number")}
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
	return &chatRef{Path: path, Query: flat}
}

func (s *Server) handleChatList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok {
		return
	}
	actor := actorOf(user)
	out := []conv.Conversation{}
	for _, t := range s.assistantTenants(user) {
		list, err := s.opt.AI.Chats.List(r.Context(), t, actor, chatListMax)
		if err != nil {
			writeProblem(w, r, http.StatusInternalServerError, "the conversations could not be listed")
			return
		}
		out = append(out, list...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if len(out) > chatListMax {
		out = out[:chatListMax]
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": out})
}

func (s *Server) handleChatGet(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok {
		return
	}
	actor := actorOf(user)
	c, found := s.findChat(r.Context(), s.assistantTenants(user), actor, r.PathValue("id"))
	if !found {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	msgs, err := s.opt.AI.Chats.Messages(r.Context(), c.Tenant, actor, c.ID)
	if err != nil {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	view := chatConversationView{Conversation: c, Messages: make([]chatMessageView, 0, len(msgs))}
	for _, m := range msgs {
		view.Messages = append(view.Messages, chatMessageView{Seq: m.Seq, Role: string(m.Role), Parts: m.Parts, Model: m.Model, CreatedAt: m.CreatedAt})
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleChatDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.assistantSession(w, r)
	if !ok {
		return
	}
	if !s.csrfOK(r) {
		writeProblem(w, r, http.StatusForbidden, "origin not allowed")
		return
	}
	actor := actorOf(user)
	ctx := context.WithoutCancel(r.Context())
	c, found := s.findChat(ctx, s.assistantTenants(user), actor, r.PathValue("id"))
	if !found {
		writeProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	if !s.auditRequired(w, r, ctx, actor, "ai.conversation.delete", c.ID, "tenant="+c.Tenant) {
		return
	}
	if _, err := s.opt.AI.Chats.Delete(ctx, c.Tenant, actor, c.ID); err != nil {
		writeProblem(w, r, http.StatusInternalServerError, "the conversation could not be deleted")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) sweepAssistant(ctx context.Context) {
	run := func() {
		for _, t := range s.auditTenants() {
			if t == systemTenant {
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
func (s *Server) StartAssistantSweeper(ctx context.Context) {
	if s.opt.AI.assistant() {
		go s.sweepAssistant(ctx)
	}
}
