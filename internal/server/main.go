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
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/runref"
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
	"github.com/versatile-sh/mitoshi/internal/trail"
	"github.com/versatile-sh/mitoshi/web"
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
	verbose     bool
	set         map[string]bool
	ingest      string
	access      string
}

func (f *localFlags) markSet(c *cli.Command) {
	f.set = map[string]bool{}
	c.Visit(func(x *flag.Flag) { f.set[x.Name] = true })
}

func (f *localFlags) define(c *cli.Command, open bool) *cli.Command {
	c.Func("repo", "follow this repository, as `owner/name` or its address; repeatable", readInto(&f.repos, repoNamed))
	c.StringVar(&f.addr, "addr", "127.0.0.1:7788", "listen on this `address`, or on this port of your machine; port 0 takes a free one")
	c.BoolVar(&f.open, "open", open, "open the dashboard in your browser")
	c.StringVar(&f.apiURL, "api-url", "", "GitHub API `URL`, for GitHub Enterprise Server (default $GITHUB_API_URL, else the one of github.com)")
	c.DurationVar(&f.fast, "fast", 3*time.Second, "with --sync background, time between two readings of a repository while one of its runs goes")
	c.DurationVar(&f.slow, "slow", 15*time.Second, "with --sync background, time between two readings of any other repository")
	c.StringVar(&f.storeDSN, "store", "", "keep what was read at this `place`: memory, file:<folder> or a postgres:// address (default $MITOSHI_DATABASE_URL, else file:$XDG_STATE_HOME/mitoshi/store)")
	c.BoolVar(&f.allowRemote, "allow-remote", false, "let --addr be an address that other machines can reach; the dashboard then asks for an access token")
	c.StringVar(&f.configPath, "config", "", "configuration `file` (default: mitoshi.yaml or .json here, if there is one)")
	c.BoolVar(&f.discover, "discover", true, "follow every repository that your GitHub token can see; --discover=false follows only those of --repo")
	c.Func("org", "of those, follow only the ones of this `owner`, an organization or a user; repeatable", readInto(&f.orgs, ownerNamed))
	c.IntVar(&f.maxRepos, "max-repos", discover.DefaultMax, "of those, follow at most this `number`, the most recently pushed first; the ones of --repo do not count")
	c.IntVar(&f.apiBudget, "api-budget", fleet.DefaultAPIBudget, "`requests` an hour that reading them may cost; it slows down to stay under it")
	c.IntVar(&f.budgetPct, "github-budget", 0, "`percent` of your hourly GitHub limit that Mitoshi may use, the rest is yours (default 20, or github.budget_percent of the configuration)")
	c.StringVar(&f.syncMode, "sync", "", "`on-demand|background`: read GitHub only when you open a page, press refresh or choose an interval, or also on a timer (default on-demand, or polling.sync of the configuration)")
	c.BoolVar(&f.verbose, "verbose", false, "also print every request to the dashboard")
	return c
}

// MainServe runs the local dashboard for the repositories given as flags.
func MainServe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	f := &localFlags{}
	c := f.define(cli.New("serve", "", "The dashboard of your repositories, on this machine. It reads GitHub with the token of the gh CLI, or with MITOSHI_TOKEN.").
		Example("mitoshi serve --open", "every repository that your GitHub token can see").
		Example("mitoshi serve --open --discover=false --repo owner/name", "this one alone"), false).First("open", "repo", "org", "discover", "addr")
	if _, code, ok := c.Stray(wordForServe).Read(args, stdout, stderr); !ok {
		return code
	}
	f.markSet(c)
	if wrong := f.misused(); wrong != "" {
		return c.Misuse(stderr, wrong)
	}
	f.apiURL = github.APIURL(f.apiURL, os.Getenv)
	return runLocal(ctx, f, "", stdout, stderr)
}

