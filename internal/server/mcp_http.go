package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const (
	mcpPath          = "/mcp"
	mcpSessionHeader = "Mcp-Session-Id"
	mcpVersionHeader = "MCP-Protocol-Version"
	maxMCPRequest    = 1 << 20
	maxMCPBatch      = 16
	maxMCPSessions   = 256
	mcpSessionIdle   = time.Hour
)

var errMCPNotFound = errors.New("not found")

type mcpSessions struct {
	now   func() time.Time
	store state.MCPSessions
	log   *slog.Logger
}

func newMCPSessions(store state.MCPSessions, now func() time.Time, log *slog.Logger) *mcpSessions {
	if store == nil {
		store = state.NewMemoryMCP()
	}
	return &mcpSessions{now: now, store: store, log: log}
}

func (g *mcpSessions) ctx(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(parent), core.StateTimeout)
}

func (g *mcpSessions) open(parent context.Context, owner, client, version, protocol string) (string, bool) {
	ctx, cancel := g.ctx(parent)
	defer cancel()
	now := g.now()
	id := httpx.RandomToken(24)
	ok, err := g.store.Open(ctx, state.MCPSession{ID: id, Owner: owner, Client: client, Version: version, Protocol: protocol, ConnectedAt: now.UTC(), Seen: now}, maxMCPSessions, mcpSessionIdle)
	if err != nil {
		g.log.Warn("mcp session not stored", "err", err.Error())
		return "", false
	}
	return id, ok
}

func (g *mcpSessions) touch(parent context.Context, id, owner string, tools []string) (mcp.Session, bool) {
	ctx, cancel := g.ctx(parent)
	defer cancel()
	s, ok, err := g.store.Touch(ctx, id, owner, tools, g.now(), mcpSessionIdle)
	if err != nil {
		g.log.Warn("mcp session not read", "err", err.Error())
		return mcp.Session{}, false
	}
	return snapshot(s, false), ok
}

func (g *mcpSessions) close(parent context.Context, id, owner string) (mcp.Session, bool) {
	ctx, cancel := g.ctx(parent)
	defer cancel()
	s, ok, err := g.store.Close(ctx, id, owner)
	if err != nil {
		g.log.Warn("mcp session not closed", "err", err.Error())
		return mcp.Session{}, false
	}
	return snapshot(s, true), ok
}

func snapshot(s state.MCPSession, closed bool) mcp.Session {
	sum := sha256.Sum256([]byte(s.ID))
	return mcp.Session{
		ID: "http-" + hex.EncodeToString(sum[:6]), ClientName: s.Client, ClientVersion: s.Version, Protocol: s.Protocol,
		Transport: "http", ConnectedAt: s.ConnectedAt, LastCallAt: s.LastCallAt, LastTool: s.LastTool, Calls: s.Calls, Closed: closed,
	}
}

func (s *Server) mountMCP(mux httpx.Router) {
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		mux.HandleFunc(method+" "+mcpPath, s.handleMCP)
	}
}

type mcpBackend struct {
	s     *Server
	r     *http.Request
	actor string

	tenant string
}

func (b *mcpBackend) allow(repo string, actions ...Action) error {
	if !httpx.ValidRepo(repo) {
		return errors.New("repo must look like owner/name")
	}
	ok := b.s.repos.Allows(repo)
	if b.s.opt.Auth != nil {
		code, _ := b.s.check(b.r, repo, actions...)
		ok = code == 0
	}
	verdict := "allow"
	if !ok {
		verdict = "deny"
	}
	b.s.audit(b.r.Context(), b.actor, "mcp.read", repo, verdict)
	if !ok {
		return errMCPNotFound
	}
	return nil
}

func (b *mcpBackend) ListRuns(_ context.Context, repo string, opt model.ListOptions) ([]model.RunSummary, error) {
	if err := b.allow(repo, ActionReadRuns); err != nil {
		return nil, err
	}
	out := make([]model.RunSummary, 0, opt.Limit)
	for _, rs := range b.s.deps.Hub.Runs(repo) {
		if opt.Workflow != "" && !strings.EqualFold(rs.Workflow, opt.Workflow) {
			continue
		}
		if opt.Branch != "" && rs.Branch != opt.Branch {
			continue
		}
		out = append(out, rs)
		if opt.Limit > 0 && len(out) == opt.Limit {
			break
		}
	}
	return out, nil
}

