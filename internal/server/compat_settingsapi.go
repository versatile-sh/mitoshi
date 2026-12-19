package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

type (
	// SettingsHooks keeps the legacy spelling for files that move later.
	SettingsHooks = settingsapi.Hooks
	// AppInfo keeps the legacy spelling for files that move later.
	AppInfo = settingsapi.AppInfo
	// TokenProbe keeps the legacy spelling for files that move later.
	TokenProbe = settingsapi.TokenProbe
)

const (
	maxSettingsBody  = settingsapi.MaxSettingsBody
	maxReposPerPatch = settingsapi.MaxReposPerPatch
	localUserKey     = settingsapi.LocalUserKey
	cacheBudget      = settingsapi.CacheBudget
	cachePruneEvery  = settingsapi.CachePruneEvery
)

// SettingsValidators keeps the legacy spelling for files that move later.
func SettingsValidators(env config.Env) map[string]func(scope string, body []byte) error {
	return settingsapi.Validators(env)
}

// LoadSettings keeps the legacy spelling for files that move later.
func LoadSettings(ctx context.Context, st settings.Store, base *config.Config, env config.Env) (*config.Config, map[string]int, error) {
	return settingsapi.LoadSettings(ctx, st, base, env)
}

func githubProbe(c *github.Client) func(ctx context.Context) (TokenProbe, error) {
	return settingsapi.GitHubProbe(c)
}

func probeFromStatus(status func(context.Context) github.Status) func(context.Context) (TokenProbe, error) {
	return settingsapi.ProbeFromStatus(status)
}

func pruneCache(ctx context.Context, p model.CachePruner, log *slog.Logger, every time.Duration, budget int64) {
	settingsapi.PruneCache(ctx, p, log, every, budget)
}

func mergeRepos(lists ...[]string) []string { return settingsapi.MergeRepos(lists...) }

type settingsCtl struct{ *settingsapi.Ctl }

func (c *settingsCtl) canFollow() bool { return c.Ctl.CanFollow() }

func (c *settingsCtl) followed() []string { return c.Ctl.Followed() }

func (c *settingsCtl) liveDashboard() (config.Dashboard, bool) { return c.Ctl.LiveDashboard() }

func (s *Server) preferencesAvailable() bool { return s.settingsH.PreferencesAvailable() }
