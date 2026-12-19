package server

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type mcpClientView struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Version     string     `json:"version"`
	Protocol    string     `json:"protocol"`
	Transport   string     `json:"transport"`
	ConnectedAt time.Time  `json:"connected_at"`
	LastCallAt  *time.Time `json:"last_call_at"`
	LastTool    string     `json:"last_tool"`
	Calls       int        `json:"calls"`
	Active      bool       `json:"active"`
}

type mcpEntry struct {
	s    mcp.Session
	seen time.Time
}

type mcpRegistry struct {
	now func() time.Time
	mu  sync.Mutex
	m   map[string]mcpEntry
}

func newMCPRegistry(now func() time.Time) *mcpRegistry {
	return &mcpRegistry{now: now, m: map[string]mcpEntry{}}
}

func cleanField(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if len(s) > maxMCPField {
		s = strings.ToValidUTF8(s[:maxMCPField], "")
	}
	return s
}

func (g *mcpRegistry) put(s mcp.Session) bool {
	s.ID, s.ClientName, s.ClientVersion = cleanField(s.ID), cleanField(s.ClientName), cleanField(s.ClientVersion)
	s.Protocol, s.LastTool = cleanField(s.Protocol), cleanField(s.LastTool)
	if s.Transport != "http" {
		s.Transport = "stdio"
	}
	if s.ID == "" || s.Calls < 0 {
		return false
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, e := range g.m {
		if now.Sub(e.seen) > mcpForgetAfter {
			delete(g.m, id)
		}
	}
	if _, known := g.m[s.ID]; !known && len(g.m) >= maxMCPClients {
		return false
	}
	g.m[s.ID] = mcpEntry{s: s, seen: now}
	return true
}

func (g *mcpRegistry) list() []mcpClientView {
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]mcpClientView, 0, len(g.m))
	for _, e := range g.m {
		s := e.s
		out = append(out, mcpClientView{
			ID: s.ID, Name: s.ClientName, Version: s.ClientVersion, Protocol: s.Protocol, Transport: s.Transport,
			ConnectedAt: s.ConnectedAt, LastCallAt: s.LastCallAt, LastTool: s.LastTool, Calls: s.Calls,
			Active: !s.Closed && now.Sub(e.seen) <= mcpActiveWindow,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return out[i].ConnectedAt.After(out[j].ConnectedAt)
	})
	return out
}

func (s *Server) handleMCPReport(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.Allow(httpx.ClientIP(r, s.opt.TrustedProxies)) {
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	if !s.ingestTokenOK(r) {
		s.auditDenied(r, "anonymous", "mcp.report.denied", "", "reason=invalid_token")
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "invalid token")
		return
	}
	var sess mcp.Session
	if !httpx.DecodeJSON(w, r, maxMCPBody, false, &sess, "invalid session") {
		return
	}
	if !s.mcpClients.put(sess) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "session rejected")
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

type snippetView struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Language string `json:"language"`
	Where    string `json:"where"`
	Text     string `json:"text"`
}

func mcpSnippets() []snippetView {
	const stdio = "{\n  \"mcpServers\": {\n    \"mitoshi\": {\n      \"command\": \"mitoshi\",\n      \"args\": [\"mcp\"]\n    }\n  }\n}"
	const vscode = "{\n  \"servers\": {\n    \"mitoshi\": {\n      \"type\": \"stdio\",\n      \"command\": \"mitoshi\",\n      \"args\": [\"mcp\"]\n    }\n  }\n}"
	return []snippetView{
		{ID: "claude-code", Label: "Claude Code", Language: "bash", Where: "Run once in a terminal. Add --scope project to write .mcp.json, or --scope user for all projects", Text: "claude mcp add mitoshi -- mitoshi mcp"},
		{ID: "claude-desktop", Label: "Claude Desktop", Language: "json", Where: "claude_desktop_config.json: ~/Library/Application Support/Claude (macOS), %APPDATA%\\Claude (Windows), ~/.config/Claude (Linux)", Text: stdio},
		{ID: "cursor", Label: "Cursor", Language: "json", Where: ".cursor/mcp.json or ~/.cursor/mcp.json", Text: stdio},
		{ID: "vscode", Label: "VS Code", Language: "json", Where: ".vscode/mcp.json", Text: vscode},
	}
}

const maxMCPClients = 64

const mcpActiveWindow = 90 * time.Second

const mcpForgetAfter = 24 * time.Hour

const maxMCPBody = 4 << 10

const maxMCPField = 120
