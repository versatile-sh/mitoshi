package server

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/sampler"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/settings"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type stringList []string

func (l *stringList) String() string { return strings.Join(*l, ",") }

func (l *stringList) Set(v string) error {
	*l = append(*l, v)
	return nil
}

type localFlags struct {
	repos       stringList
	addr        string
	open        bool
	apiURL      string
	fast, slow  time.Duration
	storeDSN    string
	allowRemote bool
	configPath  string
	discover    bool
	orgs        stringList
	maxRepos    int
	apiBudget   int
	budgetPct   int
	syncMode    string
	set         map[string]bool
}

func (f *localFlags) markSet(fs *flag.FlagSet) {
	f.set = map[string]bool{}
	fs.Visit(func(x *flag.Flag) { f.set[x.Name] = true })
}

func newLocalFlags(name string, openDefault bool, stderr io.Writer) (*flag.FlagSet, *localFlags) {
	f := &localFlags{}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Var(&f.repos, "repo", "owner/name to follow; repeatable")
	fs.StringVar(&f.addr, "addr", "127.0.0.1:7788", "listen address")
	fs.BoolVar(&f.open, "open", openDefault, "open the dashboard in the browser")
	fs.StringVar(&f.apiURL, "api-url", "", "GitHub API URL for GitHub Enterprise Server")
	fs.DurationVar(&f.fast, "fast", 3*time.Second, "poll interval of running runs")
	fs.DurationVar(&f.slow, "slow", 15*time.Second, "poll interval of idle repositories")
	fs.StringVar(&f.storeDSN, "store", "", `store: "memory", "file:<dir>" or a postgres:// URL (default: $MITOSHI_DATABASE_URL, else file:$XDG_STATE_HOME/mitoshi/store)`)
	fs.BoolVar(&f.allowRemote, "allow-remote", false, "allow a non-loopback --addr (adds an access token)")
	fs.StringVar(&f.configPath, "config", "", "mitoshi.yaml or .json (default: the file in the working directory, if any)")
	fs.BoolVar(&f.discover, "discover", true, "follow every repository the GitHub token can see, besides --repo (set to false to follow only --repo)")
	fs.Var(&f.orgs, "org", "limit discovery to this owner (organization or user); repeatable")
	fs.IntVar(&f.maxRepos, "max-repos", discover.DefaultMax, "most discovered repositories followed, most recently pushed first; --repo pins never count")
	fs.IntVar(&f.apiBudget, "api-budget", fleet.DefaultAPIBudget, "GitHub REST requests per hour the discovered repositories may use; polling slows down to stay under it")
	fs.IntVar(&f.budgetPct, "github-budget", 0, "share of the GitHub token's hourly request limit Mitoshi may spend, 1 to 100 (default 20, or github.budget_percent of the config file); the rest is left to you")
	fs.StringVar(&f.syncMode, "sync", "", `when GitHub is read: "on-demand" reads only when you open a view, press refresh or pick an auto-refresh interval; "background" also polls on a timer (default on-demand, or polling.sync of the config file)`)
	return fs, f
}

func parseMixed(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// MainServe runs the local dashboard for the repositories given as flags.
func MainServe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs, f := newLocalFlags("serve", false, stderr)
	rest, err := parseMixed(fs, args)
	if err != nil {
		return 2
	}
	f.markSet(fs)
	if len(rest) > 0 {
		say(stderr, "usage: mitoshi serve [--repo owner/name]...")
		return 2
	}
	return runLocal(ctx, f, "", stdout, stderr)
}

// MainWatch runs the local dashboard and opens it on one run URL.
func MainWatch(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs, f := newLocalFlags("watch", true, stderr)
	rest, err := parseMixed(fs, args)
	if err != nil {
		return 2
	}
	f.markSet(fs)
	f.discover = false
	defaultWatchSync(f)
	if len(rest) != 1 {
		say(stderr, "usage: mitoshi watch <run-url>")
		return 2
	}
	repo, id, attempt, err := github.ParseRunURL(rest[0])
	if err != nil {
		say(stderr, "mitoshi watch: not a GitHub Actions run URL")
		return 2
	}
	f.repos = stringList{repo}
	return runLocal(ctx, f, fmt.Sprintf("#/run/%s/%d/%d", repo, id, attempt), stdout, stderr)
}

