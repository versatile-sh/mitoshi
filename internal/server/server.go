// Package server serves the dashboard API, SSE stream, static UI, webhooks and sample ingest in local and team mode.
package server

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/policy"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/web"
)

// Hub is what the server needs from the live poller; *live.Poller satisfies it.
type Hub interface {
	Runs(repo string) []model.RunSummary
	View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error)
	Subscribe(repo string, id int64) (<-chan model.Event, func())
	Ingest(ref model.RunRef, samples []model.Sample) error
	Touch(repo string, id int64)
}

// Modes of the server.
const (
	ModeLocal  = "local"
	ModeServer = "server"
)

// Deps are the collaborators of a Server; only Hub is required.
type Deps struct {
	Hub           Hub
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
	Auth           *Auth
	Authz          Authorizer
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
	AI             AIOptions
	State          *state.Stores
}

// Server is the HTTP surface of mitoshi.
type Server struct {
	deps        Deps
	opt         Options
	repos       allowlist
	gate        *accessGate
	ui          *staticHandler
	deliveries  state.Deliveries
	limiter     *limiter
	authLimit   *limiter
	denyLimiter *limiter
	prefLimit   *limiter
	metrics     *metrics
	log         *slog.Logger
	now         func() time.Time
	prList      *ttlCache[[]model.PRSummary]
	metaCache   *ttlCache[repoMeta]
	runCache    *ttlCache[model.Run]
	countCache  *ttlCache[model.RunCount]
	settings    *settingsCtl
	mcpClients  *mcpRegistry
	mcpSessions *mcpSessions
	chatOnce    sync.Once
	chatLimit   *limiter
	rotateMu    sync.Mutex
	tokenMu     sync.RWMutex
	ingestTok   string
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
		deps.Logger = slog.New(slog.NewJSONHandler(discard{}, nil))
	}
	if deps.UI == nil {
		deps.UI = web.FS()
	}
	if opt.Mode == "" {
		opt.Mode = ModeLocal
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
		repos:       newAllowlist(allowedPatterns(opt)),
		ui:          &staticHandler{fsys: deps.UI},
		limiter:     newLimiter(10, 20, deps.Now),
		authLimit:   newLimiter(authRate, authBurst, deps.Now),
		denyLimiter: newLimiter(denyAuditRate, denyAuditBurst, deps.Now),
		prefLimit:   newLimiter(preferencesRate, preferencesBurst, deps.Now),
		metrics:     newMetrics(),
		log:         deps.Logger,
		now:         deps.Now,
		prList:      newTTLCache[[]model.PRSummary](apiCacheTTL, deps.Now),
		metaCache:   newTTLCache[repoMeta](apiCacheTTL, deps.Now),
		runCache:    newTTLCache[model.Run](runCacheTTL, deps.Now),
		countCache:  newTTLCache[model.RunCount](runCountTTL, deps.Now),
		mcpClients:  newMCPRegistry(deps.Now),
		ingestTok:   opt.IngestToken,
	}
	s.discoverScope = newAllowlist(opt.Repos)
	s.deliveries, s.mcpSessions = s.stateStores()
	s.settings = newSettingsCtl(deps.Settings, s.now)
	if deps.Export != nil {
		deps.Export.SetRates(func() map[string]int { return s.ciRates(context.Background()) })
		deps.Export.SetInFlight(s.inFlight)
	}
	if opt.Retention != nil {
		opt.Retention.audit = s.audit
	}
	if opt.AccessToken != "" {
		s.gate = newAccessGate(opt.AccessToken, opt.SecureCookies)
	}
	return s
}

func (s *Server) stateStores() (state.Deliveries, *mcpSessions) {
	st := s.opt.State
	if st == nil && s.opt.Auth != nil {
		s.opt.Auth.init()
		st = s.opt.Auth.State
	}
	if st == nil {
		st = state.NewMemory()
	}
	return st.Deliveries, newMCPSessions(st.MCP, s.now, s.log)
}

func (s *Server) admitRepo(repo string) { s.repos.add(repo) }

func (s *Server) revokeRepo(repo string) { s.repos.remove(repo) }

func allowedPatterns(opt Options) []string {
	if !opt.LocalRuns {
		return opt.Repos
	}
	return append(append([]string(nil), opt.Repos...), "local/*")
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// Handler returns the full HTTP handler with security headers, guards and metrics applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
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
	mux.HandleFunc("GET /api/retention", s.handleRetention)
	mux.HandleFunc("GET /api/stream", s.handleStream)
	mux.HandleFunc("POST /api/webhook", s.handleWebhook)
	mux.HandleFunc("POST /api/ingest", s.handleIngest)
	s.registerSettings(mux)
	s.registerPreferences(mux)
	s.mountMCP(mux)
	s.mountAssistant(mux)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	if s.opt.Auth != nil {
		mux.HandleFunc("GET /auth/login", s.handleLogin)
		mux.HandleFunc("GET /auth/login/{provider}", s.handleLogin)
		mux.HandleFunc("GET /auth/callback", s.handleCallback)
		mux.HandleFunc("GET /auth/callback/{provider}", s.handleCallback)
		mux.HandleFunc("POST /auth/logout", s.handleLogout)
		s.governanceRoutes(mux)
		s.mountAI(mux)
		s.mountAccess(mux)
		if s.opt.Auth.hasIDP() {
			mux.HandleFunc("GET /auth/link", s.handleLink)
			mux.HandleFunc("GET /auth/link/callback", s.handleLinkCallback)
		}
	}
	if s.opt.SCIMToken != "" && s.opt.Auth != nil {
		mux.HandleFunc("DELETE /scim/v2/Users/{id}", s.handleSCIMDelete)
	}
	mux.Handle("GET /", s.ui)
	h := methodProblems(mux)
	if s.gate != nil {
		h = s.gate.wrap(h)
	}
	if s.opt.HostPort != "" {
		h = hostGuard(s.opt.HostPort, h)
	}
	if s.opt.LocalRuns {
		h = normalizeLocalRepo(h)
	}
	h = s.csrfGuard(h)
	h = s.limitAuth(h)
	h = s.instrument(h)
	h = withCookieSlot(h)
	return withRequestID(s.withRequestMeta(s.secureHeaders(h)))
}

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

func validRepo(repo string) bool {
	if len(repo) > 140 || !repoPattern.MatchString(repo) {
		return false
	}
	owner, name, _ := strings.Cut(repo, "/")
	return owner != "." && owner != ".." && name != "." && name != ".."
}

type allowlist struct {
	mu     *sync.RWMutex
	exact  map[string]struct{}
	owners map[string]struct{}
}

func newAllowlist(patterns []string) allowlist {
	a := allowlist{mu: &sync.RWMutex{}, exact: map[string]struct{}{}, owners: map[string]struct{}{}}
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if owner, ok := strings.CutSuffix(p, "/*"); ok {
			a.owners[owner] = struct{}{}
			continue
		}
		a.exact[p] = struct{}{}
	}
	return a
}

func (a allowlist) add(repo string) {
	a.mu.Lock()
	a.exact[strings.ToLower(repo)] = struct{}{}
	a.mu.Unlock()
}

func (a allowlist) remove(repo string) {
	a.mu.Lock()
	delete(a.exact, strings.ToLower(repo))
	a.mu.Unlock()
}

func (a allowlist) allows(repo string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	repo = strings.ToLower(repo)
	if _, ok := a.exact[repo]; ok {
		return true
	}
	owner, _, _ := strings.Cut(repo, "/")
	_, ok := a.owners[owner]
	return ok
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
