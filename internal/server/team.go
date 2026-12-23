package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/platform"
	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/reach"
	"github.com/versatile-sh/mitoshi/internal/sampler"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/platformrt"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/retention"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/settings"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/trail"
	"github.com/versatile-sh/mitoshi/web"
)

const expandEvery = 15 * time.Second

func newLogger(w io.Writer) *slog.Logger {
	return slog.New(ahead.Quiet(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})))
}

type rotating struct {
	token  func(ctx context.Context) (string, error)
	apiURL string
	app    *github.AppTokens
	gov    *github.Governor
	bind   func(c *github.Client)

	mu      sync.Mutex
	cur     string
	client  *github.Client
	source  *github.DiagSource
	samples model.SampleSource
	prs     model.PRSource
	readers func() model.ReportReaders
	knows   func(ctx context.Context, repo, sha string) []model.Run
}

func (r *rotating) setKnown(runs func(ctx context.Context, repo, sha string) []model.Run) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.knows = runs
	if r.client != nil {
		r.client.Knows(runs)
	}
}

func (r *rotating) setReaders(now func() model.ReportReaders) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.readers = now
	if r.source != nil {
		r.source.SetReaders(now)
	}
}

func (r *rotating) get(ctx context.Context) (*github.DiagSource, model.SampleSource, error) {
	t, err := r.token(ctx)
	if err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if t != r.cur || r.client == nil {
		old := r.client
		r.cur = t
		r.client = github.NewClient(t, r.apiURL)
		r.client.SetGovernor(r.gov)
		r.client.Knows(r.knows)
		if r.bind != nil {
			r.bind(r.client)
		}
		if old != nil {
			r.client.Inherit(old)
		}
		r.source = github.NewDiagSource(github.NewSource(r.client), r.client, r.app)
		r.source.SetReaders(r.readers)
		r.samples = sampler.GitHubSamples(r.client)
		r.prs = github.NewPRSource(r.client)
	}
	return r.source, r.samples, nil
}

func (r *rotating) of(ctx context.Context, repo string) (*github.DiagSource, model.SampleSource, error) {
	if err := reach.Repo(ctx, repo); err != nil {
		return nil, nil, err
	}
	return r.get(ctx)
}

func (r *rotating) prSource(ctx context.Context, repo string) (model.PRSource, error) {
	if _, _, err := r.of(ctx, repo); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prs, nil
}

func (r *rotating) PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return nil, err
	}
	return p.PullRequests(ctx, repo, state, limit)
}

func (r *rotating) PullRequestsPage(ctx context.Context, repo, state string, limit int, cursor string) (model.PRPage, error) {
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return model.PRPage{}, err
	}
	if ps, ok := p.(model.PRPageSource); ok {
		return ps.PullRequestsPage(ctx, repo, state, limit, cursor)
	}
	prs, err := p.PullRequests(ctx, repo, state, limit)
	return model.PRPage{PRs: prs}, err
}

func (r *rotating) PRCounts(ctx context.Context, repo string) (model.PRCounts, error) {
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return model.PRCounts{}, err
	}
	cs, ok := p.(model.PRCountSource)
	if !ok {
		return model.PRCounts{}, errors.New("pull request counts unavailable")
	}
	return cs.PRCounts(ctx, repo)
}

func (r *rotating) PullRequest(ctx context.Context, repo string, number int) (model.PRSummary, error) {
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return model.PRSummary{}, err
	}
	return p.PullRequest(ctx, repo, number)
}

func (r *rotating) Checks(ctx context.Context, repo, sha, base string) ([]model.Check, error) {
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return nil, err
	}
	return p.Checks(ctx, repo, sha, base)
}

func (r *rotating) OpenPRCount(ctx context.Context, repo string) (int, error) {
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return 0, err
	}
	return p.OpenPRCount(ctx, repo)
}

func (r *rotating) DefaultBranch(ctx context.Context, repo string) (string, error) {
	p, err := r.prSource(ctx, repo)
	if err != nil {
		return "", err
	}
	return p.DefaultBranch(ctx, repo)
}

