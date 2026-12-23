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
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/follow"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/accessapi"
	"github.com/versatile-sh/mitoshi/internal/server/aiapi"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/auditlog"
	"github.com/versatile-sh/mitoshi/internal/server/auditstream"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/cards"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/server/erasure"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/followapi"
	"github.com/versatile-sh/mitoshi/internal/server/ghactions"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/hookhealth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/integrations"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/obs"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/platformrt"
	"github.com/versatile-sh/mitoshi/internal/server/query"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/server/scim"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/server/stream"
	"github.com/versatile-sh/mitoshi/internal/server/tokenapi"
	"github.com/versatile-sh/mitoshi/internal/server/tokens"
	"github.com/versatile-sh/mitoshi/internal/settings"
	"github.com/versatile-sh/mitoshi/internal/trail"
	"github.com/versatile-sh/mitoshi/web"
)

// Deps are the collaborators of a Server; only Hub is required. Facts keeps what was read out of job logs, nil in memory only.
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
	Facts         model.Cache
	E2E           *e2e.Service
	ExtraRepos    func() []string
	PRs           model.PRSource
	Workflows     model.WorkflowSource
	Follow        func(repo string) bool
	Settings      *settingsapi.Hooks
	GitHub        func(ctx context.Context) github.Status
	Identity      func(ctx context.Context, repo string) fleet.IdentityView
	Platform      *platformrt.Runtime
	Discover      *fleet.TeamDiscovery
	HookClient    func(ctx context.Context) (*github.Client, error)
	Rediscover    func(ctx context.Context, pressed bool)
	Listing       func() bool
	FirstOwner    func() string
	LeftOut       func() int
	NotFollowed   func() int
	UserClient    func(token string) *github.Client
	Answers       *trail.Board
	Outdated      func(repo string)
	Heard         func(h github.Hook)
	Follows       *follow.Service

	PlatformMetrics func(w io.Writer)
	AuditStreams    *auditstream.Streamer
}

// Options select the mode and the security posture of a Server. Current returns the configuration in force and Extensions what the extensions add to it; Actions is one that never changes, for a caller without Current.
type Options struct {
	Mode            string
	Repos           []string
	IngestToken     string
	HostPort        string
	AccessToken     string
	AccessFile      string
	Budget          func(context.Context) RequestBudget
	WebhookSecret   []byte
	PublicURL       string
	Auth            *auth.Auth
	Authz           auth.Authorizer
	OIDC            *oidc.OIDCVerifier
	Policy          *rbac.Policy
	SCIMToken       *secrets.Value
	SCIMProvider    string
	SCIMRoles       []rbac.GroupRole
	TrustedProxies  []netip.Prefix
	SecureCookies   bool
	PingEvery       time.Duration
	MaxStreams      int
	Limits          guard.Limits
	LocalRuns       bool
	Actions         *config.Config
	Current         func() *config.Config
	Extensions      func() *extension.Set
	Retention       *retention.Sweeper
	LocalUser       string
	AI              core.AIOptions
	State           *state.Stores
	Org             string
	TokenDefaultTTL time.Duration
	TokenMaxTTL     time.Duration
	GitHubWrite     bool
	GitHubApprove   bool
	GitHubApp       bool
	GitHubWeb       string
	Scan            api.Scan
}

