// Package mcpapi serves the MCP HTTP endpoint and the stdio session report, and tracks connected clients.
package mcpapi

import (
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/hookhealth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// Config carries what the MCP handlers read from the server.
type Config struct {
	G              *guard.Guard
	Sessions       *auth.Handlers
	API            *api.Handlers
	Hub            core.Hub
	Auth           *auth.Auth
	AI             core.AIOptions
	LocalUser      string
	TrustedProxies []netip.Prefix
	Repos          httpx.Allowlist
	Limiter        *httpx.Limiter
	Store          state.MCPSessions
	Health         *hookhealth.Tracker
	Log            *slog.Logger
	Now            func() time.Time
}

type deps struct {
	Hub core.Hub
}

type opt struct {
	Auth           *auth.Auth
	AI             core.AIOptions
	LocalUser      string
	TrustedProxies []netip.Prefix
}

// Handlers serve the MCP endpoint and the session report.
type Handlers struct {
	G        *guard.Guard
	API      *api.Handlers
	sessions *auth.Handlers
	deps     deps
	opt      opt
	repos    httpx.Allowlist
	limiter  *httpx.Limiter
	log      *slog.Logger
	now      func() time.Time
	health   *hookhealth.Tracker
	clients  *Registry
	store    *sessions
}

// New builds the MCP handlers.
func New(cfg Config) *Handlers {
	return &Handlers{
		G: cfg.G, API: cfg.API, sessions: cfg.Sessions,
		deps:    deps{Hub: cfg.Hub},
		opt:     opt{Auth: cfg.Auth, AI: cfg.AI, LocalUser: cfg.LocalUser, TrustedProxies: cfg.TrustedProxies},
		repos:   cfg.Repos,
		limiter: cfg.Limiter,
		log:     cfg.Log,
		now:     cfg.Now,
		health:  cfg.Health,
		clients: NewRegistry(cfg.Now),
		store:   newSessions(cfg.Store, cfg.Now, cfg.Log),
	}
}

// Clients lists the MCP clients seen recently, active ones first.
func (s *Handlers) Clients() []ClientView { return s.clients.List() }

// Backend returns the MCP backend that reads for actor inside tenant, scoped to one request.
func (s *Handlers) Backend(r *http.Request, actor, tenant string) mcp.Backend {
	return &mcpBackend{s: s, r: r, actor: actor, tenant: tenant}
}
