package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/authcheck"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

const authCheckTimeout = 45 * time.Second

// MainAuth runs `mitoshi auth check`: it tests every sign-in provider of a configuration, signs nobody in, and says what to fix.
func MainAuth(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := cli.New("auth check", "", "Tests the sign-in of a team server: each provider, its client, its addresses and its claims.")
	path := fs.String("config", "", "configuration `file` of the team server")
	only := fs.String("provider", "", "the `id` of one provider; without it every provider is tested")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	words, code, ok := fs.First("config").Read(args, stdout, stderr)
	switch {
	case !ok:
		return code
	case len(words) != 1 || words[0] != "check":
		return fs.Misuse(stderr, "it is mitoshi auth check, with --config.")
	case *path == "":
		return fs.Misuse(stderr, "it needs --config.")
	}
	cfg, err := srvconfig.LoadConfig(*path)
	if err != nil {
		say(stderr, "mitoshi:", err)
		if firstRun(*path) {
			say(stderr, "mitoshi: this config has no GitHub App or OAuth client yet; run `mitoshi server --config "+*path+" --setup` first")
		}
		return 2
	}
	opt := authcheck.Options{Getenv: os.Getenv, Only: *only}
	if cfg.Auth.Enforced() {
		if opt.Bindings, err = bindingsOf(cfg); err != nil {
			say(stderr, "mitoshi:", err)
			return 2
		}
	}
	ctx, cancel := context.WithTimeout(ctx, authCheckTimeout)
	defer cancel()
	results := authcheck.Run(ctx, cfg, opt)
	if len(results) == 0 {
		return fs.Misuse(stderr, "the configuration has no provider with the id "+*only+".")
	}
	bad := 0
	for _, r := range results {
		if r.Failed() {
			bad++
		}
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"ok": bad == 0, "providers": results})
	} else {
		printAuthCheck(stdout, results, bad)
	}
	if bad > 0 {
		return 1
	}
	return 0
}

func printAuthCheck(w io.Writer, results []authcheck.Result, bad int) {
	const text = "                      "
	for _, r := range results {
		say(w, strings.TrimSpace(fmt.Sprintf("%s (%s) %s", r.Name, r.ID, r.Issuer)))
		for _, s := range r.Steps {
			say(w, fmt.Sprintf("  %-8s %-10s %s", s.Status, s.Name, s.Found))
			if s.Fix != "" && s.Status != auth.CheckOK {
				say(w, text+s.Fix)
			}
		}
		say(w, "  Register at the provider:")
		for _, a := range r.Register {
			say(w, fmt.Sprintf("    %-32s %s", a.Use, a.URL))
		}
		say(w, "  Guide: "+r.Guide)
		say(w)
	}
	if bad == 0 {
		say(w, "result: ready")
		return
	}
	say(w, fmt.Sprintf("result: %d of %d to fix", bad, len(results)))
}