func wordForServe(word string) string {
	t, err := runref.Parse(word)
	switch {
	case slices.Contains([]string{".yaml", ".yml", ".json"}, filepath.Ext(word)):
		return ""
	case err == nil && t.Whole():
		return "to follow one repository, use --repo " + t.Repo + "."
	case err == nil:
		return "to open one run, use mitoshi watch " + word
	}
	return "to follow one repository, use --repo owner/name."
}

func otherGitHub(apiURL string) string {
	if web := github.WebOf(apiURL); web != github.PublicWeb {
		return web
	}
	return ""
}

// MainWatch runs the local dashboard and opens it on one run URL.
func MainWatch(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	f := &localFlags{}
	c := f.define(cli.New("watch", "[<run>]", "The dashboard, opened in your browser on one run and read again while the run goes.").
		Example("mitoshi watch", "the newest run of the branch you are on, inside a clone").
		Example("mitoshi watch https://github.com/owner/name/actions/runs/123", "this run"), true).First("open", "addr")
	words, code, ok := c.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	f.markSet(c)
	if wrong := f.misused(); wrong != "" {
		return c.Misuse(stderr, wrong)
	}
	f.apiURL = github.APIURL(f.apiURL, os.Getenv)
	t, err := runref.Read(ctx, words, ".")
	if err != nil {
		return c.Misuse(stderr, cli.Sentence(err))
	}
	if !t.Exact() {
		if t, err = lookUp(ctx, f.apiURL, t, stderr); err != nil {
			say(stderr, "mitoshi watch:", err)
			return 1
		}
	}
	f.discover = false
	defaultWatchSync(f)
	f.repos = stringList{t.Repo}
	return runLocal(ctx, f, fmt.Sprintf("run/%s/%d/%d", t.Repo, t.ID, t.Attempt), stdout, stderr)
}