func (b *mcpBackend) RunView(ctx context.Context, runURL string) (model.RunView, error) {
	repo, id, attempt, err := github.ParseRunURL(runURL)
	if err != nil {
		return model.RunView{}, errors.New("not a GitHub Actions run URL")
	}
	if err := b.allow(repo, ActionReadRuns); err != nil {
		return model.RunView{}, err
	}
	v, err := b.s.deps.Hub.View(ctx, repo, id, attempt)
	if err != nil {
		b.s.log.Warn("mcp view failed", "repo", repo, "run", id, "err", err.Error())
		return model.RunView{}, errors.New("run unavailable")
	}
	if b.s.opt.Auth != nil {
		if code, _ := b.s.check(b.r, repo, ActionReadAnalysis); code != 0 {
			v.Analysis = model.Analysis{}
		}
	}
	return v, nil
}

type mcpObserver struct {
	s       *Server
	ctx     context.Context
	actor   string
	name    string
	version string
	proto   string
	inited  bool
	tools   []string
}

func (o *mcpObserver) Initialized(name, version, protocol string) {
	o.name, o.version, o.proto, o.inited = cleanField(name), cleanField(version), cleanField(protocol), true
}

func (o *mcpObserver) Called(tool string) {
	o.tools = append(o.tools, tool)
	o.s.audit(o.ctx, o.actor, "mcp.tool_call", tool, "")
}

func (s *Server) mcpActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.opt.Auth == nil {
		if !s.ingestTokenOK(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="mitoshi"`)
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "token required")
			return "", false
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
				return "", false
			}
		}
		if s.opt.LocalUser != "" {
			return s.opt.LocalUser, true
		}
		return "local", true
	}
	sess, ok := s.liveSession(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="mitoshi"`)
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return "", false
	}
	if !sess.Linked() {
		httpx.WriteProblem(w, r, http.StatusForbidden, msgLinkRequired)
		return "", false
	}
	if r.Header.Get("Origin") != "" && !s.csrfOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return "", false
	}
	return auth.ActorOf(s.userOf(sess)), true
}

func wantsSSE(accept string) bool {
	sse, plain := false, false
	for _, part := range strings.Split(accept, ",") {
		mt, _, _ := mime.ParseMediaType(strings.TrimSpace(part))
		switch mt {
		case "text/event-stream":
			sse = true
		case "application/json", "*/*", "application/*":
			plain = true
		}
	}
	return sse && !plain
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.Allow(httpx.ClientIP(r, s.opt.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	actor, ok := s.mcpActor(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPost:
		s.mcpPost(w, r, actor)
	case http.MethodDelete:
		s.mcpDelete(w, r, actor)
	default:
		w.Header().Set("Allow", "POST, DELETE")
		httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) mcpDelete(w http.ResponseWriter, r *http.Request, actor string) {
	snap, ok := s.mcpSessions.close(r.Context(), r.Header.Get(mcpSessionHeader), actor)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "unknown session")
		return
	}
	s.mcpClients.put(snap)
	w.WriteHeader(http.StatusNoContent)
}

func supportedMCPVersion(v string) bool {
	for _, k := range mcp.SupportedVersions {
		if k == v {
			return true
		}
	}
	return false
}

func (s *Server) mcpPost(w http.ResponseWriter, r *http.Request, actor string) {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		httpx.WriteProblem(w, r, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}
	if v := r.Header.Get(mcpVersionHeader); v != "" && !supportedMCPVersion(v) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "unsupported protocol version")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMCPRequest))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "body too large")
			return
		}
		httpx.WriteProblem(w, r, http.StatusBadRequest, "unreadable body")
		return
	}
	msgs, batch, ok := splitMCP(body)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid json-rpc body")
		return
	}
	sid := r.Header.Get(mcpSessionHeader)
	if sid != "" && !hasInitialize(msgs) {
		if _, known := s.mcpSessions.touch(r.Context(), sid, actor, nil); !known {
			httpx.WriteProblem(w, r, http.StatusNotFound, "unknown session")
			return
		}
	}
	obs := &mcpObserver{s: s, ctx: r.Context(), actor: actor}
	core := mcp.NewCore(&mcpBackend{s: s, r: r, actor: actor}, mcp.ServerVersion())
	var replies [][]byte
	for _, m := range msgs {
		if out := core.Handle(r.Context(), m, obs); out != nil {
			replies = append(replies, out)
		}
	}
	if obs.inited {
		id, opened := s.mcpSessions.open(r.Context(), actor, obs.name, obs.version, mcp.Negotiate(obs.proto))
		if !opened {
			httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "too many sessions")
			return
		}
		sid = id
		w.Header().Set(mcpSessionHeader, id)
	}
	if sid != "" {
		if snap, known := s.mcpSessions.touch(r.Context(), sid, actor, obs.tools); known {
			s.mcpClients.put(snap)
		}
	}
	if len(replies) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	payload := replies[0]
	if batch {
		payload = append(append([]byte{'['}, bytes.Join(replies, []byte{','})...), ']')
	}
	if wantsSSE(r.Header.Get("Accept")) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", payload)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func splitMCP(body []byte) (msgs [][]byte, batch, ok bool) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, false, false
	}
	if trimmed[0] != '[' {
		return [][]byte{trimmed}, false, true
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(trimmed, &raw); err != nil || len(raw) == 0 || len(raw) > maxMCPBatch {
		return nil, true, false
	}
	for _, m := range raw {
		msgs = append(msgs, m)
	}
	return msgs, true, true
}

