package server

import (
	"context"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const (
	maxMCPClients   = 64
	mcpActiveWindow = 90 * time.Second
	mcpForgetAfter  = 24 * time.Hour
	maxMCPBody      = 4 << 10
	maxMCPField     = 120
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
	if !s.limiter.allow(s.clientIP(r)) {
		w.Header().Set("Retry-After", "1")
		writeProblem(w, r, http.StatusTooManyRequests, "rate limited")
		return
	}
	if !s.ingestTokenOK(r) {
		s.auditDenied(r, "anonymous", "mcp.report.denied", "", "reason=invalid_token")
		writeProblem(w, r, http.StatusUnauthorized, "invalid token")
		return
	}
	var sess mcp.Session
	if !decodeJSON(w, r, maxMCPBody, false, &sess, "invalid session") {
		return
	}
	if !s.mcpClients.put(sess) {
		writeProblem(w, r, http.StatusBadRequest, "session rejected")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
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

type integrationSink struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Target        string   `json:"target"`
	On            []string `json:"on"`
	URLConfigured bool     `json:"url_configured"`
	Signed        bool     `json:"signed"`
}

type webhookView struct {
	Configured bool              `json:"configured"`
	Deliveries map[string]uint64 `json:"deliveries"`
}

type appView struct {
	Configured     bool        `json:"configured"`
	AppID          int64       `json:"app_id"`
	InstallationID int64       `json:"installation_id"`
	OAuth          bool        `json:"oauth"`
	Webhook        webhookView `json:"webhook"`
}

type mcpStatusView struct {
	Stdio   mcpStdioView    `json:"stdio"`
	HTTP    *mcpHTTPView    `json:"http"`
	Tools   []mcp.ToolInfo  `json:"tools"`
	Clients []mcpClientView `json:"clients"`
}

type mcpStdioView struct {
	Command   string `json:"command"`
	Reporting bool   `json:"reporting"`
}

type sourceView struct {
	Repo          string        `json:"repo"`
	Source        string        `json:"source"`
	LastDelivery  *time.Time    `json:"last_delivery"`
	PollIntervalS *float64      `json:"poll_interval_s"`
	State         string        `json:"state"`
	CallsPerHour  int           `json:"api_calls_per_hour"`
	BilledPerHour int           `json:"billed_calls_per_hour"`
	CondPerHour   int           `json:"conditional_hits_per_hour"`
	CacheHits     int           `json:"cache_hits_per_hour"`
	RateLimitLow  bool          `json:"rate_limit_low"`
	Identity      *identityView `json:"identity"`
}

type integrationsView struct {
	Mode     string            `json:"mode"`
	Sources  []sourceView      `json:"sources"`
	MCP      mcpStatusView     `json:"mcp"`
	Snippets []snippetView     `json:"snippets"`
	GitHub   appView           `json:"github"`
	Sinks    []integrationSink `json:"sinks"`
}

func (m *metrics) webhookCounts() map[string]uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]uint64, len(m.hooks))
	for k, v := range m.hooks {
		out[k] = v
	}
	return out
}

func (s *Server) sinksView() []integrationSink {
	out := []integrationSink{}
	if s.opt.Actions == nil {
		return out
	}
	for i, view := range maskSinks(s.opt.Actions.Sinks) {
		sp := s.opt.Actions.Sinks[i]
		out = append(out, integrationSink{
			ID: view.ID, Kind: view.Kind, Target: view.Target, On: view.On,
			URLConfigured: sp.URLEnv == "" || os.Getenv(sp.URLEnv) != "", Signed: sp.Type == notify.TypeWebhook && sp.SecretEnv != "" && os.Getenv(sp.SecretEnv) != "",
		})
	}
	return out
}

func (s *Server) sourcesView(ctx context.Context) []sourceView {
	out := []sourceView{}
	sp, ok := s.deps.Hub.(sourcer)
	if !ok {
		return out
	}
	for _, in := range sp.Sources() {
		if isLocalRepo(in.Repo) {
			continue
		}
		v := sourceView{Repo: in.Repo, Source: in.Source, State: in.State, CallsPerHour: in.CallsPerHour, BilledPerHour: in.BilledPerHour, CondPerHour: in.ConditionalPerHour, CacheHits: in.CacheHitsPerHour, RateLimitLow: in.RateLimitLow}
		if in.PollInterval > 0 {
			sec := in.PollInterval.Seconds()
			v.PollIntervalS = &sec
		}
		if !in.LastDelivery.IsZero() {
			t := in.LastDelivery
			v.LastDelivery = &t
		}
		if s.deps.Identity != nil {
			id := s.deps.Identity(ctx, in.Repo)
			v.Identity = &id
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return stateRank(out[i].State) < stateRank(out[j].State) })
	return out
}

func stateRank(state string) int {
	switch state {
	case live.StateActive:
		return 0
	case live.StateWebhook:
		return 1
	case live.StateIdle:
		return 2
	}
	return 3
}

func (s *Server) handleIntegrations(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.settingsActor(w, r); !ok {
		return
	}
	app := appView{OAuth: s.opt.Auth != nil, Webhook: webhookView{Configured: len(s.opt.WebhookSecret) > 0, Deliveries: s.metrics.webhookCounts()}}
	if a := s.settings.h.App; a != nil {
		app.Configured, app.AppID, app.InstallationID = true, a.AppID, a.InstallationID
	}
	httpView := s.mcpHTTPView(r)
	writeJSON(w, http.StatusOK, integrationsView{
		Mode:    s.opt.Mode,
		Sources: s.sourcesView(r.Context()),
		MCP: mcpStatusView{
			Stdio:   mcpStdioView{Command: "mitoshi mcp", Reporting: s.ingestToken() != ""},
			HTTP:    httpView,
			Tools:   mcp.Tools(),
			Clients: s.mcpClients.list(),
		},
		Snippets: append(mcpSnippets(), mcpHTTPSnippets(httpView)...),
		GitHub:   app,
		Sinks:    s.sinksView(),
	})
}