func lookUp(ctx context.Context, apiURL string, t runref.Target, stderr io.Writer) (runref.Target, error) {
	token, err := github.Token(ctx, apiURL)
	if err != nil {
		return t, errors.New("no GitHub token found. " + github.NoTokenHelp)
	}
	c := github.NewClient(token, apiURL)
	found, err := runref.Find(ctx, github.NewDiagSource(github.NewSource(c), c, nil), t)
	if err != nil {
		return t, github.Explain(err)
	}
	say(stderr, "mitoshi watch:", found.String()+".")
	return found.Target(), nil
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
	switch {
	case !ok && dsn != "memory" && !strings.Contains(dsn, "://"):
		return "", fmt.Errorf("%q is no place to keep what was read: for a folder write --store file:%s, and to keep nothing --store memory", dsn, dsn)
	case !ok:
		return dsn, nil
	case dir == "":
		return "", errors.New("--store file: needs a folder, for example file:$HOME/mitoshi")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return "file:" + filepath.Clean(dir), nil
}

func runLocal(ctx context.Context, f *localFlags, page string, stdout, stderr io.Writer) int {
	f.ingest, f.access = httpx.RandomToken(24), httpx.RandomToken(24)
	for {
		round, stop := context.WithCancelCause(ctx)
		code := serveLocal(round, func() { stop(errSignedIn) }, f, page, stdout, stderr)
		again := context.Cause(round) == errSignedIn && ctx.Err() == nil
		stop(nil)
		if !again {
			return code
		}
		say(stdout, "\nmitoshi: signed in to GitHub, so it starts again.")
	}
}

func serveLocal(ctx context.Context, signedIn func(), f *localFlags, page string, stdout, stderr io.Writer) int {
	addr, err := listenAddress(f.addr)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	f.addr = addr
	loopback := isLoopbackAddr(f.addr)
	if !loopback && !f.allowRemote {
		say(stderr, "mitoshi: "+f.addr+" can be reached from other machines. Add --allow-remote if you want that: the page then asks for the access link that is printed here.")
		return 2
	}
	stateDir := local.StateDir(os.Getenv, os.UserHomeDir)
	act, err := loadActions(ctx, f.configPath, ".", extensionsPlace{state: stateDir}, stderr)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	defer act.close()
	ctx, reread, stop := hangups(ctx)
	defer stop()
	file, pinned := act.cfg, slices.Clone(f.repos)
	fast, slow := f.intervals(file.Polling)
	if f.syncMode != "" && f.syncMode != config.SyncOnDemand && f.syncMode != config.SyncBackground {
		say(stderr, "mitoshi:", cli.Choice("--sync", f.syncMode, []string{config.SyncOnDemand, config.SyncBackground}))
		return 2
	}
	if f.syncMode != "" {
		forced := *file
		forced.Polling.Sync = f.syncMode
		act.cfg = &forced
	}
	onDemand := act.cfg.Polling.SyncMode() == config.SyncOnDemand
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", f.addr)
	if err != nil {
		say(stderr, "mitoshi:", whyNotListening(ctx, f.addr, err))
		return 1
	}
	defer func() { _ = ln.Close() }()
	f.addr = ln.Addr().String()
	_, port, _ := net.SplitHostPort(f.addr)
	repos := settingsapi.MergeRepos(f.repos, act.cfg.Repos)
	orgs, err := fleet.LoadOrgTokens(stateDir, f.apiURL)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	token, source, err := github.TokenSource(ctx, f.apiURL)
	signedOut := err != nil && orgs == nil
	var waiting []string
	if signedOut {
		waiting, repos = repos, nil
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
	var loginErr error
	news := &githubNews{to: stderr, source: source, web: github.WebOf(f.apiURL)}
	cache, _ := st.(model.Cache)
	var gov *github.Governor
	var probe func(context.Context) (settingsapi.TokenProbe, error)
	var tried func() []github.ReadTried
	var identity func(ctx context.Context, repo string) fleet.IdentityView
	board, looks := trail.New(time.Now), live.NewLooks()
	var outdated func(repo string)
	var heard func(h github.Hook)
	if token != "" || orgs != nil {
		client = github.NewClient(token, f.apiURL)
		client.SetCache(cache)
		client.Bind(ctx)
		client.OnChecked(board.Checked)
		outdated, heard = client.Outdated, client.Heard
		gov = github.NewGovernor(budgetPercent(f.budgetPct, act.cfg.GitHub.BudgetPercent), nil)
		client.SetGovernor(gov)
		if orgs != nil {
			client.UseApp(orgs)
		}
		if token != "" {
			localLogin, loginErr = client.Login(github.WithStale(ctx))
			ghStatus = client.StatusFunc(source, 30*time.Second)
			probe, tried = settingsapi.ProbeFromStatus(ghStatus), client.Tried
		}
		identity = fleet.IdentityOf(orgs, source, token != "", client.RateRemaining)
		diag := github.NewDiagSource(github.NewSource(client), client, nil)
		diag.SetReaders(act.readers)
		remoteSrc, remoteSamples, rate = diag, sampler.GitHubSamples(client), client.RateRemaining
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
	log := localLogger(stderr, f.verbose)
	if pr, ok := st.(model.CachePruner); ok {
		go settingsapi.PruneCache(ctx, pr, log, settingsapi.CachePruneEvery, settingsapi.CacheBudget)
	}
	browser := act.browserTests(e2e.Config{Source: src, Store: st, MediaDir: filepath.Join(stateDir, "media"), Log: log}, dsn)
	defer browser.Close()
	remoteOnDemand := func(repo string) bool { return onDemand && !sources.IsLocalRepo(repo) }
	poller := live.New(intake.WithTuning(live.Options{OnDemand: remoteOnDemand, Repos: repos, Source: src, Engine: eng, Fast: fast, Slow: slow, Remaining: rate, Budget: pacer(gov), Settler: act.settler, OnSettled: act.settled(eng), OnCompleted: browser.Completed(nil), OnError: func(source string, err error) { log.Warn("engine source failed", "source", source, "err", err.Error()) }, Cache: cache, ClientCounted: client != nil, OnChecked: board.Checked, Heard: heard, Looks: looks}, act.cfg.Polling))
	if client != nil {
		client.OnRead(poller.Read)
	}
	hub := fleet.New(poller, repos, func(repo string) fleet.PollerHub {
		fast, slow := poller.Intervals()
		if !sources.IsLocalRepo(repo) {
			e := engine.New(src, samples)
			e.Store = st
			_ = act.configure(e)
			return live.New(intake.WithTuning(live.Options{OnDemand: remoteOnDemand, Repos: []string{repo}, Source: src, Engine: e, Fast: fast, Slow: slow, Remaining: rate, Budget: pacer(gov), Settler: act.settler, OnSettled: act.settled(e), OnCompleted: browser.Completed(nil), Cache: cache, ClientCounted: client != nil, OnChecked: board.Checked, Heard: heard, Looks: looks}, act.current().Polling))
		}
		e := engine.New(localSrc, localSamples)
		e.Store = st
		_ = act.configure(e)
		return live.New(live.Options{Repos: []string{repo}, Source: localSrc, Engine: e, Fast: fast, Slow: slow, Settler: act.settler, OnSettled: act.settled(e), OnChecked: board.Checked, Looks: looks})
	})
	if client != nil {
		client.Knows(hub.CommitRuns)
	}
	opt := Options{Mode: core.ModeLocal, Repos: repos, IngestToken: f.ingest, LocalRuns: true, Current: act.current, Extensions: act.ext.host.Current, LocalUser: localLogin, WebhookSecret: intake.LocalWebhookSecret(os.Getenv), GitHubWrite: act.cfg.GitHub.Actions.Write, GitHubApprove: act.cfg.GitHub.Actions.Approve, Budget: requestBudget(ghStatus, gov), GitHubWeb: otherGitHub(f.apiURL)}
	if loopback {
		opt.HostPort = port
	}
	if localNeedsAccessToken(loopback, opt.GitHubWrite) {
		opt.AccessToken, opt.AccessFile = f.access, filepath.Join(stateDir, "browsers.json")
	}
	tokenFile := sources.NewTokenFile(os.Getenv, os.Getuid(), port)
	defer tokenFile.Remove()
	tokenPath := tokenFile.Path
	if err := tokenFile.Publish(opt.IngestToken); err != nil {
		log.Warn("ingest token file not written", "err", err.Error())
		tokenPath = ""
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
		Found:     func() []string { return notNamed(hub.Repos(), poller.Followed()) },
		Intervals: poller.Intervals,
		SetIntervals: func(fast, slow time.Duration) {
			poller.SetIntervals(fast, slow)
			hub.SetIntervals(fast, slow)
		},
		Reconfigure: act.reconfigure,
		Open:        act.from.Open, Accept: act.from.Accept, File: file, Pinned: pinned, Flags: f.wins(),
		Applied: func(c *config.Config) {
			fast, slow := f.intervals(c.Polling)
			tuning := intake.Tuning(c.Polling)
			poller.SetIntervals(fast, slow)
			poller.SetTuning(tuning)
			hub.SetIntervals(fast, slow)
			hub.SetTuning(tuning)
			if gov != nil {
				gov.SetPercent(budgetPercent(f.budgetPct, c.GitHub.BudgetPercent))
			}
		},
		TokenSource:     fleet.LocalTokenSource(token != "", orgs != nil),
		Probe:           probe,
		Tried:           tried,
		StoreDSN:        dsn,
		PublishToken:    func(t string) (string, error) { return tokenFile.Path, tokenFile.Publish(t) },
		IngestTokenPath: tokenPath,
		Extensions:      act.extensionHooks(nil),
		Alerting:        settingsapi.Alerting{Sinks: act.n, Secrets: sinkSecrets()},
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
			_, err := prs.DefaultBranch(github.WithAsk(ctx), repo)
			return err
		}
	}
	base := "http://" + localHost(ln.Addr().String())
	follows := newFollows(followParts{store: lst, hub: hub, sinks: act.n, budget: pacer(gov), left: rate, base: base, zone: time.Local, log: log})
	srv := New(Deps{
		Hub: hub, Store: st, Source: src, Samples: samples, RateRemaining: rate, Export: act.x, Branches: act.branches, Follows: follows,
		Logger: log, LocalStore: lst, Facts: cache, ExtraRepos: hub.Repos, E2E: browser,
		PRs: prs, Workflows: workflowsOf(remoteSrc), Follow: hub.Add, Settings: hooks, GitHub: withTokenPage(ghStatus, news.web), Identity: identity,
		HookClient: localHookClient(client), Answers: board, Outdated: outdated, Heard: heard,
		Rediscover: func(ctx context.Context, pressed bool) {
			switch {
			case localDisc == nil:
			case pressed:
				localDisc.Again(ctx)
			default:
				localDisc.Kick()
			}
		},
		Listing:    func() bool { return localDisc != nil && localDisc.Listing() },
		FirstOwner: func() string { return firstOwner(pinned, repos, localDisc) },
		LeftOut: func() int {
			if localDisc == nil {
				return 0
			}
			return client.LeftOut()
		},
		NotFollowed: func() int {
			if localDisc == nil {
				return 0
			}
			return localDisc.Over()
		},
	}, opt)
	fleet.Follow(ctx, min(slow, localDiscoverEvery), sources.LocalRepoLister(stateDir), hub.Add, log)
	if discovering {
		hub.SetIntervals(fast, slow)
		hub.SetBudget(f.apiBudget)
		localDisc = &fleet.LocalDiscovery{
			Finder: localFinder,
			List:   fleet.ViewerList(client), Key: "local:" + localLogin, Pins: poller.Followed,
			Add: hub.Add, Push: hub.NotePush, Remove: hub.Remove, Admit: srv.admitRepo, Revoke: srv.revokeRepo,
			Told: func(res discover.Result, err error) {
				news.listed(res, maxRepos, localFinder.Orgs(), err)
				news.keptOut(client.LeftOut())
			},
			OnDemand: onDemand,
		}
	}
	hello := greeting{base: base, page: page, access: opt.AccessToken, repos: slices.Concat(repos, waiting), account: localLogin, bare: !web.HasDashboard(), boxed: loopback && inContainer()}
	if discovering || (signedOut && f.discover) {
		hello.most, hello.owners = maxRepos, f.orgs
	}
	if token != "" {
		hello.source = source
	}
	if orgs != nil {
		hello.app = orgs.Slug()
	}
	if tokenPath == "" {
		hello.ingest = opt.IngestToken
	}
	hello.write(stdout)
	if signedOut {
		say(stdout, "\n"+howToSignIn(news.web, hasGH())+"\n")
	} else if loginErr != nil && aboutConnection(loginErr) {
		news.answered(loginErr)
	}
	if localDisc != nil {
		go localDisc.Run(ctx)
	}
	if f.open && (page == "" || !signedOut) && (opt.AccessToken == "" || loopback) {
		f.open = false
		if err := openBrowser(openURL(base, page, opt.AccessToken)); err != nil {
			say(stderr, "mitoshi: could not open the browser:", err)
		}
	}
	go func() { _ = poller.Run(ctx) }()
	go hub.Run(ctx)
	go browser.Work(ctx)
	go act.settler.Run(ctx)
	defer runFollows(ctx, follows)()
	go srv.LearnDefaultBranches(ctx)
	if orgs == nil && (token == "" || source == github.SourceGH) {
		watch := &signInWatch{apiURL: f.apiURL, held: token, missing: func() bool { return client == nil || client.TokenRefused() }, file: github.AccountsFile(os.Getenv)}
		go watch.wait(ctx, signedIn)
	}
	go srv.followConfig(ctx, act, reread)
	if err := serveHTTP(ctx, srv.Handler(), ln, "", "", nil); err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	return 0
}

const localDiscoverEvery = 2 * time.Second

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
		WriteTimeout:      httpx.RequestPatience + 2*time.Second,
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

func openURL(base, page, access string) string {
	if access == "" {
		return base + "/" + page
	}
	return base + "/" + page + "?access=" + access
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
