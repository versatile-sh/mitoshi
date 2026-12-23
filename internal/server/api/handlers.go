// Package api serves the dashboard API: config, runs, samples, analysis, trends, overview, logs, findings, stats, tests, flaky tests and their quarantine, pull requests, graph, setup and alerting.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/flight"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/server/uireport"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

// Discovery reports how repositories are discovered for a session and adds the discovered ones to a repository list.
type Discovery interface {
	Mode(sess *auth.Session) string
	WithDiscovered(r *http.Request, all []string, org string) []string
}

// Settings is the slice of the settings controller the dashboard API reads.
type Settings interface {
	CanFollow() bool
	Followed() []string
	LiveDashboard() (config.Dashboard, bool)
	PreferencesAvailable() bool
	SharesDashboards() bool
	Alerting() settings.Alerting
	Deliveries() []notify.Delivery
}

type deps struct {
	Hub           core.Hub
	Store         model.Store
	LocalStore    model.Store
	Facts         model.Cache
	Source        model.Source
	Samples       model.SampleSource
	Branches      *model.BranchBook
	ExtraRepos    func() []string
	PRs           model.PRSource
	Workflows     model.WorkflowSource
	RateRemaining func() int
	Export        *export.Exporter
	GitHub        func(ctx context.Context) github.Status
	Identity      func(ctx context.Context, repo string) (name string, remaining *int)
	Logs          *logs.Service
	StoreLater    func(run model.Run, job model.Job, jl model.JobLog)
	Prices        func(ctx context.Context) (cost.Prices, int, error)
	Rediscover    func(ctx context.Context, pressed bool)
	Listing       func() bool
	FirstOwner    func() string
	LeftOut       func() int
	NotFollowed   func() int
}

type opt struct {
	Mode         string
	Repos        []string
	Actions      func() *config.Config
	Auth         *auth.Auth
	Retention    *retention.Sweeper
	LocalUser    string
	LocalRuns    bool
	OIDCEnabled  bool
	IngestToken  string
	AI           core.AIOptions
	Org          string
	GitHubWrite  bool
	GitHubReason string
	GitHubWeb    string
	Extensions   func() *extension.Set
}

// Config carries the collaborators of Handlers; Hub is required. Facts keeps what was read out of job logs, nil in memory only.
type Config struct {
	G             *guard.Guard
	Live          func(r *http.Request) (*auth.Session, bool)
	Discovery     Discovery
	Settings      Settings
	Repos         httpx.Allowlist
	Cache         *memo.Set
	Log           *slog.Logger
	Now           func() time.Time
	Hub           core.Hub
	Store         model.Store
	LocalStore    model.Store
	Facts         model.Cache
	Source        model.Source
	Samples       model.SampleSource
	Branches      *model.BranchBook
	ExtraRepos    func() []string
	PRs           model.PRSource
	Workflows     model.WorkflowSource
	RateRemaining func() int
	Export        *export.Exporter
	GitHub        func(ctx context.Context) github.Status
	Identity      func(ctx context.Context, repo string) (name string, remaining *int)
	Logs          *logs.Service
	StoreLater    func(run model.Run, job model.Job, jl model.JobLog)
	Prices        func(ctx context.Context) (cost.Prices, int, error)
	Rediscover    func(ctx context.Context, pressed bool)
	Listing       func() bool
	FirstOwner    func() string
	LeftOut       func() int
	NotFollowed   func() int
	E2E           *e2e.Service
	Mode          string
	OptRepos      []string
	Actions       func() *config.Config
	Auth          *auth.Auth
	Retention     *retention.Sweeper
	LocalUser     string
	LocalRuns     bool
	OIDCEnabled   bool
	OIDC          RunVerifier
	IngestToken   string
	AI            core.AIOptions
	Org           string
	GitHubActions bool
	GitHubReason  string
	GitHubWeb     string
	Scan          Scan
	Extensions    func() *extension.Set
}