func (r *rotating) WorkflowJobs(ctx context.Context, run model.Run) ([]model.WorkflowJob, error) {
	src, _, err := r.of(ctx, run.Repo)
	if err != nil {
		return nil, err
	}
	return src.WorkflowJobs(ctx, run)
}

func (r *rotating) HasWorkflows(ctx context.Context, repo string) (bool, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return false, err
	}
	return src.HasWorkflows(ctx, repo)
}

func (r *rotating) PushedAt(ctx context.Context, repo string) (time.Time, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return time.Time{}, err
	}
	return src.PushedAt(ctx, repo)
}

func (r *rotating) rate() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.client == nil {
		return -1
	}
	return r.client.RateRemaining()
}

func (r *rotating) apiClient(ctx context.Context) (*github.Client, error) {
	if _, _, err := r.get(ctx); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.client, nil
}

func (r *rotating) tried() []github.ReadTried {
	r.mu.Lock()
	c := r.client
	r.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.Tried()
}

func (r *rotating) outdated(repo string) {
	r.mu.Lock()
	c := r.client
	r.mu.Unlock()
	if c != nil {
		c.Outdated(repo)
	}
}

func (r *rotating) heard(h github.Hook) {
	r.mu.Lock()
	c := r.client
	r.mu.Unlock()
	if c != nil {
		c.Heard(h)
	}
}

func (r *rotating) Provider() string { return "github" }

func (r *rotating) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, err
	}
	return src.ListRuns(ctx, repo, opt)
}

func (r *rotating) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.RunCount{}, err
	}
	return src.CountRuns(ctx, repo, since)
}

func (r *rotating) Runners(ctx context.Context, repo string) ([]model.RunnerInfo, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, err
	}
	return src.Runners(ctx, repo)
}

func (r *rotating) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.Run{}, err
	}
	return src.GetRun(ctx, repo, id, attempt)
}

func (r *rotating) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	src, _, err := r.of(ctx, run.Repo)
	if err != nil {
		return nil, err
	}
	return src.History(ctx, run, n)
}

func (r *rotating) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.JobLog{}, err
	}
	return src.JobLog(ctx, repo, jobID, completed)
}

func (r *rotating) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, err
	}
	return src.Annotations(ctx, repo, jobID)
}

func (r *rotating) RunArtifacts(ctx context.Context, repo string, runID int64) ([]model.Artifact, bool, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, false, err
	}
	return src.RunArtifacts(ctx, repo, runID)
}

func (r *rotating) CheckSuites(ctx context.Context, repo, sha string) ([]model.CheckSuite, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, err
	}
	return src.CheckSuites(ctx, repo, sha)
}

func (r *rotating) Deliveries(ctx context.Context, from, to time.Time) ([]model.DeliveryIssue, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return nil, err
	}
	return src.Deliveries(ctx, from, to)
}

func (r *rotating) Samples(ctx context.Context, run model.Run) (map[int64][]model.Sample, error) {
	_, smp, err := r.of(ctx, run.Repo)
	if err != nil {
		return nil, err
	}
	return smp.Samples(ctx, run)
}

func expandRepos(ctx context.Context, c *github.Client, patterns []string) ([]string, error) {
	al := httpx.NewAllowlist(patterns)
	var out []string
	for _, p := range patterns {
		if !strings.HasSuffix(p, "/*") {
			out = append(out, p)
		}
	}
	if len(al.Owners) == 0 {
		return out, nil
	}
	for page := 1; page <= 10; page++ {
		var doc struct {
			Repositories []struct {
				FullName string `json:"full_name"`
			} `json:"repositories"`
		}
		if err := c.GetJSON(ctx, fmt.Sprintf("/installation/repositories?per_page=100&page=%d", page), &doc); err != nil {
			return out, err
		}
		for _, r := range doc.Repositories {
			if _, ok := al.Exact[strings.ToLower(r.FullName)]; ok {
				continue
			}
			if al.Allows(r.FullName) {
				out = append(out, r.FullName)
			}
		}
		if len(doc.Repositories) < 100 {
			break
		}
	}
	return out, nil
}

