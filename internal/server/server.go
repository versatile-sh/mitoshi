// Package server serves the dashboard API, SSE stream, static UI, webhooks and sample ingest in local and team mode.
package server

import (
	"context"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/accessapi"
	"github.com/versatile-sh/mitoshi/internal/server/aiapi"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/integrations"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/platformrt"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/server/stream"
	"github.com/versatile-sh/mitoshi/web"
)

// Modes of the server.
const ()

// Deps are the collaborators of a Server; only Hub is required.
type Deps struct {
	Hub           core.Hub
	Store         model.Store
	Source        model.Source
	Samples       model.SampleSource
	UI            fs.FS
	Now           func() time.Time
	Logger        *slog.Logger
	RateRemaining func() int
	Export        *export.Exporter
	Branches      *model.BranchBook
	LocalStore    model.Store
	ExtraRepos    func() []string
	PRs           model.PRSource
	Workflows     model.WorkflowSource
	Follow        func(repo string) bool
	Settings      *SettingsHooks
	GitHub        func(ctx context.Context) github.Status
	Identity      func(ctx context.Context, repo string) fleet.IdentityView
	Platform      *platformrt.Runtime
	Discover      *fleet.TeamDiscovery

	PlatformMetrics func(w io.Writer)
}

// Options select the mode and the security posture of a Server.
type Options struct {
	Mode           string
	Repos          []string
	IngestToken    string
	HostPort       string
	AccessToken    string
	WebhookSecret  []byte
	Auth           *auth.Auth
	Authz          auth.Authorizer
	OIDC           *oidc.OIDCVerifier
	Policy         *Policy
	SCIMToken      string
	TrustedProxies []netip.Prefix
	SecureCookies  bool
	PingEvery      time.Duration
	MaxStreams     int
	LocalRuns      bool
	Actions        *config.Config
	Retention      *Sweeper
	LocalUser      string
	AI             core.AIOptions
	State          *state.Stores
}

// Server is the HTTP surface of mitoshi.
type Server struct {
	deps          Deps
	opt           Options
	repos         httpx.Allowlist
	gate          *httpx.AccessGate
	ui            *httpx.StaticHandler
	deliveries    state.Deliveries
	limiter       *httpx.Limiter
	authLimit     *httpx.Limiter
	denyLimiter   *httpx.Limiter
	metrics       *obs.Metrics
	log           *slog.Logger
	auditW        *auditlog.Writer
	authH         *auth.Handlers
	now           func() time.Time
	cache         *memo.Set
	settings      *settingsCtl
	settingsH     *settingsapi.Handlers
	intakeH       *intake.Handlers
	guard         *guard.Guard
	accessH       *accessapi.Handlers
	govH          *governance.Handlers
	api           *api.Handlers
	mcpH          *mcpapi.Handlers
	aiH           *aiapi.Handlers
	integrationsH *integrations.Handlers
	draining      atomic.Bool
	streamH       *stream.Handlers

	discoverScope allowlist
}

