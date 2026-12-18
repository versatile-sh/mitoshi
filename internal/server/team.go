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

	"github.com/versatile-sh/versatile-actions/internal/engine"
	"github.com/versatile-sh/versatile-actions/internal/github"
	"github.com/versatile-sh/versatile-actions/internal/live"
	"github.com/versatile-sh/versatile-actions/internal/model"
	"github.com/versatile-sh/versatile-actions/internal/sampler"
	"github.com/versatile-sh/versatile-actions/internal/store"
)

func newLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

type rotating struct {
	token  func(ctx context.Context) (string, error)
	apiURL string

	mu      sync.Mutex
	cur     string
	client  *github.Client
	source  model.Source
	samples model.SampleSource
}

func (r *rotating) get(ctx context.Context) (model.Source, model.SampleSource, error) {
	t, err := r.token(ctx)
	if err != nil {
		return nil, nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if t != r.cur || r.client == nil {
		r.cur = t
		r.client = github.NewClient(t, r.apiURL)
		r.source = github.NewSource(r.client)
		r.samples = sampler.GitHubSamples(r.client)
	}
	return r.source, r.samples, nil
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

func retain(ctx context.Context, st model.Store, days int, log *slog.Logger) {
	run := func() {
		n, err := st.Prune(ctx, time.Now().Add(-time.Duration(days)*24*time.Hour))
		if err != nil {
			log.Warn("prune failed", "err", err.Error())
			return
		}
		log.Info("pruned", "rows", n)
	}
	run()
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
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
		fmt.Fprintln(stderr, "usage: versatile-actions server --config file")
		return 2
	}
	cfg, err := LoadConfig(*path)
	if err != nil {
		fmt.Fprintln(stderr, "versatile-actions:", err)
		return 2
	}
	secrets, err := cfg.Resolve(os.Getenv)
	if err != nil {
		fmt.Fprintln(stderr, "versatile-actions:", err)
		return 2
	}
	proxies, _ := cfg.Prefixes()
	log := newLogger(stderr)
	st, err := store.Open(cfg.Store)
	if err != nil {
		fmt.Fprintln(stderr, "versatile-actions: store:", err)
		return 1
	}
	defer st.Close()
	src, err := teamSource(ctx, cfg)
	if err != nil {
		fmt.Fprintln(stderr, "versatile-actions:", err)
		return 1
	}
	client, err := src.apiClient(ctx)
	if err != nil {
		fmt.Fprintln(stderr, "versatile-actions: github:", err)
		return 1
	}
	repos, err := expandRepos(ctx, client, cfg.Repos)
	if err != nil {
		log.Warn("repository wildcards not fully expanded", "err", err.Error())
	}
	eng := engine.New(src, src)
	eng.Store = st
	poller := live.New(live.Options{Repos: repos, Source: src, Engine: eng})
	secure := strings.HasPrefix(cfg.PublicURL, "https://") || cfg.TLSCert != ""
	auth := &Auth{
		Key: secrets.Session, ClientID: cfg.GitHub.ClientID, ClientSecret: secrets.ClientSecret,
		PublicURL: cfg.PublicURL, WebBase: webBase(cfg.GitHub.APIURL), Secure: secure,
		NewClient: func(token string) RepoReader { return github.NewClient(token, cfg.GitHub.APIURL) },
	}
	srv := New(Deps{Hub: poller, Store: st, Source: src, Samples: src, RateRemaining: src.rate, Logger: log}, Options{
		Mode: ModeServer, Repos: cfg.Repos, WebhookSecret: secrets.Webhook, Auth: auth,
		OIDC:           &OIDCVerifier{Issuer: cfg.OIDC.Issuer, Audience: cfg.OIDC.Audience},
		TrustedProxies: proxies, SecureCookies: secure,
	})
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		fmt.Fprintln(stderr, "versatile-actions:", err)
		return 1
	}
	fmt.Fprintln(stdout, "versatile-actions server listening on", ln.Addr().String())
	go poller.Run(ctx)
	go retain(ctx, st, cfg.RetentionDays.Analyses, log)
	if err := serveHTTP(ctx, srv.Handler(), ln, cfg.TLSCert, cfg.TLSKey); err != nil {
		fmt.Fprintln(stderr, "versatile-actions:", err)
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
		return &rotating{token: app.Token, apiURL: g.APIURL}, nil
	}
	t, err := github.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("no GitHub App configured and no token found")
	}
	return &rotating{token: func(context.Context) (string, error) { return t, nil }, apiURL: g.APIURL}, nil
}
