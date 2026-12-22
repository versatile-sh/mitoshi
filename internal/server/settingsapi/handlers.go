// Package settingsapi serves the settings, preferences, cache and retention endpoints and owns the live settings controller.
package settingsapi

import (
	"log/slog"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

// Config carries what the settings handlers read from the server.
type Config struct {
	G          *guard.Guard
	Sessions   *auth.Handlers
	Auth       *auth.Auth
	Hooks      *Hooks
	Mode       string
	Store      model.Store
	LocalStore model.Store
	Retention  *retention.Sweeper
	Repos      httpx.Allowlist
	Cache      *memo.Set
	Metrics    *obs.Metrics
	Log        *slog.Logger
	Now        func() time.Time
}

type deps struct {
	Store      model.Store
	LocalStore model.Store
}

type opt struct {
	Mode      string
	Auth      *auth.Auth
	Retention *retention.Sweeper
}

// Handlers serve the settings, preferences and retention endpoints.
type Handlers struct {
	G         *guard.Guard
	Ctl       *Ctl
	sessions  *auth.Handlers
	deps      deps
	opt       opt
	repos     httpx.Allowlist
	cache     *memo.Set
	metrics   *obs.Metrics
	prefLimit *httpx.Limiter
	testLimit *httpx.Limiter
	costs     settings.Store
	costsKept bool
	log       *slog.Logger
	now       func() time.Time
}

// New builds the settings handlers and their controller.
func New(c Config) *Handlers {
	kept := c.Hooks != nil && c.Hooks.Store != nil
	costs := settings.NewMemory(c.Now)
	if kept {
		costs = c.Hooks.Store
	}
	return &Handlers{
		costs:     costs,
		costsKept: kept,
		G:         c.G,
		Ctl:       NewCtl(c.Hooks, c.Now),
		sessions:  c.Sessions,
		deps:      deps{Store: c.Store, LocalStore: c.LocalStore},
		opt:       opt{Mode: c.Mode, Auth: c.Auth, Retention: c.Retention},
		repos:     c.Repos,
		cache:     c.Cache,
		metrics:   c.Metrics,
		prefLimit: httpx.NewLimiter(preferencesRate, preferencesBurst, c.Now),
		testLimit: httpx.NewLimiter(testRate, testBurst, c.Now),
		log:       c.Log,
		now:       c.Now,
	}
}
