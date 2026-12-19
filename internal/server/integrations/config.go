// Package integrations serves the settings integrations view: sources, MCP clients, GitHub app, webhooks and sinks.
package integrations

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
)

type sourcer interface {
	Sources() []live.SourceInfo
}

// IdentityView is the credential a source polls with.
type IdentityView struct {
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	Remaining *int       `json:"remaining"`
	Limit     *int       `json:"limit"`
	ResetAt   *time.Time `json:"reset_at"`
}

// Config carries what the integrations handler reads from the server.
type Config struct {
	G             *guard.Guard
	MCP           *mcpapi.Handlers
	Hub           core.Hub
	Identity      func(ctx context.Context, repo string) IdentityView
	Actions       *config.Config
	Auth          *auth.Auth
	WebhookSecret []byte
	Mode          string
	App           func() *settingsapi.AppInfo
	Metrics       *obs.Metrics
}

type deps struct {
	Hub      core.Hub
	Identity func(ctx context.Context, repo string) IdentityView
}

type opt struct {
	Actions       *config.Config
	Auth          *auth.Auth
	WebhookSecret []byte
	Mode          string
	App           func() *settingsapi.AppInfo
}

// Handlers serve the integrations view.
type Handlers struct {
	G       *guard.Guard
	mcp     *mcpapi.Handlers
	deps    deps
	opt     opt
	metrics *obs.Metrics
}

// New builds the integrations handler.
func New(cfg Config) *Handlers {
	return &Handlers{
		G: cfg.G, mcp: cfg.MCP,
		deps:    deps{Hub: cfg.Hub, Identity: cfg.Identity},
		opt:     opt{Actions: cfg.Actions, Auth: cfg.Auth, WebhookSecret: cfg.WebhookSecret, Mode: cfg.Mode, App: cfg.App},
		metrics: cfg.Metrics,
	}
}
