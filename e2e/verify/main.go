// Command verify queries a running Mitoshi API and checks what the synthetic workflows of e2e must have produced.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

type status string

const (
	pass status = "PASS"
	fail status = "FAIL"
	skip status = "SKIP"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
	exitSkip  = 3
)

type config struct {
	base        string
	server      string
	repo        string
	workflow    string
	run         int64
	attempt     int
	slowRun     int64
	cancelRun   int64
	offlineRun  int64
	pr          int
	sink        string
	rerun       bool
	withConfig  bool
	live        bool
	liveTimeout time.Duration
	budgetPct   float64
	bearerEnv   string
	bearer      string
}

type result struct {
	id     string
	name   string
	st     status
	detail string
}

type check struct {
	id   string
	name string
	need func(c config) string
	run  func(ctx context.Context, s *suite) (status, string)
}

type suite struct {
	cfg   config
	t     *target
	srv   *target
	views map[string]*viewDoc
	diags map[string]*diagnosis
	live  liveObservation
}

func parseFlags(args []string, getenv func(string) string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.base, "base", "http://127.0.0.1:7788", "base URL of the Mitoshi API under test")
	fs.StringVar(&c.server, "server", "", "base URL of the team server for /metrics and webhook counters (default: -base)")
	fs.StringVar(&c.repo, "repo", "versatile-sh/mitoshi", "repository the synthetic runs belong to")
	fs.StringVar(&c.workflow, "workflow", "e2e-synthetic", "workflow name of the synthetic run")
	fs.Int64Var(&c.run, "run", 0, "id of the e2e-synthetic run to verify")
	fs.IntVar(&c.attempt, "attempt", 1, "attempt of -run to verify")
	fs.Int64Var(&c.slowRun, "slow-run", 0, "id of a run dispatched with slow=true, for the regression checks")
	fs.Int64Var(&c.cancelRun, "cancel-run", 0, "id of the run that e2e-cancel superseded")
	fs.Int64Var(&c.offlineRun, "offline-run", 0, "id of an e2e-offline run queued for more than 10 minutes")
	fs.IntVar(&c.pr, "pr", 0, "number of the pull request whose head ran the synthetic workflow")
	fs.StringVar(&c.sink, "sink", "", "base URL of the e2e sink receiver, for the sink checks")
	fs.BoolVar(&c.rerun, "rerun", false, "the failed jobs of -run were re-run, so the flaky job passed in attempt 2")
	fs.BoolVar(&c.withConfig, "config", false, "the server runs with e2e/config/mitoshi.e2e.yaml")
	fs.BoolVar(&c.live, "live", false, "first watch -run while it executes, then verify it once it completes")
	fs.DurationVar(&c.liveTimeout, "live-timeout", 8*time.Minute, "longest wait for the run to complete in -live mode")
	fs.Float64Var(&c.budgetPct, "overhead-budget-pct", 5, "largest sampler CPU share of the job wall time that passes")
	fs.StringVar(&c.bearerEnv, "bearer-env", "MITOSHI_E2E_TOKEN", "environment variable with an optional bearer token for -base")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if c.run <= 0 {
		return c, fmt.Errorf("-run is required")
	}
	if c.attempt <= 0 {
		return c, fmt.Errorf("-attempt must be positive")
	}
	if c.server == "" {
		c.server = c.base
	}
	c.bearer = getenv(c.bearerEnv)
	return c, nil
}

func newSuite(c config, client *http.Client) *suite {
	return &suite{
		cfg:   c,
		t:     &target{c: client, base: c.base, bearer: c.bearer},
		srv:   &target{c: client, base: c.server, bearer: c.bearer},
		views: map[string]*viewDoc{},
		diags: map[string]*diagnosis{},
	}
}

func execute(ctx context.Context, s *suite, checks []check) []result {
	out := make([]result, 0, len(checks))
	for _, ch := range checks {
		if reason := ch.need(s.cfg); reason != "" {
			out = append(out, result{ch.id, ch.name, skip, reason})
			continue
		}
		st, detail := ch.run(ctx, s)
		out = append(out, result{ch.id, ch.name, st, detail})
	}
	return out
}

func render(w io.Writer, rs []result) int {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tSTATUS\tCHECK\tDETAIL")
	counts := map[status]int{}
	for _, r := range rs {
		counts[r.st]++
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.id, r.st, r.name, oneLine(r.detail))
	}
	tw.Flush()
	fmt.Fprintf(w, "\n%d PASS, %d FAIL, %d SKIP\n", counts[pass], counts[fail], counts[skip])
	switch {
	case counts[fail] > 0:
		return exitFail
	case counts[skip] > 0:
		return exitSkip
	}
	return exitOK
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

func main() {
	cfg, err := parseFlags(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(exitUsage)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.liveTimeout+10*time.Minute)
	defer cancel()
	s := newSuite(cfg, &http.Client{Timeout: 60 * time.Second})
	if cfg.live {
		s.observeLive(ctx)
	}
	os.Exit(render(os.Stdout, execute(ctx, s, allChecks())))
}
