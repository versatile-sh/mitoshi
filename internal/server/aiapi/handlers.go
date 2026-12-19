// Package aiapi serves the AI administration endpoints and the assistant chat.
package aiapi

import (
	"log/slog"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// Config carries what the AI handlers read from the server.
type Config struct {
	G         *guard.Guard
	Sessions  *auth.Handlers
	MCP       *mcpapi.Handlers
	Auth      *auth.Auth
	Policy    *rbac.Policy
	AI        core.AIOptions
	PingEvery time.Duration
	Metrics   *obs.Metrics
	Log       *slog.Logger
	Now       func() time.Time
}

type opt struct {
	Auth      *auth.Auth
	Policy    *rbac.Policy
	AI        core.AIOptions
	PingEvery time.Duration
}

// Handlers serve the AI settings and assistant endpoints.
type Handlers struct {
	G         *guard.Guard
	sessions  *auth.Handlers
	mcp       *mcpapi.Handlers
	opt       opt
	metrics   *obs.Metrics
	log       *slog.Logger
	now       func() time.Time
	chatOnce  sync.Once
	chatLimit *httpx.Limiter
}

// New builds the AI handlers.
func New(cfg Config) *Handlers {
	return &Handlers{
		G: cfg.G, sessions: cfg.Sessions, mcp: cfg.MCP,
		opt:     opt{Auth: cfg.Auth, Policy: cfg.Policy, AI: cfg.AI, PingEvery: cfg.PingEvery},
		metrics: cfg.Metrics, log: cfg.Log, now: cfg.Now,
	}
}