// Server is the HTTP surface of mitoshi.
type Server struct {
	deps          Deps
	opt           Options
	repos         httpx.Allowlist
	gate          *httpx.AccessGate
	ui            *httpx.StaticHandler
	metrics       *obs.Metrics
	health        *hookhealth.Tracker
	log           *slog.Logger
	auditW        *auditlog.Writer
	authH         *auth.Handlers
	now           func() time.Time
	cache         *memo.Set
	answers       *answers.Service
	settings      *settingsapi.Ctl
	settingsH     *settingsapi.Handlers
	intakeH       *intake.Handlers
	guard         *guard.Guard
	tokenSvc      *tokens.Service
	tokenH        *tokenapi.Handlers
	accessH       *accessapi.Handlers
	erasureH      *erasure.Handlers
	govH          *governance.Handlers
	scimH         *scim.Handlers
	api           *api.Handlers
	mcpH          *mcpapi.Handlers
	aiH           *aiapi.Handlers
	integrationsH *integrations.Handlers
	ghActionsH    *ghactions.Handlers
	followH       *followapi.Handlers
	cards         *cards.Handlers
	draining      atomic.Bool
	readiness     readiness
	streamH       *stream.Handlers
	mcpLimiter    *httpx.Limiter
	mcpStore      state.MCPSessions

	discoverScope httpx.Allowlist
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
	if deps.Answers == nil {
		deps.Answers = trail.New(deps.Now)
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
	if opt.Limits == (guard.Limits{}) {
		opt.Limits = guard.DefaultLimits
	}
	s := &Server{
		deps:    deps,
		opt:     opt,
		repos:   httpx.NewAllowlist(allowedPatterns(opt)),
		ui:      &httpx.StaticHandler{Fsys: deps.UI},
		metrics: obs.NewMetrics(),
		health:  hookhealth.New(deps.Now),
		log:     deps.Logger,
		now:     deps.Now,
		cache:   memo.NewSet(deps.Now),
	}
	s.cache.Outdated = deps.Outdated
	s.answers = answers.New(deps.Answers, s.readerOf)
	limiter := httpx.NewLimiter(10, 20, deps.Now)
	authLimit := httpx.NewLimiter(guard.AuthRate, guard.AuthBurst, deps.Now)
	denyLimiter := httpx.NewLimiter(guard.DenyAuditRate, guard.DenyAuditBurst, deps.Now)
	logoutLimit := httpx.NewLimiter(guard.LogoutRate, guard.LogoutBurst, deps.Now)
	s.auditW = &auditlog.Writer{Store: deps.Store, Log: deps.Logger, Now: deps.Now, Metrics: s.metrics, DenyLimiter: denyLimiter, TrustedProxies: opt.TrustedProxies}
	s.authH = &auth.Handlers{Auth: opt.Auth, Audit: s.auditW, Log: s.log, Limiter: limiter, TrustedProxies: opt.TrustedProxies}
	var tokenAuthority auth.TokenAuthority
	if s.tokenSvc = s.newTokens(); s.tokenSvc != nil {
		tokenAuthority = s.tokenSvc
	}
	s.guard = guard.New(guard.Config{Tokens: tokenAuthority, Auth: opt.Auth, Sessions: s.authH, Authz: opt.Authz, Policy: opt.Policy, Audit: s.auditW, Repos: s.repos, RepoPatterns: opt.Repos, TrustedProxies: opt.TrustedProxies, SecureCookies: opt.SecureCookies, SCIMToken: opt.SCIMToken, IngestToken: opt.IngestToken, Metrics: s.metrics, Limiter: limiter, AuthLimit: authLimit, LogoutLimit: logoutLimit, DenyLimit: denyLimiter, Limits: opt.Limits, Now: deps.Now, Log: s.log, Page: s.ui.Page(), OtherGitHub: opt.GitHubWeb != ""})
	if s.tokenSvc != nil && opt.Auth != nil {
		s.tokenH = tokenapi.New(tokenapi.Config{Guard: s.guard, Sessions: s.authH, Auth: opt.Auth, Tokens: s.tokenSvc, Log: s.log, Now: s.now})
		opt.Auth.OnLoginEnded = s.revokeTokensOf
	}
	s.accessH = accessapi.New(accessapi.Config{Guard: s.guard, Sessions: s.authH, Auth: opt.Auth, Policy: opt.Policy, Repos: s.repos, Metrics: s.metrics, Log: s.log})
	s.erasureH = s.newErasure()
	s.govH = governance.New(governance.Config{Guard: s.guard, Sessions: s.authH, Policy: opt.Policy, Store: deps.Store, Streams: deps.AuditStreams})
	s.scimH = s.newSCIM()
	s.discoverScope = httpx.NewAllowlist(opt.Repos)
	deliveries, mcpStore := s.stateStores()
	s.settingsH = settingsapi.New(settingsapi.Config{G: s.guard, Sessions: s.authH, Auth: opt.Auth, Hooks: deps.Settings, Mode: opt.Mode, Store: deps.Store, LocalStore: deps.LocalStore, Retention: opt.Retention, Repos: s.repos, Cache: s.cache, Metrics: s.metrics, Log: s.log, Now: s.now})
	s.settings = s.settingsH.Ctl
	var runs intake.RunVerifier
	if opt.OIDC != nil {
		runs = opt.OIDC
	}
	s.intakeH = intake.New(intake.Config{G: s.guard, Hub: deps.Hub, Store: deps.Store, LocalStore: deps.LocalStore, Follow: deps.Follow, OIDC: runs, LocalRuns: opt.LocalRuns, WebhookSecret: opt.WebhookSecret, Auth: opt.Auth, TrustedProxies: opt.TrustedProxies, Repos: s.repos, Limiter: limiter, Metrics: s.metrics, Deliveries: deliveries, Health: s.health, Cache: s.cache, Heard: deps.Heard, Log: s.log, Now: s.now})
	s.ghActionsH = ghactions.New(ghactions.Config{G: s.guard, Enabled: opt.GitHubWrite, Approve: opt.GitHubApprove, Team: opt.Auth != nil, App: opt.GitHubApp, Client: deps.HookClient, User: deps.UserClient, Login: opt.LocalUser, Hub: deps.Hub, Cache: s.cache, Metrics: s.metrics, Now: s.now})
	s.api = s.newAPI()
	s.mcpLimiter, s.mcpStore = limiter, mcpStore
	s.mcpH = s.newMCP()
	s.aiH = s.newAI()
	s.integrationsH = integrations.New(integrations.Config{G: s.guard, MCP: s.mcpH, Hub: deps.Hub, Identity: deps.Identity, Actions: s.configNow, Auth: opt.Auth, WebhookSecret: opt.WebhookSecret, Mode: opt.Mode, App: s.settings.App, Metrics: s.metrics, Health: s.health, HookClient: deps.HookClient, PublicURL: opt.PublicURL, Repos: s.repos})
	s.followH = s.newFollowAPI()
	s.streamH = s.newStream()
	s.cards = cards.New(cards.Config{Hub: deps.Hub, Open: s.openToAll, On: s.cardsOn, Pull: s.heldPull, Judge: s.judge, Local: opt.Auth == nil, PublicURL: opt.PublicURL, TrustedProxies: opt.TrustedProxies, Log: s.log, Now: s.now})
	if deps.Export != nil {
		deps.Export.SetRates(func() map[string]int { return s.api.CiRates(context.Background()) })
		deps.Export.SetInFlight(func() []export.InFlight { return s.api.InFlight() })
	}
	if opt.Retention != nil {
		opt.Retention.SetAudit(s.auditW.Audit)
	}
	if opt.AccessToken != "" {
		s.gate = httpx.NewAccessGate(opt.AccessToken, httpx.AccessOptions{File: opt.AccessFile, Secure: opt.SecureCookies, Guest: s.cards.Guest})
	}
	return s
}

func (s *Server) newTokens() *tokens.Service {
	store, ok := s.deps.Store.(model.TokenStore)
	if !ok {
		return nil
	}
	return tokens.New(tokens.Config{Store: store, Now: s.now, DefaultTTL: s.opt.TokenDefaultTTL, MaxTTL: s.opt.TokenMaxTTL})
}

func (s *Server) revokeTokensOf(login string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ended, err := s.tokenSvc.RevokeOwnerTokens(ctx, login)
	if err != nil {
		s.log.Warn("owner tokens not revoked", "err", err.Error())
	}
	for _, t := range ended {
		s.auditW.Audit(ctx, "system", tokens.ActionRevoke, t.ID, tokens.EndedDetail(t))
	}
}

func (s *Server) newErasure() *erasure.Handlers {
	svc := &erasure.Service{Store: s.deps.Store, Chats: s.opt.AI.Chats, Now: s.now}
	if p := s.deps.Platform; p != nil {
		svc.Blobs = p.Blobs
	}
	if a := s.opt.Auth; a != nil {
		a.Init()
		svc.Identity = erasure.Identity{
			State: a.State,
			Revoke: func(login, sub string) {
				if login != "" {
					a.RevokeLogin(login)
				}
				if sub != "" {
					a.RevokeSubject(sub)
				}
			},
			Providers: func() []string {
				var ids []string
				for _, p := range a.PublicProviders() {
					ids = append(ids, p.ID)
				}
				return ids
			},
		}
	}
	return erasure.New(erasure.Config{Guard: s.guard, Sessions: s.authH, Policy: s.opt.Policy, Service: svc, Log: s.log})
}

func (s *Server) newMCP() *mcpapi.Handlers {
	return mcpapi.New(mcpapi.Config{G: s.guard, Sessions: s.authH, API: s.api, Hub: s.deps.Hub, Auth: s.opt.Auth, AI: s.opt.AI, LocalUser: s.opt.LocalUser, TrustedProxies: s.opt.TrustedProxies, Repos: s.repos, Limiter: s.mcpLimiter, Store: s.mcpStore, Health: s.health, Log: s.log, Now: s.now})
}

func (s *Server) newFollowAPI() *followapi.Handlers {
	return followapi.New(followapi.Config{G: s.guard, Sessions: s.authH, Rights: s.api, Service: s.deps.Follows, Sinks: s.api.EndSinks, Team: s.opt.Auth != nil, Log: s.log, Now: s.now})
}

func (s *Server) newStream() *stream.Handlers {
	return stream.New(stream.Config{G: s.guard, Authz: s.api, Hub: s.deps.Hub, Answers: s.answers, Follows: s.followH.Subscribe, Metrics: s.metrics, Log: s.log, Now: s.now, AuthOn: s.opt.Auth != nil, MaxStreams: s.opt.MaxStreams, PingEvery: s.opt.PingEvery})
}

func (s *Server) readerOf(r *http.Request) (string, bool) {
	if s.opt.Auth == nil {
		return "", true
	}
	if _, viaToken := auth.TokenIdentityFrom(r.Context()); viaToken {
		return "", false
	}
	sess, ok := s.authH.LiveSession(r)
	if !ok {
		return "", false
	}
	return sess.Person(), true
}

func (s *Server) newSCIM() *scim.Handlers {
	a := s.opt.Auth
	if s.opt.SCIMToken.Get() == "" || a == nil {
		return nil
	}
	a.Init()
	if a.State.Directory == nil {
		a.State.Directory = state.NewMemoryDirectory()
	}
	grants := scim.NewGrants(a.State.Directory, s.opt.SCIMRoles, s.opt.SCIMProvider, a.State.Notify)
	if len(s.opt.SCIMRoles) > 0 {
		a.Directory = grants
	}
	return &scim.Handlers{Guard: s.guard, Auth: a, Dir: a.State.Directory, Grants: grants, BaseURL: s.opt.PublicURL, Log: s.log, Now: s.now}
}

func (s *Server) newAI() *aiapi.Handlers {
	return aiapi.New(aiapi.Config{G: s.guard, Sessions: s.authH, MCP: s.mcpH, Auth: s.opt.Auth, Policy: s.opt.Policy, AI: s.opt.AI, PingEvery: s.opt.PingEvery, Metrics: s.metrics, Log: s.log, Now: s.now})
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
	s.routes(query.Router(httpx.Timed(mux, routePatience)))
	h := httpx.MethodProblems(httpx.CompressJSON(answers.Whole(mux)))
	if s.gate != nil {
		h = s.gate.Wrap(h)
	}
	if s.opt.HostPort != "" {
		h = httpx.HostGuard(s.opt.HostPort, h)
	}
	if s.opt.LocalRuns {
		h = sources.NormalizeLocalRepo(h)
	}
	h = s.guard.TokenAuth(h)
	h = s.guard.CSRFGuard(h)
	h = s.guard.LimitAuth(h)
	h = s.guard.LimitRequests(h)
	h = s.instrument(h)
	h = s.guard.BindReach(h)
	h = httpx.WithCookieSlot(h)
	return httpx.WithRequestID(s.guard.WithRequestMeta(s.guard.SecureHeaders(h)))
}

func (s *Server) routes(mux httpx.Router) {
	pages := s.answers.Router(mux)
	s.api.Mount(pages)
	mux.HandleFunc("GET /api/retention", s.settingsH.Retention)
	s.streamH.Mount(mux)
	s.followH.Mount(mux)
	s.ghActionsH.Mount(pages)
	s.intakeH.Mount(mux)
	s.settingsH.Mount(mux)
	mux.HandleFunc("GET /api/integrations", s.integrationsH.Handle)
	mux.HandleFunc("GET /api/integrations/webhooks", s.integrationsH.Health)
	mux.HandleFunc("POST /api/integrations/webhooks/setup", s.integrationsH.Setup)
	mux.HandleFunc("POST /api/integrations/webhooks/verify", s.integrationsH.Verify)
	mux.HandleFunc("POST /api/mcp/report", s.mcpH.Report)
	s.settingsH.MountPreferences(mux)
	s.settingsH.MountDashboards(mux)
	s.mcpH.Mount(mux)
	s.aiH.MountAssistant(mux)
	pages.HandleFunc("GET /api/github/budget", s.handleBudget)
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
		if s.tokenH != nil {
			s.tokenH.Mount(mux)
		}
		s.erasureH.Mount(mux)
		if s.opt.Auth.HasIDP() {
			mux.HandleFunc("GET /auth/link", s.authH.Link)
			mux.HandleFunc("GET /auth/link/callback", s.authH.LinkCallback)
			mux.HandleFunc("GET /auth/logout/continue", s.authH.LogoutContinue)
			mux.HandleFunc("POST /auth/backchannel-logout/{provider}", s.authH.BackchannelLogout)
		}
	}
	if s.opt.SCIMToken.Get() != "" && s.opt.Auth != nil {
		s.scimH.Mount(mux)
	}
	mux.Handle("GET /demo/run/e2e/replay/", api.DemoReplay(s.ui))
	s.cards.Mount(mux)
	mux.Handle("GET /", s.cards.Pages(s.ui))
}

