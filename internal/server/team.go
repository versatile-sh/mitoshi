package server

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ai/conv"
	"github.com/versatile-sh/mitoshi/internal/ai/provider"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform"
	"github.com/versatile-sh/mitoshi/internal/platform/leader"
	"github.com/versatile-sh/mitoshi/internal/platform/queue"
	"github.com/versatile-sh/mitoshi/internal/sampler"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const expandEvery = 15 * time.Second

func newLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

type rotating struct {
	token  func(ctx context.Context) (string, error)
	apiURL string
	app    *github.AppTokens

	mu      sync.Mutex
	cur     string
	client  *github.Client
	source  *github.DiagSource
	samples model.SampleSource
	prs     model.PRSource
}

func (r *rotating) get(ctx context.Context) (*github.DiagSource, model.SampleSource, error) {
	t, err := r.token(ctx)
	if err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if t != r.cur || r.client == nil {
		r.cur = t
		r.client = github.NewClient(t, r.apiURL)
		r.source = github.NewDiagSource(github.NewSource(r.client), r.client, r.app)
		r.samples = sampler.GitHubSamples(r.client)
		r.prs = github.NewPRSource(r.client)
	}
	return r.source, r.samples, nil
}

func (r *rotating) prSource(ctx context.Context) (model.PRSource, error) {
	if _, _, err := r.get(ctx); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prs, nil
}

func (r *rotating) PullRequests(ctx context.Context, repo, state string, limit int) ([]model.PRSummary, error) {
	p, err := r.prSource(ctx)
	if err != nil {
		return nil, err
	}
	return p.PullRequests(ctx, repo, state, limit)
}

func (r *rotating) PullRequest(ctx context.Context, repo string, number int) (model.PRSummary, error) {
	p, err := r.prSource(ctx)
	if err != nil {
		return model.PRSummary{}, err
	}
	return p.PullRequest(ctx, repo, number)
}

func (r *rotating) Checks(ctx context.Context, repo, sha, base string) ([]model.Check, error) {
	p, err := r.prSource(ctx)
	if err != nil {
		return nil, err
	}
	return p.Checks(ctx, repo, sha, base)
}

func (r *rotating) OpenPRCount(ctx context.Context, repo string) (int, error) {
	p, err := r.prSource(ctx)
	if err != nil {
		return 0, err
	}
	return p.OpenPRCount(ctx, repo)
}

func (r *rotating) DefaultBranch(ctx context.Context, repo string) (string, error) {
	p, err := r.prSource(ctx)
	if err != nil {
		return "", err
	}
	return p.DefaultBranch(ctx, repo)
}

func (r *rotating) WorkflowJobs(ctx context.Context, run model.Run) ([]model.WorkflowJob, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return nil, err
	}
	return src.WorkflowJobs(ctx, run)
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

func (r *rotating) Provider() string { return "github" }

func (r *rotating) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return nil, err
	}
	return src.ListRuns(ctx, repo, opt)
}

func (r *rotating) CountRuns(ctx context.Context, repo string, since time.Time) (model.RunCount, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return model.RunCount{}, err
	}
	return src.CountRuns(ctx, repo, since)
}

func (r *rotating) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return model.Run{}, err
	}
	return src.GetRun(ctx, repo, id, attempt)
}

func (r *rotating) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return nil, err
	}
	return src.History(ctx, run, n)
}

func (r *rotating) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return model.JobLog{}, err
	}
	return src.JobLog(ctx, repo, jobID, completed)
}

func (r *rotating) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return nil, err
	}
	return src.Annotations(ctx, repo, jobID)
}

func (r *rotating) CheckSuites(ctx context.Context, repo, sha string) ([]model.CheckSuite, error) {
	src, _, err := r.get(ctx)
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
	_, smp, err := r.get(ctx)
	if err != nil {
		return nil, err
	}
	return smp.Samples(ctx, run)
}

