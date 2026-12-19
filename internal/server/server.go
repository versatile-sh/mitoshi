// Package server serves the dashboard API, SSE stream, static UI, webhooks and sample ingest in local and team mode.
package server

import (
	"context"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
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
	Identity      func(ctx context.Context, repo string) identityView
	Platform      *PlatformRuntime
	Discover      *TeamDiscovery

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
	OIDC           *OIDCVerifier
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
	deps        Deps
	opt         Options
	repos       httpx.Allowlist
	gate        *httpx.AccessGate
	ui          *httpx.StaticHandler
	deliveries  state.Deliveries
	limiter     *httpx.Limiter
	authLimit   *httpx.Limiter
	denyLimiter *httpx.Limiter
	metrics     *obs.Metrics
	log         *slog.Logger
	auditW      *auditlog.Writer
	authH       *auth.Handlers
	now         func() time.Time
	cache       *memo.Set
	settings    *settingsCtl
	settingsH   *settingsapi.Handlers
	intakeH     *intake.Handlers
	mcpClients  *mcpRegistry
	mcpSessions *mcpSessions
	chatOnce    sync.Once
	chatLimit   *httpx.Limiter
	guard       *guard.Guard
	draining    atomic.Bool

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
		mcpClients:  newMCPRegistry(deps.Now),
	}
	s.auditW = &auditlog.Writer{Store: deps.Store, Log: deps.Logger, Now: deps.Now, Metrics: s.metrics, DenyLimiter: s.denyLimiter, TrustedProxies: opt.TrustedProxies}
	s.authH = &auth.Handlers{Auth: opt.Auth, Audit: s.auditW, Log: s.log, Limiter: s.limiter, TrustedProxies: opt.TrustedProxies}
	s.guard = guard.New(guard.Config{Auth: opt.Auth, Sessions: s.authH, Authz: opt.Authz, Policy: opt.Policy, Audit: s.auditW, Repos: s.repos, RepoPatterns: opt.Repos, TrustedProxies: opt.TrustedProxies, SecureCookies: opt.SecureCookies, SCIMToken: opt.SCIMToken, IngestToken: opt.IngestToken, Metrics: s.metrics, Limiter: s.limiter, AuthLimit: s.authLimit, DenyLimit: s.denyLimiter, Log: s.log})
	s.discoverScope = newAllowlist(opt.Repos)
	s.deliveries, s.mcpSessions = s.stateStores()
	s.settingsH = settingsapi.New(settingsapi.Config{G: s.guard, Sessions: s.authH, Auth: opt.Auth, Hooks: deps.Settings, Mode: opt.Mode, Store: deps.Store, LocalStore: deps.LocalStore, Retention: opt.Retention, Repos: s.repos, Cache: s.cache, Metrics: s.metrics, Log: s.log, Now: s.now})
	s.settings = &settingsCtl{s.settingsH.Ctl}
	var runs intake.RunVerifier
	if opt.OIDC != nil {
		runs = oidcRuns{opt.OIDC}
	}
	s.intakeH = intake.New(intake.Config{G: s.guard, Hub: deps.Hub, Store: deps.Store, LocalStore: deps.LocalStore, Follow: deps.Follow, OIDC: runs, LocalRuns: opt.LocalRuns, WebhookSecret: opt.WebhookSecret, Auth: opt.Auth, TrustedProxies: opt.TrustedProxies, Repos: s.repos, Limiter: s.limiter, Metrics: s.metrics, Deliveries: s.deliveries, Cache: s.cache, Log: s.log, Now: s.now})
	if deps.Export != nil {
		deps.Export.SetRates(func() map[string]int { return s.ciRates(context.Background()) })
		deps.Export.SetInFlight(s.inFlight)
	}
	if opt.Retention != nil {
		opt.Retention.SetAudit(s.audit)
	}
	if opt.AccessToken != "" {
		s.gate = httpx.NewAccessGate(opt.AccessToken, opt.SecureCookies)
	}
	return s
}

func (s *Server) stateStores() (state.Deliveries, *mcpSessions) {
	st := s.opt.State
	if st == nil && s.opt.Auth != nil {
		s.opt.Auth.Init()
		st = s.opt.Auth.State
	}
	if st == nil {
		st = state.NewMemory()
	}
	return st.Deliveries, newMCPSessions(st.MCP, s.now, s.log)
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
	mux.HandleFunc("GET /api/config", s.handleConfig)
	mux.HandleFunc("GET /api/alerting", s.handleAlerting)
	mux.HandleFunc("GET /api/runs", s.handleRuns)
	mux.HandleFunc("GET /api/run", s.handleRun)
	mux.HandleFunc("GET /api/run/samples", s.handleSamples)
	mux.HandleFunc("GET /api/run/analysis", s.handleAnalysis)
	mux.HandleFunc("GET /api/run/logs", s.handleLogs)
	mux.HandleFunc("GET /api/run/diagnosis", s.handleDiagnosis)
	mux.HandleFunc("GET /api/trends", s.handleTrends)
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("GET /api/setup", s.handleSetup)
	mux.HandleFunc("GET /api/logs", s.handleLogSearch)
	mux.HandleFunc("GET /api/findings", s.handleFindings)
	mux.HandleFunc("GET /api/stats", s.handleStats)
	mux.HandleFunc("GET /api/tests", s.handleTests)
	mux.HandleFunc("GET /api/prs", s.handlePRs)
	mux.HandleFunc("GET /api/pr", s.handlePR)
	mux.HandleFunc("GET /api/run/graph", s.handleGraph)
	mux.HandleFunc("GET /api/retention", s.settingsH.Retention)
	mux.HandleFunc("GET /api/stream", s.handleStream)
	s.intakeH.Mount(mux)
	s.settingsH.Mount(mux)
	mux.HandleFunc("GET /api/integrations", s.handleIntegrations)
	mux.HandleFunc("POST /api/mcp/report", s.handleMCPReport)
	s.settingsH.MountPreferences(mux)
	s.mountMCP(mux)
	s.mountAssistant(mux)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	if s.opt.Auth != nil {
		mux.HandleFunc("GET /auth/login", s.authH.Login)
		mux.HandleFunc("GET /auth/login/{provider}", s.authH.Login)
		mux.HandleFunc("GET /auth/callback", s.authH.Callback)
		mux.HandleFunc("GET /auth/callback/{provider}", s.authH.Callback)
		mux.HandleFunc("POST /auth/logout", s.authH.Logout)
		s.governanceRoutes(mux)
		s.mountAI(mux)
		s.mountAccess(mux)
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