func (s *Server) openToAll(repo string) bool {
	return s.opt.Auth == nil && s.gate == nil && s.repos.Allows(repo)
}

func (s *Server) heldPull(ctx context.Context, repo string, number int) (model.PRSummary, []model.Check, bool) {
	src, ok := s.deps.PRs.(interface {
		HeldPullRequest(ctx context.Context, repo string, number int) (model.PRSummary, []model.Check, bool)
	})
	if !ok {
		return model.PRSummary{}, nil, false
	}
	return src.HeldPullRequest(ctx, repo, number)
}

func (s *Server) judge(repo string, runs []model.RunSummary) model.RepoCard {
	return api.BuildCard(repo, "", memo.RepoMeta{DefaultBranch: s.deps.Branches.Get(repo)}, runs, s.now())
}

func (s *Server) cardsOn() bool {
	c := s.configNow()
	return c == nil || c.Features.Cards
}

type apiSettings struct{ s *Server }

func (a apiSettings) CanFollow() bool { return a.s.settings.CanFollow() }

func (a apiSettings) Followed() []string { return a.s.settings.Followed() }

func (a apiSettings) LiveDashboard() (config.Dashboard, bool) { return a.s.settings.LiveDashboard() }

func (a apiSettings) PreferencesAvailable() bool { return a.s.settingsH.PreferencesAvailable() }

