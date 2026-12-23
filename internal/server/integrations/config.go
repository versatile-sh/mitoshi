// Package integrations serves the settings integrations view: sources, MCP clients, GitHub app, webhooks and sinks.
package integrations

import (
	"context"
	"sync/atomic"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/hookhealth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
)

type sourcer interface {
	Sources() []live.SourceInfo
}

// IdentityView is the credential a source polls with.
type IdentityView = fleet.IdentityView

// Config carries what the integrations handler reads from the server.
type Config struct {
	G             *guard.Guard
	MCP           *mcpapi.Handlers
	Hub           core.Hub
	Identity      func(ctx context.Context, repo string) IdentityView
	Actions       func() *config.Config
	Auth          *auth.Auth
	WebhookSecret []byte
	Mode          string
	App           func() *settingsapi.AppInfo
	Metrics       *obs.Metrics
	Health        *hookhealth.Tracker
	HookClient    func(ctx context.Context) (*github.Client, error)
	PublicURL     string
	Repos         httpx.Allowlist
}

type deps struct {
	Hub        core.Hub
	Identity   func(ctx context.Context, repo string) IdentityView
	HookClient func(ctx context.Context) (*github.Client, error)
}

type opt struct {
	Actions       func() *config.Config
	Auth          *auth.Auth
	WebhookSecret []byte
	Mode          string
	App           func() *settingsapi.AppInfo
	PublicURL     string
}

// Handlers serve the integrations view.
type Handlers struct {
	G       *guard.Guard
	mcp     *mcpapi.Handlers
	deps    deps
	opt     opt
	metrics *obs.Metrics
	health  *hookhealth.Tracker
	repos   httpx.Allowlist
	looking atomic.Bool
}

// New builds the integrations handler.
func New(cfg Config) *Handlers {
	return &Handlers{
		G: cfg.G, mcp: cfg.MCP,
		deps:    deps{Hub: cfg.Hub, Identity: cfg.Identity, HookClient: cfg.HookClient},
		opt:     opt{Actions: cfg.Actions, Auth: cfg.Auth, WebhookSecret: cfg.WebhookSecret, Mode: cfg.Mode, App: cfg.App, PublicURL: cfg.PublicURL},
		metrics: cfg.Metrics,
		health:  cfg.Health,
		repos:   cfg.Repos,
	}
}