func hasInitialize(msgs [][]byte) bool {
	for _, m := range msgs {
		var h struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(m, &h) == nil && h.Method == "initialize" {
			return true
		}
	}
	return false
}

type mcpHTTPView struct {
	URL             string   `json:"url"`
	Auth            string   `json:"auth"`
	SessionHeader   string   `json:"session_header"`
	ProtocolVersion []string `json:"protocol_versions"`
	Team            bool     `json:"-"`
}

func (s *Server) mcpHTTPView(r *http.Request) *mcpHTTPView {
	base, auth := "http://"+r.Host, "bearer"
	if s.opt.Auth != nil {
		if u, err := url.Parse(s.opt.Auth.PublicURL); err == nil && u.Host != "" {
			base = u.Scheme + "://" + u.Host
		}
	}
	return &mcpHTTPView{URL: base + mcpPath, Auth: auth, SessionHeader: mcpSessionHeader, ProtocolVersion: mcp.SupportedVersions, Team: s.opt.Auth != nil}
}

func mcpHTTPSnippets(v *mcpHTTPView) []snippetView {
	base := strings.TrimSuffix(v.URL, mcpPath)
	cc := "claude mcp add --transport http mitoshi " + v.URL
	cursor := "{\n  \"mcpServers\": {\n    \"mitoshi\": {\n      \"url\": \"" + v.URL + "\""
	vscode := "{\n  \"servers\": {\n    \"mitoshi\": {\n      \"type\": \"http\",\n      \"url\": \"" + v.URL + "\""
	tokenCmd := "mitoshi token"
	where := "Export MITOSHI_TOKEN=$(mitoshi token)"
	if v.Team {
		tokenCmd = "mitoshi token --server " + base
		where = "Run mitoshi login --server " + base + ", then export MITOSHI_TOKEN=$(" + tokenCmd + ")"
	}
	cc += " --header \"Authorization: Bearer $(" + tokenCmd + ")\""
	hdr := ",\n      \"headers\": { \"Authorization\": \"Bearer ${env:MITOSHI_TOKEN}\" }"
	cursor += hdr
	vscode += hdr
	cursor += "\n    }\n  }\n}"
	vscode += "\n    }\n  }\n}"
	return []snippetView{
		{ID: "claude-code-http", Label: "Claude Code (HTTP)", Language: "bash", Where: "Run once in a terminal. Add --scope project to write .mcp.json, or --scope user for all projects", Text: cc},
		{ID: "cursor-http", Label: "Cursor (HTTP)", Language: "json", Where: ".cursor/mcp.json. " + where, Text: cursor},
		{ID: "vscode-http", Label: "VS Code (HTTP)", Language: "json", Where: ".vscode/mcp.json. " + where, Text: vscode},
	}
}