func (a apiSettings) SharesDashboards() bool { return a.s.settingsH.SharesDashboards() }

func (a apiSettings) Alerting() settings.Alerting { return a.s.settings.Alerting() }

func (a apiSettings) Deliveries() []notify.Delivery { return a.s.settings.Deliveries() }

func (s *Server) configNow() *config.Config {
	if s.opt.Current != nil {
		return s.opt.Current()
	}
	return s.opt.Actions
}

func (s *Server) newAPI() *api.Handlers {
	cfg := api.Config{
		G:             s.guard,
		Live:          s.authH.LiveSession,
		Discovery:     &fleet.Resolver{Discover: s.deps.Discover, Live: s.authH.LiveSession, Scope: s.discoverScope, Log: s.log},
		Settings:      apiSettings{s},
		Repos:         s.repos,
		Cache:         s.cache,
		Log:           s.log,
		Now:           s.now,
		Hub:           s.deps.Hub,
		LocalStore:    s.deps.LocalStore,
		Facts:         s.deps.Facts,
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
		Actions:       s.configNow,
		Auth:          s.opt.Auth,
		Retention:     s.opt.Retention,
		LocalUser:     s.opt.LocalUser,
		LocalRuns:     s.opt.LocalRuns,
		OIDCEnabled:   s.opt.OIDC != nil,
		OIDC:          runVerifier(s.opt),
		IngestToken:   s.opt.IngestToken,
		AI:            s.opt.AI,
		Org:           s.opt.Org,
		GitHubActions: s.ghActionsH.Enabled(),
		GitHubReason:  s.ghActionsH.Reason(),
		GitHubWeb:     s.opt.GitHubWeb,
		Scan:          s.opt.Scan,
		Prices:        s.settingsH.CostPrices,
		Rediscover:    s.deps.Rediscover,
		Listing:       s.deps.Listing,
		FirstOwner:    s.deps.FirstOwner,
		LeftOut:       s.deps.LeftOut,
		NotFollowed:   s.deps.NotFollowed,
		E2E:           s.deps.E2E,
		Extensions:    s.opt.Extensions,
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

// LearnDefaultBranches reads the default branch of every followed repository now and periodically until ctx ends.
func (s *Server) LearnDefaultBranches(ctx context.Context) { s.api.LearnDefaultBranches(ctx) }

// StartAssistantSweeper runs the conversation retention sweep until ctx ends; it does nothing while the assistant is off.
func (s *Server) StartAssistantSweeper(ctx context.Context) { s.aiH.StartAssistantSweeper(ctx) }

func runVerifier(opt Options) intake.RunVerifier {
	if opt.OIDC == nil {
		return nil
	}
	return opt.OIDC
}
