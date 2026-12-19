package server

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
)

type apiSettings struct{ s *Server }

func (a apiSettings) CanFollow() bool { return a.s.settings.canFollow() }

func (a apiSettings) Followed() []string { return a.s.settings.followed() }

func (a apiSettings) LiveDashboard() (config.Dashboard, bool) { return a.s.settings.liveDashboard() }

func (a apiSettings) PreferencesAvailable() bool { return a.s.preferencesAvailable() }

func (s *Server) newAPI() *api.Handlers {
	cfg := api.Config{
		G:             s.guard,
		Live:          s.authH.LiveSession,
		Discovery:     &fleet.Resolver{Discover: s.deps.Discover, Live: s.authH.LiveSession, Scope: s.discoverScope.Allowlist, Log: s.log},
		Settings:      apiSettings{s},
		Repos:         s.repos,
		Cache:         s.cache,
		Log:           s.log,
		Now:           s.now,
		Hub:           s.deps.Hub,
		Store:         s.deps.Store,
		Source:        s.deps.Source,
		Samples:       s.deps.Samples,
		Branches:      s.deps.Branches,
		ExtraRepos:    s.deps.ExtraRepos,
		PRs:           s.deps.PRs,
		Workflows:     s.deps.Workflows,
		RateRemaining: s.deps.RateRemaining,
		Export:        s.deps.Export,
		GitHub:        s.deps.GitHub,
		StoreLater:    s.deps.Platform.StoreLater,
		Mode:          s.opt.Mode,
		OptRepos:      s.opt.Repos,
		Actions:       s.opt.Actions,
		Auth:          s.opt.Auth,
		Retention:     s.opt.Retention,
		LocalUser:     s.opt.LocalUser,
		LocalRuns:     s.opt.LocalRuns,
		OIDCEnabled:   s.opt.OIDC != nil,
		IngestToken:   s.opt.IngestToken,
		AI:            s.opt.AI,
	}
	if id := s.deps.Identity; id != nil {
		cfg.Identity = func(ctx context.Context, repo string) (string, *int) {
			v := id(ctx, repo)
			return v.Name, v.Remaining
		}
	}
	if p := s.deps.Platform; p != nil {
		cfg.Logs = p.Logs
	}
	return api.New(cfg)
}

func (s *Server) resyncAPI() { *s.api = *s.newAPI() }

func (s *Server) LearnDefaultBranches(ctx context.Context) { s.api.LearnDefaultBranches(ctx) }
