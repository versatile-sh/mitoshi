package server

import (
	"context"
	"io"
	"net"
	"path/filepath"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/setup"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/web"
)

const teamGuide = appHomepage + "/blob/main/docs/guide/20-quick-start-team.md"

func withoutConfig(path string, boxed bool) string {
	alone := "mitoshi serve"
	if boxed {
		alone = "docker run --rm -p 127.0.0.1:7788:7788 -e MITOSHI_TOKEN <image> serve --addr 0.0.0.0:7788 --allow-remote"
	}
	return "there is no configuration at " + path + ". The server of a team needs one, this page shows how to write it:\n  " + teamGuide +
		"\nFor yourself alone, start it without one:\n  " + alone
}

func firstRun(path string) bool {
	cfg, err := srvconfig.LoadSetupConfig(path)
	return err == nil && cfg.NeedsSetup()
}

func runSetup(ctx context.Context, path string, explicit bool, stderr io.Writer) int {
	cfg, err := srvconfig.LoadSetupConfig(path)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	if !cfg.NeedsSetup() {
		say(stderr, "mitoshi: a GitHub App or OAuth client is already configured; remove github.app_id and github.client_id from the config to run setup again")
		return 2
	}
	if cfg.Setup.SecretsDir == "" {
		cfg.Setup.SecretsDir = filepath.Join(filepath.Dir(path), "secrets")
	}
	log := newLogger(stderr)
	ui := &httpx.StaticHandler{Fsys: web.FS()}
	flow, err := setup.New(setup.Options{
		Config: cfg, ConfigPath: path, Log: log,
		UI: ui, Page: ui.Page(),
		OnCreated: func(slug string) {
			say(stderr, "mitoshi: GitHub App", slug, "created; credentials stored in", cfg.Setup.SecretsDir)
			say(stderr, "mitoshi: install the app on your organization, then restart mitoshi server to finish")
		},
	})
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 2
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	if !explicit {
		say(stderr, "mitoshi: no GitHub App or OAuth client is configured; running in setup mode")
	}
	say(stderr, "mitoshi: first-run setup listening on", ln.Addr().String())
	say(stderr, "mitoshi: open this one-time URL (valid for one hour) to create the GitHub App:", flow.SetupURL())
	scheme := "http"
	if cfg.TLSCert != "" {
		scheme = "https"
	}
	say(stderr, "mitoshi: the same page on the local listen address:", flow.LocalURL(scheme, ln.Addr().String()))
	say(stderr, "mitoshi: the public URL works only once a proxy forwards it to the local listen address")
	if err := serveHTTP(ctx, flow.Handler(), ln, cfg.TLSCert, cfg.TLSKey, nil); err != nil {
		say(stderr, "mitoshi:", err)
		return 1
	}
	return 0
}