func expandRepos(ctx context.Context, c *github.Client, patterns []string) ([]string, error) {
	al := newAllowlist(patterns)
	var out []string
	for _, p := range patterns {
		if !strings.HasSuffix(p, "/*") {
			out = append(out, p)
		}
	}
	if len(al.owners) == 0 {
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
			if _, ok := al.exact[strings.ToLower(r.FullName)]; ok {
				continue
			}
			if al.allows(r.FullName) {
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

func newIdentity(cfg Config, secrets Secrets, policy *Policy, auth *Auth) error {
	if cfg.Identity.Provider == "oidc" {
		auth.IDP = &IDP{
			Issuer: cfg.Identity.Issuer, ClientID: cfg.Identity.ClientID, ClientSecret: secrets.IDPSecret,
			PublicURL: cfg.PublicURL, GroupsClaim: cfg.Identity.GroupsClaim, Scopes: cfg.Identity.Scopes,
		}
		if policy != nil {
			auth.StaticLinks = policy.Links
		}
	}
	if len(cfg.Auth.Providers) > 0 {
		auth.IDPs = map[string]*IDP{}
		for _, p := range cfg.Auth.Providers {
			auth.Providers = append(auth.Providers, p.info())
			if !p.isOIDC() {
				auth.Scope = strings.Join(p.Scopes, " ")
				continue
			}
			auth.IDPs[p.ID] = &IDP{
				Issuer: p.Issuer, ClientID: p.ClientID, ClientSecret: secrets.Providers[p.ID],
				PublicURL: cfg.PublicURL, GroupsClaim: p.GroupsClaim, Scopes: p.Scopes, CallbackPath: "/auth/callback/" + p.ID,
			}
		}
	}
	if cfg.Auth.enforced() {
		store, err := NewBindingStore(cfg.Auth.Bindings, cfg.Auth.BindingsFile)
		if err != nil {
			return err
		}
		auth.Bindings = store
		auth.Membership = GitHubMembership(auth.NewClient)
		if !strings.Contains(auth.Scope, "read:org") {
			auth.Scope = strings.TrimSpace(auth.Scope + " read:org")
		}
	}
	auth.Device = &DeviceFlow{ClientID: cfg.GitHub.ClientID, WebBase: auth.WebBase, Scope: auth.Scope}
	return nil
}

// MainServer runs the team server with webhooks, storage and access control.
func MainServer(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "", "path of the JSON config file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *path == "" {
		say(stderr, "usage: mitoshi server --config file")
		return 2
	}
	cfg, err := LoadConfig(*path)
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
	var aiProviders *provider.Set
	if cfg.AI.Enabled {
		set, err := BuildAIProviders(cfg.AI, os.Getenv, log)
		if err != nil {
			say(stderr, "mitoshi:", err)
			return 2
		}
		aiProviders = set
	}
	st, err := store.OpenWith(cfg.Store, cfg.Platform.Postgres.storeOptions())
	if err != nil {
		say(stderr, "mitoshi: store:", err)
		return 1
	}
	defer func() { _ = st.Close() }()
	if err := store.CheckIsolation(ctx, st); err != nil && os.Getenv(allowPrivilegedDBEnv) != "1" {
		say(stderr, "mitoshi: store:", err)
		return 1
	}
	pool, _ := store.PostgresPool(st)
	rt := platform.Open(pool, cfg.Platform.runtimeConfig(func(role leader.Role, err error) {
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
	platform, err := newPlatformRuntime(ctx, cfg, st, jobs, os.Getenv, func(string) (diagSource, bool) { return src, true }, log)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	rt.Start(ctx)
	act, err := loadActions(ctx, cfg.ActionsConfig, ".", stderr)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	defer act.close()
	eng := engine.New(src, src)
	eng.Store = st
	if err := act.configure(eng); err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	poller := live.New(withTuning(live.Options{Repos: repos, Source: src, Engine: eng, Remaining: src.rate, OnCompleted: platform.Completed(act.completed(eng))}, act.cfg.Polling))
	hub := newFleet(poller, repos, func(repo string) pollerHub {
		e := engine.New(src, src)
		e.Store = st
		_ = act.configure(e)
		return live.New(live.Options{Repos: []string{repo}, Source: src, Engine: e, OnCompleted: platform.Completed(act.completed(e))})
	})
	secure := strings.HasPrefix(cfg.PublicURL, "https://") || cfg.TLSCert != ""
	auth := &Auth{
		Key: secrets.Session, ClientID: cfg.GitHub.ClientID, ClientSecret: secrets.ClientSecret,
		PublicURL: cfg.PublicURL, WebBase: webBase(cfg.GitHub.APIURL), Secure: secure,
		SessionTTL: cfg.Session.TTL(), IdleTimeout: cfg.Session.Idle(),
		NewClient: func(token string) RepoReader { return github.NewClient(token, cfg.GitHub.APIURL) },
	}
	policy, err := cfg.LoadedPolicy()
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	sweeper := newSweeper(st, cfg.Retention, cfg.Store != "memory", log, time.Now)
	sweeper.logsPersisted = platform != nil && platform.Logs != nil
	if err := newIdentity(cfg, secrets, policy, auth); err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	if policy == nil && auth.Bindings != nil {
		policy = BindingsPolicy()
	}
	opt := Options{
		Mode: ModeServer, Repos: cfg.Repos, WebhookSecret: secrets.Webhook, Auth: auth,
		OIDC:           &OIDCVerifier{Issuer: cfg.OIDC.Issuer, Audience: cfg.OIDC.Audience},
		TrustedProxies: proxies, SecureCookies: secure, Policy: policy, SCIMToken: secrets.SCIMToken, Actions: act.cfg, Retention: sweeper,
		AI: AIOptions{Operator: cfg.AI, Providers: aiProviders, Chats: aiChats},
	}
	if policy != nil {
		opt.Authz = &PolicyAuthorizer{Auth: auth, Policy: policy}
	}
	hooks := &SettingsHooks{
		Path: cfg.ActionsConfig, Env: os.Getenv, Config: act.cfg,
		Reconfigure: act.reconfigure,
		TokenSource: tokenSourceOf(os.Getenv, true),
		Probe: func(ctx context.Context) (TokenProbe, error) {
			c, err := src.apiClient(ctx)
			if err != nil {
				return TokenProbe{}, err
			}
			return githubProbe(c)(ctx)
		},
		StoreDSN:  cfg.Store,
		Retention: sweeper,
	}
	if cfg.GitHub.AppID != 0 {
		hooks.TokenSource = "app"
		hooks.App = &AppInfo{AppID: cfg.GitHub.AppID, InstallationID: cfg.GitHub.InstallationID}
	}
	if cfg.ActionsConfig == "" && act.cfg.Path == "" {
		hooks.ManagedReason = "the team server is configured by its server config file; set actions_config to a writable file to edit detectors here"
	}
	var identity func(context.Context, string) identityView
	if cfg.GitHub.AppID != 0 {
		identity = teamIdentity(cfg.GitHub.AppID, src.rate)
	}
	srv := New(Deps{
		Hub: hub, Store: st, Source: src, Samples: src, RateRemaining: src.rate, Export: act.x, Logger: log, ExtraRepos: hub.Repos,
		PRs: src, Workflows: src, Settings: hooks, Identity: identity, Platform: platform, PlatformMetrics: rt.WriteMetrics,
	}, opt)
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	say(stdout, "mitoshi server listening on", ln.Addr().String())
	go func() { _ = poller.Run(ctx) }()
	go hub.Run(ctx)
	follow(ctx, expandEvery, func(ctx context.Context) ([]string, error) {
		c, err := src.apiClient(ctx)
		if err != nil {
			return nil, err
		}
		return expandRepos(ctx, c, cfg.Repos)
	}, hub.Add, log)
	go sweeper.Run(ctx)
	go platform.Run(ctx)
	srv.StartAssistantSweeper(ctx)
	if err := serveHTTP(ctx, srv.Handler(), ln, cfg.TLSCert, cfg.TLSKey); err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	return 0
}

func teamSource(ctx context.Context, cfg Config) (*rotating, error) {
	g := cfg.GitHub
	if g.AppID != 0 {
		pem, err := os.ReadFile(g.PrivateKeyFile)
		if err != nil {
			return nil, fmt.Errorf("github app key: %w", err)
		}
		app := &github.AppTokens{AppID: g.AppID, PrivateKeyPEM: pem, InstallationID: g.InstallationID, APIURL: g.APIURL}
		return &rotating{token: app.Token, apiURL: g.APIURL, app: app}, nil
	}
	t, err := github.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("no GitHub App configured and no token found")
	}
	return &rotating{token: func(context.Context) (string, error) { return t, nil }, apiURL: g.APIURL}, nil
}