const allowPrivilegedDBEnv = "MITOSHI_ALLOW_PRIVILEGED_DB"

func newIdentity(ctx context.Context, cfg srvconfig.Config, secrets srvconfig.Secrets, policy *rbac.Policy, authn *auth.Auth, bindings settings.Store) error {
	if cfg.Identity.Provider == "oidc" {
		authn.IDP = oidc.New(cfg.IdentityProvider(), secrets.IDPSecret, cfg.PublicURL)
		if policy != nil {
			authn.StaticLinks = policy.Links
		}
	}
	if len(cfg.Auth.Providers) > 0 {
		authn.IDPs = map[string]auth.IdentityProvider{}
		for _, p := range cfg.Auth.Providers {
			authn.Providers = append(authn.Providers, p.Info())
			if !p.IsOIDC() {
				authn.Scope = strings.Join(p.Scopes, " ")
				continue
			}
			authn.IDPs[p.ID] = oidc.New(p, secrets.Providers[p.ID], cfg.PublicURL)
		}
	}
	stored, err := storedBindings(ctx, bindings)
	if err != nil {
		return err
	}
	if cfg.Auth.Enforced() || stored {
		var store *rbac.BindingStore
		if bindings != nil {
			store, err = rbac.NewBindingStoreOn(ctx, cfg.Auth.Bindings, bindings)
		} else {
			store, err = rbac.NewBindingStore(cfg.Auth.Bindings, cfg.Auth.BindingsFile)
		}
		if err != nil {
			return err
		}
		authn.Bindings = store
		authn.Membership = auth.GitHubMembership(authn.NewClient)
		if !strings.Contains(authn.Scope, "read:org") {
			authn.Scope = strings.TrimSpace(authn.Scope + " read:org")
		}
	}
	authn.Device = &auth.DeviceFlow{ClientID: cfg.GitHub.ClientID, WebBase: authn.WebBase, Scope: authn.Scope, Store: authn.State.Devices}
	return nil
}

func applySimpleAccess(cfg srvconfig.Config, authn *auth.Auth, policy *rbac.Policy) *rbac.Policy {
	if policy != nil || authn.Bindings != nil || !cfg.SimpleAccess() {
		return policy
	}
	authn.Implicit = cfg.AccessGrants
	return rbac.BindingsPolicy()
}

func storedBindings(ctx context.Context, st settings.Store) (bool, error) {
	if st == nil {
		return false, nil
	}
	_, ok, err := st.Get(ctx, settings.GlobalScope, settings.KeyBindings)
	return ok, err
}

type platformState struct {
	stores   *state.Stores
	settings settings.Store
}

func openPlatformState(ctx context.Context, cfg srvconfig.Config, secrets srvconfig.Secrets, st model.Store, rt *platform.Runtime) (platformState, error) {
	out := platformState{stores: state.NewMemory()}
	pool, isPostgres := store.PostgresPool(st)
	if cfg.Platform.SharedState() {
		if !isPostgres {
			return out, errors.New("platform.mode ha needs a postgres:// store")
		}
		sealer, err := state.NewRingSealer(secrets.Session.Keys)
		if err != nil {
			return out, err
		}
		if rt == nil || rt.Bus == nil {
			return out, errors.New("platform.mode ha needs platform.bus.enabled")
		}
		notifier := state.NewBusNotifier(ctx, rt.Bus)
		out.stores = state.NewPostgres(pool, sealer, notifier)
		out.stores.Sessions = state.NewCachedSessions(out.stores.Sessions, notifier, state.SessionCacheTTL, time.Now)
	}
	if cfg.Platform.SettingsInDatabase() {
		if !isPostgres {
			return out, errors.New("platform.settings database needs a postgres:// store")
		}
		out.settings = settings.WithValidation(settings.NewPostgres(pool), settingsapi.Validators(os.Getenv))
	}
	return out, nil
}

const orgScopeRefresh = 30 * time.Second

