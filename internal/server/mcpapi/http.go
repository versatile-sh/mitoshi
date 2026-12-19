package mcpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	mcpPath          = "/mcp"
	mcpSessionHeader = "Mcp-Session-Id"
	mcpVersionHeader = "MCP-Protocol-Version"
	// MaxRequest caps an MCP request body in bytes.
	MaxRequest     = 1 << 20
	maxMCPBatch    = 16
	maxMCPSessions = 256
	mcpSessionIdle = time.Hour
)

var errMCPNotFound = errors.New("not found")

// Mount registers the MCP HTTP endpoint on every method it serves.
func (s *Handlers) Mount(mux httpx.Router) {
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		mux.HandleFunc(method+" "+mcpPath, s.handleMCP)
	}
}

type mcpBackend struct {
	s     *Handlers
	r     *http.Request
	actor string

	tenant string
}

func (b *mcpBackend) allow(repo string, actions ...rbac.Action) error {
	if !httpx.ValidRepo(repo) {
		return errors.New("repo must look like owner/name")
	}
	ok := b.s.repos.Allows(repo)
	if b.s.opt.Auth != nil {
		code, _ := b.s.G.Check(b.r, repo, actions...)
		ok = code == 0
	}
	verdict := "allow"
	if !ok {
		verdict = "deny"
	}
	b.s.G.Audit(b.r.Context(), b.actor, "mcp.read", repo, verdict)
	if !ok {
		return errMCPNotFound
	}
	return nil
}

func (b *mcpBackend) ListRuns(_ context.Context, repo string, opt model.ListOptions) ([]model.RunSummary, error) {
	if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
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
	if err := b.allow(repo, rbac.ActionReadRuns); err != nil {
		return model.RunView{}, err
	}
	v, err := b.s.deps.Hub.View(ctx, repo, id, attempt)
	if err != nil {
		b.s.log.Warn("mcp view failed", "repo", repo, "run", id, "err", err.Error())
		return model.RunView{}, errors.New("run unavailable")
	}
	if b.s.opt.Auth != nil {
		if code, _ := b.s.G.Check(b.r, repo, rbac.ActionReadAnalysis); code != 0 {
			v.Analysis = model.Analysis{}
		}
	}
	return v, nil
}

type mcpObserver struct {
	s       *Handlers
	ctx     context.Context
	actor   string
	name    string
	version string
	proto   string
	inited  bool
	tools   []string
}

func (o *mcpObserver) Initialized(name, version, protocol string) {
	o.name, o.version, o.proto, o.inited = CleanField(name), CleanField(version), CleanField(protocol), true
}

func (o *mcpObserver) Called(tool string) {
	o.tools = append(o.tools, tool)
	o.s.G.Audit(o.ctx, o.actor, "mcp.tool_call", tool, "")
}

func (s *Handlers) mcpActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.opt.Auth == nil {
		if !s.G.IngestTokenOK(r) {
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
	sess, ok := s.sessions.LiveSession(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="mitoshi"`)
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return "", false
	}
	if !sess.Linked() {
		httpx.WriteProblem(w, r, http.StatusForbidden, guard.MsgLinkRequired)
		return "", false
	}
	if r.Header.Get("Origin") != "" && !s.sessions.CSRFOK(r) {
		httpx.WriteProblem(w, r, http.StatusForbidden, "origin not allowed")
		return "", false
	}
	return auth.ActorOf(s.G.UserOf(sess)), true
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

func (s *Handlers) handleMCP(w http.ResponseWriter, r *http.Request) {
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

func (s *Handlers) mcpDelete(w http.ResponseWriter, r *http.Request, actor string) {
	snap, ok := s.store.close(r.Context(), r.Header.Get(mcpSessionHeader), actor)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "unknown session")
		return
	}
	s.clients.Put(snap)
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

func (s *Handlers) mcpPost(w http.ResponseWriter, r *http.Request, actor string) {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		httpx.WriteProblem(w, r, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}
	if v := r.Header.Get(mcpVersionHeader); v != "" && !supportedMCPVersion(v) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "unsupported protocol version")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxRequest))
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
		if _, known := s.store.touch(r.Context(), sid, actor, nil); !known {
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
		id, opened := s.store.open(r.Context(), actor, obs.name, obs.version, mcp.Negotiate(obs.proto))
		if !opened {
			httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "too many sessions")
			return
		}
		sid = id
		w.Header().Set(mcpSessionHeader, id)
	}
	if sid != "" {
		if snap, known := s.store.touch(r.Context(), sid, actor, obs.tools); known {
			s.clients.Put(snap)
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