// Handlers are the dashboard endpoints: reads, and the audited quarantine of flaky tests.
type Handlers struct {
	G           *guard.Guard
	deps        deps
	opt         opt
	repos       httpx.Allowlist
	cache       *memo.Set
	log         *slog.Logger
	now         func() time.Time
	live        func(r *http.Request) (*auth.Session, bool)
	discovery   Discovery
	settings    Settings
	started     time.Time
	oidc        RunVerifier
	timings     *httpx.Limiter
	media       *httpx.Limiter
	tries       *httpx.Limiter
	effects     chan struct{}
	replays     *httpx.Limiter
	e2e         *e2e.Service
	e2eCache    *memo.Cache[e2eOfRepo]
	e2eReads    flight.Group[e2eOfRepo]
	e2eRuns     *memo.Cache[model.E2ERunReport]
	ui          *uireport.Service
	uiCache     *memo.Cache[model.UIFleet]
	badges      *badgeReads
	tuning      *tuningReads
	loader      *loader[model.RunView]
	viewLoader  *loader[model.RunView]
	testLoader  *loader[runTests]
	facts       *loader[runFacts]
	runnerCache *memo.Cache[runnerList]
	testCache   *memo.Cache[model.RunTests]
	lightWait   time.Duration
	scan        Scan
	cardMu      sync.Mutex
	cardJobs    map[string]*overviewJob
	cardSem     chan struct{}
}

func (s *Handlers) actions() *config.Config {
	if s.opt.Actions == nil {
		return nil
	}
	return s.opt.Actions()
}

// New builds Handlers from cfg.
func New(cfg Config) *Handlers {
	h := &Handlers{
		G: cfg.G,
		deps: deps{
			Hub: cfg.Hub, Store: cfg.Store, LocalStore: cfg.LocalStore, Facts: cfg.Facts, Source: cfg.Source, Samples: cfg.Samples, Branches: cfg.Branches,
			ExtraRepos: cfg.ExtraRepos, PRs: cfg.PRs, Workflows: cfg.Workflows, RateRemaining: cfg.RateRemaining,
			Export: cfg.Export, GitHub: cfg.GitHub, Identity: cfg.Identity, Logs: cfg.Logs, StoreLater: cfg.StoreLater,
			Prices: cfg.Prices, Rediscover: cfg.Rediscover, Listing: cfg.Listing, FirstOwner: cfg.FirstOwner, LeftOut: cfg.LeftOut, NotFollowed: cfg.NotFollowed,
		},
		opt: opt{
			Mode: cfg.Mode, Repos: cfg.OptRepos, Actions: cfg.Actions, Auth: cfg.Auth, Retention: cfg.Retention,
			LocalUser: cfg.LocalUser, LocalRuns: cfg.LocalRuns, OIDCEnabled: cfg.OIDCEnabled, IngestToken: cfg.IngestToken, AI: cfg.AI, Org: cfg.Org, GitHubWrite: cfg.GitHubActions, GitHubReason: cfg.GitHubReason, GitHubWeb: cfg.GitHubWeb,
			Extensions: cfg.Extensions,
		},
		repos:     cfg.Repos,
		cache:     cfg.Cache,
		log:       cfg.Log,
		now:       cfg.Now,
		live:      cfg.Live,
		discovery: cfg.Discovery,
		settings:  cfg.Settings,
		started:   cfg.Now().UTC(),
		oidc:      cfg.OIDC,
		timings:   httpx.NewLimiter(1, 10, cfg.Now),
		media:     httpx.NewLimiter(e2eMediaRate, e2eMediaBurst, cfg.Now),
		tries:     httpx.NewLimiter(5, 20, cfg.Now),
		effects:   make(chan struct{}, effectAtOnce),
		replays:   httpx.NewLimiter(replayRate, replayBurst, cfg.Now),
		e2e:       cfg.E2E,
		lightWait: lightWait,
		scan:      cfg.Scan,
		cardJobs:  map[string]*overviewJob{},
		cardSem:   make(chan struct{}, overviewWorkers),
	}
	if h.e2e == nil {
		h.e2e = e2e.New(e2e.Config{Source: cfg.Source, Store: cfg.Store, Branches: cfg.Branches, Globs: func() []string { return h.actions().TestArtifactGlobs() }, Readers: func() string { return h.extensions().Digest() }, Media: func() bool { return h.actions().TestMedia() }, Log: cfg.Log, Now: cfg.Now})
	}
	h.e2eCache = memo.NewCache[e2eOfRepo](memo.APICacheTTL, cfg.Now).Within(keptBytes, sizeOfRepoE2E)
	h.e2eRuns = memo.NewCache[model.E2ERunReport](memo.APICacheTTL, cfg.Now).Within(keptBytes, sizeOfRunE2E)
	h.ui, h.uiCache = newUI(cfg, h.e2e), memo.NewCache[model.UIFleet](memo.APICacheTTL, cfg.Now)
	h.e2e.Then(h.ui.Keep)
	h.badges = newBadgeReads(cfg.Now)
	h.tuning = h.newTuningReads()
	h.runnerCache = memo.NewCache[runnerList](runnersTTL, cfg.Now)
	h.testCache = memo.NewCache[model.RunTests](testsTTL, cfg.Now).Within(keptBytes, sizeOfRunTests)
	h.loader = newLoader(cfg.Now, h.fetchRun, runViewTTL)
	h.viewLoader = newLoader(cfg.Now, func(ctx context.Context, ref scanRef) (model.RunView, error) {
		return cfg.Hub.View(ctx, ref.repo, ref.rs.ID, ref.rs.Attempt)
	}, runViewTTL)
	h.testLoader = newLoader(cfg.Now, h.scanOne, func(runTests) time.Duration { return testsTTL }).within(keptBytes, func(r runTests) int { return sizeOfRunTests(r.Tests) })
	h.facts = newLoader(cfg.Now, h.readFacts, factsTTL).ofHeld()
	return h
}