// MainServer runs the team server with webhooks, storage and access control.
func MainServer(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("server", "", "The server of a team: people sign in with GitHub and see the repositories that they can read there.").
		Example("mitoshi server --config mitoshi.yaml --setup", "the first time: create its GitHub App").
		Example("mitoshi server --config mitoshi.yaml", "start it")
	path := fs.String("config", "", "configuration `file`, YAML or JSON")
	setupMode := fs.Bool("setup", false, "create the GitHub App of the server and store its credentials")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	if wrong := fs.Missing("config"); wrong != "" {
		return fs.Misuse(stderr, wrong)
	}
	if _, err := os.Stat(*path); errors.Is(err, os.ErrNotExist) {
		text := withoutConfig(*path, inContainer())
		if cli.Near(*path) != "" {
			text = "config: " + cli.Unread(*path, err).Error()
		}
		say(stderr, "mitoshi:", text)
		return 2
	}
	if *setupMode || firstRun(*path) {
		return runSetup(ctx, *path, *setupMode, stderr)
	}
	cfg, err := srvconfig.LoadConfig(*path)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	secrets, err := cfg.Resolve(os.Getenv)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	proxies, _ := cfg.Prefixes()
	log := newLogger(stderr)
	secrets.OnError(func(err error) {
		log.Warn("a changed secret file could not be used; the last good value stays", "err", err.Error())
	})
	var aiProviders *provider.Set
	if cfg.AI.Enabled {
		set, err := srvconfig.BuildAIProviders(cfg.AI, os.Getenv, log)
		if err != nil {
			say(stderr, "mitoshi:", err)
			return 2
		}
		aiProviders = set
	}
	storeOpts := cfg.Platform.Postgres.StoreOptions()
	storeOpts.Vector = cfg.AI.Enabled && cfg.AI.Retrieval.Embeddings.Enabled
	st, err := store.OpenWith(cfg.Store, storeOpts)
	if err != nil {
		say(stderr, "mitoshi: store:", err)
		return 1
	}
	defer func() { _ = st.Close() }()
	if err := store.CheckIsolation(ctx, st); err != nil && os.Getenv(allowPrivilegedDBEnv) != "1" {
		say(stderr, "mitoshi: store:", err)
		return 1
	}
	pulse := newPulse(st, log)
	if err := pulse.Beat(ctx); err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	pool, _ := store.PostgresPool(st)
	rt := platform.Open(pool, cfg.Platform.RuntimeConfig(func(role leader.Role, err error) {
		log.Warn("leader duty failed", "role", string(role), "err", err.Error())
	}))
	defer rt.Close()
	var aiChats conv.Store
	if aiProviders != nil {
		if aiChats, err = store.Conversations(st); err != nil {
			say(stderr, "mitoshi: assistant store:", err)
			return 1
		}
	}
	src, err := teamSource(ctx, cfg)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	board, looks := trail.New(time.Now), live.NewLooks()
	src.bind = func(c *github.Client) {
		c.Bind(ctx)
		c.OnChecked(board.Checked)
	}
	client, err := src.apiClient(ctx)
	if err != nil {
		say(stderr, "mitoshi: github:", err)
		return 1
	}
	repos, err := expandRepos(ctx, client, cfg.Repos)
	if err != nil {
		log.Warn("repository wildcards not fully expanded", "err", err.Error())
	}
	var jobs queue.Queue
	if rt != nil {
		jobs = rt.Queue
	}
	platform, err := platformrt.New(ctx, cfg, st, jobs, os.Getenv, func(string) (sources.DiagSource, bool) { return src, true }, log)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	var retr *platformrt.RetrievalRuntime
	if aiProviders != nil {
		if rs, ok := store.Retrieval(st); ok {
			if retr, err = platformrt.NewRetrieval(cfg.AI, aiProviders, rs, jobs, log); err != nil {
				say(stderr, "mitoshi:", err)
				return 2
			}
			if platform != nil {
				platform.AfterIngest = retr.AfterIngest
			}
		}
	}
	rt.Start(ctx)
	retr.EnqueueFanout(ctx)
	ps, err := openPlatformState(ctx, cfg, secrets, st, rt)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	act, err := loadActions(ctx, cfg.ActionsConfig, ".", extensionsPlace{team: true, store: ps.settings}, stderr)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	defer act.close()
	src.setReaders(act.readers)
	ctx, reread, stop := hangups(ctx)
	defer stop()
	fileCfg := act.cfg
	var settingsVersions map[string]int
	if ps.settings != nil {
		if settingsVersions, err = act.useStored(ctx, ps.settings); err != nil {
			say(stderr, "mitoshi: settings:", err)
			return 2
		}
	}
	shared, runSrc, err := openSharedRuns(cfg, st, rt, src)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	eng := engine.New(runSrc, src)
	eng.Store = st
	if err := act.configure(eng); err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	browser := act.browserTests(e2e.Config{Source: runSrc, Store: st, Log: log, PublicURL: cfg.PublicURL}, cfg.Store)
	defer browser.Close()
	poller := live.New(intake.WithTuning(live.Options{Repos: repos, Source: runSrc, Engine: eng, Remaining: src.rate, Budget: src.gov, Settler: act.settler, OnSettled: act.settled(eng), OnCompleted: platform.Completed(browser.Completed(nil)), Shared: shared, OnChecked: board.Checked, Heard: src.heard, Looks: looks}, act.cfg.Polling))
	hub := fleet.New(poller, repos, func(repo string) fleet.PollerHub {
		e := engine.New(runSrc, src)
		e.Store = st
		_ = act.configure(e)
		return live.New(live.Options{Repos: []string{repo}, Source: runSrc, Engine: e, Budget: src.gov, Settler: act.settler, OnSettled: act.settled(e), OnCompleted: platform.Completed(browser.Completed(nil)), Shared: shared, OnChecked: board.Checked, Heard: src.heard, Looks: looks})
	})
	src.setKnown(hub.CommitRuns)
	secure := strings.HasPrefix(cfg.PublicURL, "https://") || cfg.TLSCert != ""
	authn := &auth.Auth{
		Keys: secrets.Session, ClientID: cfg.GitHub.ClientID, ClientSecret: secrets.ClientSecret,
		PublicURL: cfg.PublicURL, WebBase: github.WebOf(cfg.GitHub.APIURL), Secure: secure,
		SessionTTL: cfg.Session.TTL(), IdleTimeout: cfg.Session.Idle(), State: ps.stores, Log: log,
		NewClient: func(token string) core.RepoReader {
			c := github.NewClient(token, cfg.GitHub.APIURL)
			c.Strict()
			return c
		},
	}
	policy, err := cfg.LoadedPolicy()
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	sweeper := retention.NewSweeper(st, cfg.Retention, cfg.Store != "memory", log, time.Now)
	sweeper.SetLogsPersisted(platform != nil && platform.Logs != nil)
	if err := newIdentity(ctx, cfg, secrets, policy, authn, ps.settings); err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	if policy == nil && authn.Bindings != nil {
		policy = rbac.BindingsPolicy()
	}
	if cfg.GitHub.AppID != 0 {
		authn.AppReader = func(ctx context.Context) (core.RepoReader, error) { return src.apiClient(ctx) }
	}
	if authn.Bindings != nil {
		for _, bad := range cfg.OpenedProblems(authn.Bindings.List()) {
			log.Warn("a repository stays closed to people without a GitHub account", "why", bad.Error())
		}
	}
	policy = applySimpleAccess(cfg, authn, policy)
	opt := Options{
		Mode: core.ModeServer, Repos: cfg.Repos, WebhookSecret: secrets.Webhook, PublicURL: cfg.PublicURL, Auth: authn,
		OIDC:           &oidc.OIDCVerifier{Issuer: cfg.OIDC.Issuer, Audience: cfg.OIDC.Audience, Log: log},
		TrustedProxies: proxies, SecureCookies: secure, Policy: policy, SCIMToken: secrets.SCIMToken, SCIMRoles: cfg.SCIM().GroupRoles, SCIMProvider: cfg.SCIM().Provider, Current: act.current, Extensions: act.ext.host.Current, Retention: sweeper,
		AI: core.AIOptions{Operator: cfg.AI, Providers: aiProviders, Chats: aiChats}, State: ps.stores, Org: strings.Join(cfg.Org, ","), TokenDefaultTTL: cfg.Tokens.Default(), TokenMaxTTL: cfg.Tokens.Max(), GitHubWrite: cfg.GitHub.Actions.Write, GitHubApprove: cfg.GitHub.Actions.Approve, GitHubApp: cfg.GitHub.AppID != 0, GitHubWeb: otherGitHub(cfg.GitHub.APIURL),
	}
	if ps.settings != nil {
		opt.AI.Store = settings.AIPolicy(ps.settings, guard.ActorFrom)
	}
	if retr != nil {
		opt.AI.Retrieval = retr.Searcher
	}
	if policy != nil {
		opt.Authz = &guard.PolicyAuthorizer{Auth: authn, Policy: policy}
	}
	hooks := &settingsapi.Hooks{
		Path: cfg.ActionsConfig, Env: os.Getenv, Config: act.cfg,
		Reconfigure: act.reconfigure,
		Open:        act.from.Open, Accept: act.from.Accept, File: fileCfg, StartOnly: startOnly(*path),
		Applied: func(c *config.Config) {
			tuning := intake.Tuning(c.Polling)
			poller.SetTuning(tuning)
			hub.SetTuning(tuning)
		},
		TokenSource: sources.TokenSourceOf(os.Getenv, true),
		Probe: func(ctx context.Context) (settingsapi.TokenProbe, error) {
			c, err := src.apiClient(ctx)
			if err != nil {
				return settingsapi.TokenProbe{}, err
			}
			return settingsapi.GitHubProbe(c)(ctx)
		},
		Tried:      src.tried,
		StoreDSN:   cfg.Store,
		Retention:  sweeper,
		Extensions: act.extensionHooks(ps.stores.Notify),
		Alerting:   settingsapi.Alerting{Sinks: act.n, Variables: func() []string { return settingsapi.SinkVariables(os.Environ()) }},
	}
	if cfg.GitHub.AppID != 0 {
		hooks.TokenSource = "app"
		hooks.App = &settingsapi.AppInfo{AppID: cfg.GitHub.AppID, InstallationID: cfg.GitHub.InstallationID}
	}
	if ps.settings != nil {
		hooks.Store, hooks.Base, hooks.Versions, hooks.Notify = ps.settings, fileCfg, settingsVersions, ps.stores.Notify
	} else if cfg.ActionsConfig == "" && act.cfg.Path == "" {
		hooks.ManagedReason = "the team server is configured by its server config file; set actions_config to a writable file to edit detectors here"
	}
	var identity func(context.Context, string) fleet.IdentityView
	if cfg.GitHub.AppID != 0 {
		identity = fleet.TeamIdentity(cfg.GitHub.AppID, src.rate)
	}
	var teamFind *fleet.TeamDiscovery
	var orgScope *orgscope.Scope
	if cfg.Discover.On() {
		hub.SetIntervals(fleet.TeamFast, fleet.TeamSlow)
		hub.SetBudget(cfg.Discover.Budget())
		teamFind = &fleet.TeamDiscovery{
			Finder: discover.New(discover.Options{Orgs: cfg.Discover.Orgs, Max: cfg.Discover.MaxRepos, Recheck: fleet.IsAuthLost}),
			List: func(token string) discover.ListFunc {
				c := github.NewClient(token, cfg.GitHub.APIURL)
				c.Strict()
				return fleet.ViewerList(c)
			},
			Follow:   hub.Add,
			Push:     hub.NotePush,
			Unfollow: hub.Remove,
		}
	}
	if teamFind != nil {
		var backend settings.Store = settings.NewMemory(time.Now)
		if ps.settings != nil {
			backend = ps.settings
		}
		scope := orgscope.New(backend, teamFind.Finder, teamFind.Rescope)
		if err := scope.Load(ctx); err != nil {
			log.Warn("organization scope not loaded", "err", err.Error())
		}
		orgScope = scope
		hooks.OrgScope, hooks.OrgPersisted = scope, ps.settings != nil
		hooks.OrgPinnedBy = "discover.orgs in the server config"
		hooks.OrgOwners = func(r *http.Request, sess *auth.Session) (discover.Owners, error) {
			if sess == nil || sess.Token() == "" {
				return discover.Owners{}, errors.New("no GitHub session")
			}
			c := github.NewClient(sess.Token(), cfg.GitHub.APIURL)
			c.Strict()
			return teamFind.Finder.Owners(r.Context(), "team:"+strings.ToLower(sess.Login()), fleet.ViewerList(c))
		}
	}
	streams, err := auditStreams(cfg, secrets, st, log)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	follows := newFollows(followParts{store: st, hub: hub, sinks: act.n, budget: src.gov, left: src.rate, base: strings.TrimRight(cfg.PublicURL, "/"), shared: shared != nil, zone: time.UTC, log: log})
	srv := New(Deps{
		AuditStreams: streams, Follows: follows,
		Hub: hub, Store: st, Source: runSrc, Samples: src, RateRemaining: src.rate, Export: act.x, Branches: act.branches, Logger: log, ExtraRepos: hub.Repos, E2E: browser,
		PRs: src, Workflows: src, Settings: hooks, Identity: identity, Platform: platform, PlatformMetrics: func(w io.Writer) { rt.WriteMetrics(w); streams.WriteMetrics(w); pulse.WriteMetrics(w) }, Discover: teamFind, HookClient: src.apiClient,
		UserClient: func(token string) *github.Client { return github.NewClient(token, cfg.GitHub.APIURL) },
		Answers:    board, Outdated: src.outdated, Heard: src.heard,
	}, opt)
	if retr != nil {
		retr.SetPolicy(srv.aiH.AIStore())
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	say(stdout, "mitoshi server listening on", ln.Addr().String())
	if !web.HasDashboard() {
		log.Warn("this binary was built without the dashboard", "see", cfg.PublicURL)
	}
	go pulse.Run(ctx, func(err error) { log.Warn("the sign of life in the database was not written", "err", err.Error()) })
	go ps.stores.Run(ctx, time.Now, func(err error) { log.Warn("state sweep failed", "err", err.Error()) })
	if orgScope != nil && ps.settings != nil {
		go orgScope.Run(ctx, orgScopeRefresh, func(err error) { log.Warn("organization scope reload failed", "err", err.Error()) })
	}
	go srv.followConfig(ctx, act, reread)
	go act.followSwitches(ctx, ps.stores.Notify, func(err error) { log.Warn("the switches of the extensions were not read", "err", err.Error()) })
	go srv.settings.Watch(ctx, func(err error) { log.Warn("settings reload failed", "err", err.Error()) })
	if authn.Bindings != nil {
		go authn.Bindings.Watch(ctx, ps.stores.Notify, func(err error) { log.Warn("bindings reload failed", "err", err.Error()) })
	}
	if shared != nil {
		go func() { _ = shared.Run(ctx) }()
		go func() {
			_ = rt.Elector.Run(ctx, leader.Poller, func(lctx context.Context) error {
				shared.Elected(lctx)
				var wg sync.WaitGroup
				wg.Go(func() { _ = poller.Run(lctx) })
				wg.Go(func() { hub.Run(lctx) })
				wg.Go(func() { follows.Run(lctx) })
				wg.Wait()
				return nil
			})
		}()
	} else {
		go func() { _ = poller.Run(ctx) }()
		go hub.Run(ctx)
		defer runFollows(ctx, follows)()
	}
	go browser.Work(ctx)
	go act.settler.Run(ctx)
	go srv.LearnDefaultBranches(ctx)
	fleet.Follow(ctx, expandEvery, func(ctx context.Context) ([]string, error) {
		c, err := src.apiClient(ctx)
		if err != nil {
			return nil, err
		}
		return expandRepos(ctx, c, cfg.Repos)
	}, hub.Add, log)
	go sweeper.Run(ctx)
	go runAuditStreams(ctx, rt, streams)
	go platform.Run(ctx)
	srv.StartAssistantSweeper(ctx)
	if err := serveHTTP(ctx, srv.Handler(), ln, cfg.TLSCert, cfg.TLSKey, srv.Drain); err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	return 0
}

func teamSource(ctx context.Context, cfg srvconfig.Config) (*rotating, error) {
	g := cfg.GitHub
	if g.AppID != 0 {
		pem, err := os.ReadFile(g.PrivateKeyFile)
		if err != nil {
			return nil, fmt.Errorf("github app key: %w", err)
		}
		install := g.InstallationID
		if install == 0 {
			if install, err = installationOfOrg(ctx, g, pem, cfg.Org); err != nil {
				return nil, err
			}
		}
		app := &github.AppTokens{AppID: g.AppID, PrivateKeyPEM: pem, InstallationID: install, APIURL: g.APIURL}
		return &rotating{token: app.Token, apiURL: g.APIURL, app: app, gov: github.NewGovernor(g.BudgetPercent, nil)}, nil
	}
	t, err := github.Token(ctx, g.APIURL)
	if err != nil {
		return nil, fmt.Errorf("no GitHub App configured and no token found")
	}
	return &rotating{token: func(context.Context) (string, error) { return t, nil }, apiURL: g.APIURL, gov: github.NewGovernor(g.BudgetPercent, nil)}, nil
}

func installationOfOrg(ctx context.Context, g srvconfig.GitHubConfig, pem []byte, orgs []string) (int64, error) {
	if len(orgs) == 0 {
		return 0, errors.New("github.installation_id is not set and no org names where the app is installed")
	}
	tokens, err := github.NewOrgTokens(github.AppCredentials{AppID: g.AppID, PrivateKeyPEM: pem}, g.APIURL)
	if err != nil {
		return 0, err
	}
	id, err := tokens.InstallationOf(ctx, strings.ToLower(orgs[0]))
	if errors.Is(err, github.ErrNoInstallation) {
		return 0, fmt.Errorf("the GitHub App is not installed on %s: install it on the organization, then restart", orgs[0])
	}
	return id, err
}

type sharedRotating struct {
	*rotating
	runs    model.Source
	counter model.RunCounter
}

func (s sharedRotating) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	return s.runs.ListRuns(ctx, repo, opt)
}