func defaultWatchSync(f *localFlags) {
	if !f.set["sync"] {
		f.syncMode = config.SyncBackground
	}
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

func resolveStoreDSN(flagDSN string, getenv func(string) string, stateDir string) string {
	if flagDSN != "" {
		return flagDSN
	}
	if v := strings.TrimSpace(getenv("MITOSHI_DATABASE_URL")); v != "" {
		return v
	}
	return "file:" + filepath.Join(stateDir, "store")
}

func openStore(dsn string) (string, error) {
	dir, ok := strings.CutPrefix(dsn, "file:")
	if !ok {
		return dsn, nil
	}
	if dir == "" {
		return "", errors.New("--store file: needs a directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return "file:" + filepath.Clean(dir), nil
}

func runLocal(ctx context.Context, f *localFlags, fragment string, stdout, stderr io.Writer) int {
	loopback := isLoopbackAddr(f.addr)
	if !loopback && !f.allowRemote {
		say(stderr, "mitoshi: a non-loopback --addr needs --allow-remote")
		return 2
	}
	act, err := loadActions(ctx, f.configPath, ".", stderr)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	defer act.close()
	if p := act.cfg.Polling; p.FastS > 0 && !f.set["fast"] {
		f.fast = time.Duration(p.FastS) * time.Second
	}
	if p := act.cfg.Polling; p.SlowS > 0 && !f.set["slow"] {
		f.slow = time.Duration(p.SlowS) * time.Second
	}
	if f.syncMode != "" && f.syncMode != config.SyncOnDemand && f.syncMode != config.SyncBackground {
		say(stderr, "mitoshi: --sync must be", config.SyncOnDemand, "or", config.SyncBackground)
		return 2
	}
	if f.syncMode != "" {
		act.cfg.Polling.Sync = f.syncMode
	}
	onDemand := act.cfg.Polling.SyncMode() == config.SyncOnDemand
	f.repos = settingsapi.MergeRepos(f.repos, act.cfg.Repos)
	stateDir := local.StateDir(os.Getenv, os.UserHomeDir)
	orgs, err := fleet.LoadOrgTokens(stateDir, f.apiURL)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	token, source, err := github.TokenSource(ctx)
	if err != nil && orgs != nil {
		err = nil
	}
	if err != nil {
		if len(f.repos) > 0 {
			say(stderr, "mitoshi: no GitHub token found; "+github.NoTokenHint)
			return 1
		}
		token = ""
		say(stderr, "mitoshi: no GitHub token and no --repo; showing local runs only")
	}
	dsn, err := openStore(resolveStoreDSN(f.storeDSN, os.Getenv, stateDir))
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	st, err := store.Open(dsn)
	if err != nil {
		say(stderr, "mitoshi: store:", err)
		return 1
	}
	defer func() { _ = st.Close() }()
	localDSN, err := openStore("file:" + stateDir)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	lst, err := store.Open(localDSN)
	if err != nil {
		say(stderr, "mitoshi: local store:", err)
		return 1
	}
	defer func() { _ = lst.Close() }()
	localSrc := local.NewSourceFromDSN(localDSN)
	localSamples := local.NewSampleSourceFromDSN(localDSN)
	var remoteSrc model.Source = sources.DisabledSource{}
	var remoteSamples model.SampleSource = sources.DisabledSource{}
	var rate func() int
	var ghStatus func(context.Context) github.Status
	var prs model.PRSource
	var localLogin string
	var client *github.Client
	cache, _ := st.(model.Cache)
	var gov *github.Governor
	var probe func(context.Context) (settingsapi.TokenProbe, error)
	var identity func(ctx context.Context, repo string) fleet.IdentityView
	if token != "" || orgs != nil {
		client = github.NewClient(token, f.apiURL)
		client.SetCache(cache)
		gov = github.NewGovernor(budgetPercent(f.budgetPct, act.cfg.GitHub.BudgetPercent), nil)
		client.SetGovernor(gov)
		if orgs != nil {
			client.UseApp(orgs)
			say(stdout, "github identity:", fmt.Sprintf("app %d (%s) per organization, %s elsewhere", orgs.AppID(), orgs.Slug(), fleet.TokenFallbackName(token, source)))
		}
		if token != "" {
			localLogin = sources.LocalUser(ctx, client)
			ghStatus = client.StatusFunc(source, 30*time.Second)
			probe = settingsapi.ProbeFromStatus(ghStatus)
		}
		identity = fleet.IdentityOf(orgs, source, token != "", client.RateRemaining)
		remoteSrc, remoteSamples, rate = github.NewDiagSource(github.NewSource(client), client, nil), sampler.GitHubSamples(client), client.RateRemaining
		prs = github.NewPRSource(client)
	}
	src := sources.Mux{Local: localSrc, Remote: remoteSrc}
	samples := sources.SampleMux{Local: localSamples, Remote: remoteSamples}
	eng := engine.New(src, samples)
	eng.Store = st
	if err := act.configure(eng); err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	log := newLogger(stderr)
	if pr, ok := st.(model.CachePruner); ok {
		go settingsapi.PruneCache(ctx, pr, log, settingsapi.CachePruneEvery, settingsapi.CacheBudget)
	}
	browser := act.browserTests(e2e.Config{Source: src, Store: st, MediaDir: filepath.Join(stateDir, "media"), Log: log}, dsn)
	defer browser.Close()
	remoteOnDemand := func(repo string) bool { return onDemand && !sources.IsLocalRepo(repo) }
	poller := live.New(intake.WithTuning(live.Options{OnDemand: remoteOnDemand, Repos: f.repos, Source: src, Engine: eng, Fast: f.fast, Slow: f.slow, Remaining: rate, Budget: pacer(gov), Settler: act.settler, OnSettled: act.settled(eng), OnCompleted: browser.Completed(nil), OnError: func(source string, err error) { log.Warn("engine source failed", "source", source, "err", err.Error()) }, Cache: cache, ClientCounted: client != nil}, act.cfg.Polling))
	if client != nil {
		client.OnRead(poller.Read)
	}
	hub := fleet.New(poller, f.repos, func(repo string) fleet.PollerHub {
		fast, slow := poller.Intervals()
		if !sources.IsLocalRepo(repo) {
			e := engine.New(src, samples)
			e.Store = st
			_ = act.configure(e)
			return live.New(intake.WithTuning(live.Options{OnDemand: remoteOnDemand, Repos: []string{repo}, Source: src, Engine: e, Fast: fast, Slow: slow, Remaining: rate, Budget: pacer(gov), Settler: act.settler, OnSettled: act.settled(e), OnCompleted: browser.Completed(nil), Cache: cache, ClientCounted: client != nil}, act.cfg.Polling))
		}
		e := engine.New(localSrc, localSamples)
		e.Store = st
		_ = act.configure(e)
		return live.New(live.Options{Repos: []string{repo}, Source: localSrc, Engine: e, Fast: fast, Slow: slow, Settler: act.settler, OnSettled: act.settled(e)})
	})
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", f.addr)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	opt := Options{Mode: core.ModeLocal, Repos: f.repos, IngestToken: httpx.RandomToken(24), LocalRuns: true, Actions: act.cfg, LocalUser: localLogin, WebhookSecret: intake.LocalWebhookSecret(os.Getenv), GitHubWrite: act.cfg.GitHub.Actions.Write, GitHubApprove: act.cfg.GitHub.Actions.Approve}
	if loopback {
		opt.HostPort = port
	}
	if localNeedsAccessToken(loopback, opt.GitHubWrite) {
		opt.AccessToken = httpx.RandomToken(24)
	}
	tokenPath, removeToken, err := sources.PublishToken(os.Getenv, os.Getuid(), opt.IngestToken)
	if err != nil {
		log.Warn("ingest token file not written", "err", err.Error())
		tokenPath = ""
	} else {
		defer removeToken()
	}
	var localFinder *discover.Finder
	var localDisc *fleet.LocalDiscovery
	maxRepos := min(f.maxRepos, fleet.MaxFollowed)
	discovering := f.discover && token != "" && client != nil
	var orgScope *orgscope.Scope
	if discovering {
		localFinder = discover.New(discover.Options{Orgs: f.orgs, Max: maxRepos, Recheck: fleet.IsAuthLost})
		orgScope = orgscope.New(settings.NewFileDocument(filepath.Join(stateDir, "org-scope.json"), settings.KeyOrgScope, nil), localFinder, func() {
			if localDisc != nil {
				localDisc.Kick()
			}
		})
		if err := orgScope.Load(ctx); err != nil {
			log.Warn("organization scope not loaded", "err", err.Error())
		}
	}
	hooks := &settingsapi.Hooks{
		Path: f.configPath, Env: os.Getenv, Config: act.cfg,
		Follow: poller.Follow, Unfollow: poller.Unfollow, Followed: poller.Followed,
		Intervals: poller.Intervals,
		SetIntervals: func(fast, slow time.Duration) {
			poller.SetIntervals(fast, slow)
			hub.SetIntervals(fast, slow)
		},
		Reconfigure: act.reconfigure,
		TokenSource: fleet.LocalTokenSource(token != "", orgs != nil),
		Probe:       probe,
		StoreDSN:    dsn,
		PublishToken: func(t string) (string, error) {
			return republishToken(os.Getenv, os.Getuid(), t)
		},
		IngestTokenPath: tokenPath,
	}
	if orgScope != nil {
		hooks.OrgScope, hooks.OrgPersisted = orgScope, true
		hooks.OrgPinnedBy = "the --org flag of this server"
		hooks.OrgOwners = func(r *http.Request, _ *auth.Session) (discover.Owners, error) {
			return localFinder.Owners(r.Context(), "local:"+localLogin, fleet.ViewerList(client))
		}
	}
	if prs != nil {
		hooks.CheckRepo = func(ctx context.Context, repo string) error {
			_, err := prs.DefaultBranch(ctx, repo)
			return err
		}
	}
	srv := New(Deps{
		Hub: hub, Store: st, Source: src, Samples: samples, RateRemaining: rate, Export: act.x, Branches: act.branches,
		Logger: log, LocalStore: lst, ExtraRepos: hub.Repos, E2E: browser,
		PRs: prs, Workflows: workflowsOf(remoteSrc), Follow: hub.Add, Settings: hooks, GitHub: ghStatus, Identity: identity,
		HookClient: localHookClient(client),
		Rediscover: func() {
			if localDisc != nil {
				localDisc.Kick()
			}
		},
		Listing: func() bool { return localDisc != nil && localDisc.Listing() },
	}, opt)
	fleet.Follow(ctx, min(f.slow, localDiscoverEvery), sources.LocalRepoLister(stateDir), hub.Add, log)
	if discovering {
		hub.SetIntervals(f.fast, f.slow)
		hub.SetBudget(f.apiBudget)
		d := &fleet.LocalDiscovery{
			Finder: localFinder,
			List:   fleet.ViewerList(client), Key: "local:" + localLogin, Pins: poller.Followed,
			Add: hub.Add, Push: hub.NotePush, Remove: hub.Remove, Admit: srv.admitRepo, Revoke: srv.revokeRepo,
			Log: log, Max: maxRepos, OnDemand: onDemand,
		}
		localDisc = d
		go d.Run(ctx)
	}
	base := "http://" + localHost(ln.Addr().String())
	landing := base + "/" + fragment
	say(stdout, "mitoshi listening on", base)
	if opt.AccessToken != "" {
		say(stdout, "open once to sign in this browser:", base+"/?access="+opt.AccessToken)
	}
	say(stdout, tokenNotice(tokenPath, opt.IngestToken))
	if fragment != "" {
		say(stdout, landing)
	}
	if f.open && (opt.AccessToken == "" || loopback) {
		if err := openBrowser(openURL(base, fragment, opt.AccessToken)); err != nil {
			say(stderr, "mitoshi: could not open the browser:", err)
		}
	}
	go func() { _ = poller.Run(ctx) }()
	go hub.Run(ctx)
	go browser.Work(ctx)
	go act.settler.Run(ctx)
	go srv.LearnDefaultBranches(ctx)
	if err := serveHTTP(ctx, srv.Handler(), ln, "", "", nil); err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	return 0
}

const localDiscoverEvery = 2 * time.Second

func republishToken(getenv func(string) string, uid int, token string) (string, error) {
	path, _, err := sources.PublishToken(getenv, uid, token)
	return path, err
}

func tokenNotice(path, token string) string {
	if path != "" {
		return "ingest token file: " + path
	}
	return "sampler ingest token (set as MITOSHI_INGEST_TOKEN on a self-hosted runner): " + token
}

func workflowsOf(src model.Source) model.WorkflowSource {
	ws, _ := src.(model.WorkflowSource)
	return ws
}

func localHost(addr string) string {
	host, port, _ := net.SplitHostPort(addr)
	if ip, err := netip.ParseAddr(host); host == "" || (err == nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

const (
	drainDelay      = 3 * time.Second
	shutdownTimeout = 10 * time.Second
)

func serveHTTP(ctx context.Context, h http.Handler, ln net.Listener, certFile, keyFile string, drain func()) error {
	return serveHTTPWith(ctx, h, ln, certFile, keyFile, drain, drainDelay)
}

func serveHTTPWith(ctx context.Context, h http.Handler, ln net.Listener, certFile, keyFile string, drain func(), delay time.Duration) error {
	base, endStreams := context.WithCancel(context.WithoutCancel(ctx))
	defer endStreams()
	hs := &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		BaseContext:       func(net.Listener) context.Context { return base },
	}
	errc := make(chan error, 1)
	go func() {
		if certFile != "" {
			errc <- hs.ServeTLS(ln, certFile, keyFile)
			return
		}
		errc <- hs.Serve(ln)
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	if drain != nil {
		drain()
		time.Sleep(delay)
	}
	endStreams()
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := hs.Shutdown(sctx); err != nil {
		_ = hs.Close()
	}
	return nil
}

func localNeedsAccessToken(loopback, writes bool) bool { return !loopback || writes }

func openURL(base, fragment, access string) string {
	if access == "" {
		return base + "/" + fragment
	}
	return base + "/?access=" + access + fragment
}

func say(w io.Writer, a ...any) { _, _ = fmt.Fprintln(w, a...) }

func localHookClient(c *github.Client) func(context.Context) (*github.Client, error) {
	if c == nil {
		return nil
	}
	return func(context.Context) (*github.Client, error) { return c, nil }
}

func budgetPercent(flag, file int) int {
	if flag > 0 {
		return flag
	}
	return file
}

func pacer(g *github.Governor) live.Pacer {
	if g == nil {
		return nil
	}
	return g
}