// Mount registers the dashboard read routes in their fixed order.
func (s *Handlers) Mount(mux httpx.Router) {
	if s.opt.Mode == core.ModeLocal {
		mux.HandleFunc("POST /api/refresh", s.Refresh)
	}
	mux.HandleFunc("GET /api/config", s.Config)
	mux.HandleFunc("GET /api/alerting", s.Alerting)
	mux.HandleFunc("GET /api/alerting/recent", s.RecentAlerts)
	mux.HandleFunc("GET /api/alerting/effect", s.AlertEffect)
	mux.HandleFunc("POST /api/alerting/effect", s.TryAlert)
	mux.HandleFunc("GET /api/panel", s.Panel)
	mux.HandleFunc("GET /api/runs", s.Runs)
	mux.HandleFunc("GET /api/fleet/runs", s.FleetRuns)
	mux.HandleFunc("GET /api/fleet/options", s.FleetOptions)
	mux.HandleFunc("GET /api/sync", s.Sync)
	mux.HandleFunc("GET /api/run", s.Run)
	mux.HandleFunc("GET /api/run/samples", s.Samples)
	mux.HandleFunc("GET /api/run/tests", s.RunTests)
	mux.HandleFunc("GET /api/run/e2e", s.RunE2E)
	mux.HandleFunc("GET /api/run/e2e/test", s.RunE2ETest)
	mux.HandleFunc("GET /api/run/e2e/tests", s.RunE2ETests)
	mux.HandleFunc("GET /api/run/e2e/causes", s.RunE2ECauses)
	mux.HandleFunc("GET /api/run/e2e/timeline", s.RunE2ETimeline)
	mux.HandleFunc("GET /api/run/e2e/compare", s.RunE2ECompare)
	mux.HandleFunc("GET /api/run/e2e/media", s.RunE2EMedia)
	mux.HandleFunc("GET /api/run/e2e/replay", s.RunE2EReplay)
	mux.HandleFunc("GET /api/run/e2e/replay/page", s.RunE2EReplayPage)
	mux.HandleFunc("GET /api/run/e2e/replay/frame", s.RunE2EReplayFrame)
	mux.HandleFunc("GET /api/run/e2e/replay/source", s.RunE2EReplaySource)
	mux.HandleFunc("GET /api/run/interface", s.RunInterface)
	mux.HandleFunc("GET /api/run/interface/view", s.RunInterfaceView)
	mux.HandleFunc("GET /api/run/a11y", s.RunA11y)
	mux.HandleFunc("GET /api/run/attempts", s.RunAttempts)
	mux.HandleFunc("GET /api/run/analysis", s.Analysis)
	mux.HandleFunc("GET /api/run/logs", s.Logs)
	mux.HandleFunc("GET /api/run/diagnosis", s.Diagnosis)
	mux.HandleFunc("GET /api/trends", s.Trends)
	mux.HandleFunc("GET /api/overview", s.Overview)
	mux.HandleFunc("GET /api/setup", s.Setup)
	mux.HandleFunc("GET /api/logs", s.LogSearch)
	mux.HandleFunc("GET /api/logs/around", s.LogsAround)
	mux.HandleFunc("GET /api/findings", s.Findings)
	mux.HandleFunc("GET /api/failures", s.Failures)
	mux.HandleFunc("POST /api/runs/read", s.ReadRuns)
	mux.HandleFunc("GET /api/stats", s.Stats)
	mux.HandleFunc("GET /api/queue", s.Queue)
	mux.HandleFunc("GET /api/cost", s.Cost)
	s.mountTuning(mux)
	mux.HandleFunc("GET /api/tests", s.Tests)
	mux.HandleFunc("GET /api/tests/timings", s.TestTimings)
	mux.HandleFunc("GET /api/tests/profile", s.TestProfile)
	mux.HandleFunc("GET /api/tests/history", s.TestHistory)
	mux.HandleFunc("GET /api/e2e", s.E2E)
	mux.HandleFunc("GET /api/e2e/suites", s.E2ESuites)
	mux.HandleFunc("GET /api/e2e/specs", s.E2ESpecs)
	mux.HandleFunc("GET /api/e2e/tests", s.E2ETests)
	mux.HandleFunc("GET /api/e2e/history", s.E2EHistory)
	mux.HandleFunc("GET /api/e2e/errors", s.E2EErrors)
	mux.HandleFunc("GET /api/e2e/errors/tests", s.E2EErrorTests)
	mux.HandleFunc("GET /api/interface", s.Interface)
	mux.HandleFunc("GET /api/flaky", s.Flaky)
	mux.HandleFunc("GET /api/flaky/history", s.FlakyHistory)
	mux.HandleFunc("GET /api/flaky/quarantine", s.QuarantineList)
	mux.HandleFunc("PUT /api/flaky/quarantine", s.QuarantinePut)
	mux.HandleFunc("DELETE /api/flaky/quarantine", s.QuarantineDelete)
	mux.HandleFunc("GET /api/prs", s.PRs)
	mux.HandleFunc("GET /api/prs/page", s.PRsPage)
	mux.HandleFunc("GET /api/prs/counts", s.PRCounts)
	mux.HandleFunc("GET /api/pr", s.PR)
	mux.HandleFunc("GET /api/pr/files", s.PRFiles)
	mux.HandleFunc("GET /api/pr/context", s.PRContext)
	mux.HandleFunc("GET /api/pr/runs", s.PRRuns)
	mux.HandleFunc("GET /api/pr/e2e", s.PRE2E)
	mux.HandleFunc("GET /api/pr/interface", s.PRInterface)
	mux.HandleFunc("GET /api/run/workflow", s.RunWorkflow)
	mux.HandleFunc("GET /api/repo/workflows", s.RepoWorkflows)
	mux.HandleFunc("GET /api/run/graph", s.Graph)
	mux.HandleFunc("GET /api/run/artifacts", s.RunArtifacts)
	mux.HandleFunc("GET /api/run/annotations", s.RunAnnotations)
	s.mountBadge(mux)
}

type diagSource = sources.DiagSource

func (s *Handlers) diagSource(repo string) (diagSource, bool) {
	return sources.DiagFor(s.deps.Source, repo)
}