func (s sharedRotating) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	return s.runs.GetRun(ctx, repo, id, attempt)
}

func (s sharedRotating) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	return s.runs.History(ctx, run, n)
}

func (s sharedRotating) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	return s.counter.CountRuns(ctx, repo, since)
}

func openSharedRuns(cfg srvconfig.Config, st model.Store, rt *platform.Runtime, src *rotating) (*live.Shared, model.Source, error) {
	if !cfg.Platform.SharedState() {
		return nil, src, nil
	}
	runs, ok := st.(model.RevisionedRuns)
	counter, counts := st.(model.RunCounter)
	if !ok || !counts {
		return nil, nil, errors.New("platform.mode ha needs a postgres:// store that persists run revisions")
	}
	if rt == nil || rt.Bus == nil || rt.Elector == nil {
		return nil, nil, errors.New("platform.mode ha needs the bus and leader election")
	}
	shared := live.NewShared(runs, rt.Bus, func() bool { return rt.Elector.Leading(leader.Poller) })
	return shared, sharedRotating{rotating: src, runs: shared.Source(src, store.NewSource(runs, src.Provider())), counter: counter}, nil
}

func (r *rotating) E2EReport(ctx context.Context, run model.Run, globs []string) (model.E2ERecord, error) {
	src, _, err := r.of(ctx, run.Repo)
	if err != nil {
		return model.E2ERecord{}, err
	}
	return src.E2EReport(ctx, run, globs)
}

func (r *rotating) OpenArtifact(ctx context.Context, repo string, artifactID, size int64) (model.ArtifactFile, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return nil, err
	}
	return src.OpenArtifact(ctx, repo, artifactID, size)
}

var (
	_ model.E2ESource = (*rotating)(nil)
	_ model.E2ESource = sharedRotating{}
)

func (r *rotating) RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error) {
	src, _, err := r.of(ctx, repo)
	if err != nil {
		return model.RunTests{}, err
	}
	return src.RunTests(ctx, repo, runID, globs)
}