// New builds a Server; it panics only when Hub is nil.
func New(deps Deps, opt Options) *Server {
	if deps.Hub == nil {
		panic("server: nil hub")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.NewJSONHandler(core.Discard{}, nil))
	}
	if deps.UI == nil {
		deps.UI = web.FS()
	}
	if opt.Mode == "" {
		opt.Mode = core.ModeLocal
	}
	if opt.AI.Store == nil {
		opt.AI.Store = policy.NewMemoryStore()
	}
	if opt.PingEvery <= 0 {
		opt.PingEvery = 15 * time.Second
	}
	if opt.MaxStreams <= 0 {
		opt.MaxStreams = 512
	}
	s := &Server{
		deps:        deps,
		opt:         opt,
		repos:       httpx.NewAllowlist(allowedPatterns(opt)),
		ui:          &httpx.StaticHandler{Fsys: deps.UI},
		limiter:     httpx.NewLimiter(10, 20, deps.Now),
		authLimit:   httpx.NewLimiter(authRate, authBurst, deps.Now),
		denyLimiter: httpx.NewLimiter(denyAuditRate, denyAuditBurst, deps.Now),
		metrics:     obs.NewMetrics(),
		log:         deps.Logger,
		now:         deps.Now,
		cache:       memo.NewSet(deps.Now),
	}
	s.auditW = &auditlog.Writer{Store: deps.Store, Log: deps.Logger, Now: deps.Now, Metrics: s.metrics, DenyLimiter: s.denyLimiter, TrustedProxies: opt.TrustedProxies}
	s.authH = &auth.Handlers{Auth: opt.Auth, Audit: s.auditW, Log: s.log, Limiter: s.limiter, TrustedProxies: opt.TrustedProxies}
	s.guard = guard.New(guard.Config{Auth: opt.Auth, Sessions: s.authH, Authz: opt.Authz, Policy: opt.Policy, Audit: s.auditW, Repos: s.repos, RepoPatterns: opt.Repos, TrustedProxies: opt.TrustedProxies, SecureCookies: opt.SecureCookies, SCIMToken: opt.SCIMToken, IngestToken: opt.IngestToken, Metrics: s.metrics, Limiter: s.limiter, AuthLimit: s.authLimit, DenyLimit: s.denyLimiter, Log: s.log})
	s.accessH = accessapi.New(accessapi.Config{Guard: s.guard, Sessions: s.authH, Auth: opt.Auth, Policy: opt.Policy, Metrics: s.metrics, Log: s.log})
	s.govH = governance.New(governance.Config{Guard: s.guard, Sessions: s.authH, Policy: opt.Policy, Store: deps.Store})
	s.discoverScope = newAllowlist(opt.Repos)
	var mcpStore state.MCPSessions
	s.deliveries, mcpStore = s.stateStores()
	s.settingsH = settingsapi.New(settingsapi.Config{G: s.guard, Sessions: s.authH, Auth: opt.Auth, Hooks: deps.Settings, Mode: opt.Mode, Store: deps.Store, LocalStore: deps.LocalStore, Retention: opt.Retention, Repos: s.repos, Cache: s.cache, Metrics: s.metrics, Log: s.log, Now: s.now})
	s.settings = &settingsCtl{s.settingsH.Ctl}
	var runs intake.RunVerifier
	if opt.OIDC != nil {
		runs = opt.OIDC
	}
	s.intakeH = intake.New(intake.Config{G: s.guard, Hub: deps.Hub, Store: deps.Store, LocalStore: deps.LocalStore, Follow: deps.Follow, OIDC: runs, LocalRuns: opt.LocalRuns, WebhookSecret: opt.WebhookSecret, Auth: opt.Auth, TrustedProxies: opt.TrustedProxies, Repos: s.repos, Limiter: s.limiter, Metrics: s.metrics, Deliveries: s.deliveries, Cache: s.cache, Log: s.log, Now: s.now})
	s.api = s.newAPI()
	s.mcpH = mcpapi.New(mcpapi.Config{G: s.guard, Sessions: s.authH, API: s.api, Hub: deps.Hub, Auth: opt.Auth, AI: opt.AI, LocalUser: opt.LocalUser, TrustedProxies: opt.TrustedProxies, Repos: s.repos, Limiter: s.limiter, Store: mcpStore, Log: s.log, Now: s.now})
	s.aiH = aiapi.New(aiapi.Config{G: s.guard, Sessions: s.authH, MCP: s.mcpH, Auth: opt.Auth, Policy: opt.Policy, AI: opt.AI, PingEvery: opt.PingEvery, Metrics: s.metrics, Log: s.log, Now: s.now})
	s.integrationsH = integrations.New(integrations.Config{G: s.guard, MCP: s.mcpH, Hub: deps.Hub, Identity: deps.Identity, Actions: opt.Actions, Auth: opt.Auth, WebhookSecret: opt.WebhookSecret, Mode: opt.Mode, App: s.settings.App, Metrics: s.metrics})
	s.streamH = stream.New(stream.Config{G: s.guard, Authz: s.api, Hub: deps.Hub, Metrics: s.metrics, Log: s.log, Now: s.now, AuthOn: opt.Auth != nil, MaxStreams: opt.MaxStreams, PingEvery: opt.PingEvery})
	if deps.Export != nil {
		deps.Export.SetRates(func() map[string]int { return s.api.CiRates(context.Background()) })
		deps.Export.SetInFlight(func() []export.InFlight { return s.api.InFlight() })
	}
	if opt.Retention != nil {
		opt.Retention.SetAudit(s.audit)
	}
	if opt.AccessToken != "" {
		s.gate = httpx.NewAccessGate(opt.AccessToken, opt.SecureCookies)
	}
	return s
}

