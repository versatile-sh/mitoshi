package server

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/server/governance"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
	"github.com/versatile-sh/mitoshi/internal/store"
	"github.com/versatile-sh/mitoshi/internal/support"
)

const metricsTokenEnv = "MITOSHI_METRICS_TOKEN"

// MainSupportBundle writes one file to send to a maintainer: the version, the shape of the settings, the health and the figures of the server, the database and its log, without a secret or a chosen name.
func MainSupportBundle(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("support-bundle", "", "Writes one file to send to a maintainer: the version, the settings, the health and the log of a team server, without its secrets and its names.").
		Example("mitoshi support-bundle --config mitoshi.yaml --out mitoshi-support.zip", "look into the file before you send it").First("config", "out", "log")
	path := fs.String("config", "", "configuration `file` of the team server")
	out := fs.String("out", "", "new `file` for the bundle, a ZIP archive; - writes it to the standard output")
	logs := fs.String("log", "", "`file` with the log of the server; - reads the standard input")
	address := fs.String("address", "", "`URL` of the running server (default the listen address of the configuration)")
	if _, code, ok := fs.Read(args, stdout, stderr); !ok {
		return code
	}
	if wrong := fs.Missing("config", "out"); wrong != "" {
		return fs.Misuse(stderr, wrong)
	}
	in := supportInput(*path, *address)
	if in.Token = os.Getenv(metricsTokenEnv); in.Token == "" && in.Address != "" {
		say(stderr, "mitoshi: the figures of the server need an API token with the scope metrics in "+metricsTokenEnv)
	}
	if *logs == "-" {
		in.Log = os.Stdin
	} else if *logs != "" {
		f, err := os.Open(*logs)
		if err != nil {
			say(stderr, "mitoshi: support-bundle: --log:", cli.Unread(*logs, err))
			return 1
		}
		defer f.Close()
		in.Log = f
	}
	to := stdout
	if *out != "-" {
		f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			say(stderr, "mitoshi: support-bundle: "+*out+" is there already; give --out another name")
			return 1
		}
		if err != nil {
			say(stderr, "mitoshi: support-bundle:", cli.Unread(*out, err))
			return 1
		}
		defer f.Close()
		to, stderr = f, stdout
	}
	checks, err := support.Write(ctx, to, in)
	if err != nil {
		if *out != "-" {
			_ = os.Remove(*out)
		}
		say(stderr, "mitoshi: support-bundle:", err)
		return 1
	}
	for _, c := range checks {
		say(stderr, strings.TrimRight("  "+pad(c.Name, 15)+pad(c.State, 10)+c.Found, " "))
	}
	if *out != "-" {
		say(stderr, "mitoshi: bundle written to", *out)
	}
	say(stderr, "mitoshi: read it before you send it; it goes to a maintainer in private, never to a public issue")
	return 0
}

func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(1, width-len(text)))
}

func supportInput(path, address string) support.Input {
	in := support.Input{Version: governance.Version(), Environ: os.Environ(), Now: time.Now(), Address: address}
	cfg, err := srvconfig.LoadConfig(path)
	if err != nil {
		in.ConfigErr = err
		return in
	}
	_, in.SecretsErr = cfg.Resolve(os.Getenv)
	in.Config = cfg
	if in.Address == "" {
		in.Address = ownAddress(cfg)
	}
	if !strings.HasPrefix(cfg.Store, "postgres") {
		return in
	}
	in.Database = cfg.Store
	if schema, err := store.ReadSchema(); err == nil {
		in.Needed, in.Optional, in.Tables = schema.Needed, schema.Optional, schema.Tables
	}
	return in
}

func ownAddress(cfg srvconfig.Config) string {
	host, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	scheme := "http"
	if cfg.TLSCert != "" {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}