func (s *Server) stateStores() (state.Deliveries, state.MCPSessions) {
	st := s.opt.State
	if st == nil && s.opt.Auth != nil {
		s.opt.Auth.Init()
		st = s.opt.Auth.State
	}
	if st == nil {
		st = state.NewMemory()
	}
	return st.Deliveries, st.MCP
}

func (s *Server) admitRepo(repo string) { s.repos.Add(repo) }

func (s *Server) revokeRepo(repo string) { s.repos.Remove(repo) }

func allowedPatterns(opt Options) []string {
	if !opt.LocalRuns {
		return opt.Repos
	}
	return append(append([]string(nil), opt.Repos...), "local/*")
}

// Handler returns the full HTTP handler with security headers, guards and metrics applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	h := httpx.MethodProblems(mux)
	if s.gate != nil {
		h = s.gate.Wrap(h)
	}
	if s.opt.HostPort != "" {
		h = httpx.HostGuard(s.opt.HostPort, h)
	}
	if s.opt.LocalRuns {
		h = sources.NormalizeLocalRepo(h)
	}
	h = s.csrfGuard(h)
	h = s.limitAuth(h)
	h = s.instrument(h)
	h = httpx.WithCookieSlot(h)
	return httpx.WithRequestID(s.withRequestMeta(s.secureHeaders(h)))
}

func (s *Server) routes(mux httpx.Router) {
	s.api.Mount(mux)
	mux.HandleFunc("GET /api/retention", s.settingsH.Retention)
	s.streamH.Mount(mux)
	s.intakeH.Mount(mux)
	s.settingsH.Mount(mux)
	mux.HandleFunc("GET /api/integrations", s.integrationsH.Handle)
	mux.HandleFunc("POST /api/mcp/report", s.mcpH.Report)
	s.settingsH.MountPreferences(mux)
	s.mcpH.Mount(mux)
	s.aiH.MountAssistant(mux)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	if s.opt.Auth != nil {
		mux.HandleFunc("GET /auth/login", s.authH.Login)
		mux.HandleFunc("GET /auth/login/{provider}", s.authH.Login)
		mux.HandleFunc("GET /auth/callback", s.authH.Callback)
		mux.HandleFunc("GET /auth/callback/{provider}", s.authH.Callback)
		mux.HandleFunc("POST /auth/logout", s.authH.Logout)
		s.govH.Mount(mux)
		s.aiH.MountAI(mux)
		s.accessH.Mount(mux)
		if s.opt.Auth.HasIDP() {
			mux.HandleFunc("GET /auth/link", s.authH.Link)
			mux.HandleFunc("GET /auth/link/callback", s.authH.LinkCallback)
		}
	}
	if s.opt.SCIMToken != "" && s.opt.Auth != nil {
		mux.HandleFunc("DELETE /scim/v2/Users/{id}", s.handleSCIMDelete)
	}
	mux.Handle("GET /", s.ui)
}
