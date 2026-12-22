// Package sampler runs inside a CI job, samples the runner cheaply and relays the series live; it also reads the series back from GitHub.
package sampler

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	defaultInterval = 2 * time.Second
	minInterval     = 250 * time.Millisecond
	stopWait        = 10 * time.Second
)

type config struct {
	interval       time.Duration
	out            string
	relay          string
	endpoint       string
	audience       string
	background     bool
	stop           bool
	summary        bool
	vtcRecords     bool
	mark           string
	progressFile   string
	progressFormat string
	progressPlan   string
	progressTotal  int
	progressShard  int
}

func tempDir(getenv func(string) string) string {
	if d := getenv("RUNNER_TEMP"); d != "" {
		return d
	}
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("mitoshi-%d", os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return os.TempDir()
	}
	return dir
}

func (c config) pidFile(getenv func(string) string) string {
	return filepath.Join(tempDir(getenv), "mitoshi-sampler.pid")
}

func (c config) stopFile(getenv func(string) string) string {
	return filepath.Join(tempDir(getenv), "mitoshi-sampler.stop")
}

func (c config) markFile(getenv func(string) string) string {
	return filepath.Join(tempDir(getenv), "mitoshi-sampler.step")
}

func (c config) logFile(getenv func(string) string) string {
	return filepath.Join(tempDir(getenv), "mitoshi-sampler.log")
}

func (c config) childArgs() []string {
	a := []string{"--interval", c.interval.String(), "--out", c.out, "--relay", c.relay, "--progress-format", c.progressFormat,
		"--progress-total", strconv.Itoa(c.progressTotal), "--progress-shard", strconv.Itoa(c.progressShard)}
	for _, kv := range [][2]string{{"--endpoint", c.endpoint}, {"--audience", c.audience}, {"--progress-file", c.progressFile}, {"--progress-plan", c.progressPlan}} {
		if kv[1] != "" {
			a = append(a, kv[0], kv[1])
		}
	}
	return a
}

func parseFlags(args []string, getenv func(string) string, stderr io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("sample", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.DurationVar(&c.interval, "interval", defaultInterval, "time between samples")
	fs.StringVar(&c.out, "out", filepath.Join(tempDir(getenv), "mitoshi-samples.ndjson"), "NDJSON file the samples are written to")
	fs.StringVar(&c.relay, "relay", "none", "live relay: checkrun, otlp or none")
	fs.StringVar(&c.endpoint, "endpoint", "", "ingest server URL for the otlp relay")
	fs.StringVar(&c.audience, "audience", getenv(AudienceEnv), "OIDC audience of the ingest token; must equal oidc.audience of the server (default mitoshi)")
	fs.BoolVar(&c.background, "background", false, "detach and return at once")
	fs.BoolVar(&c.stop, "stop", false, "stop the background sampler and flush")
	fs.BoolVar(&c.summary, "summary", false, "with --stop, append the footprint to the step summary")
	fs.BoolVar(&c.vtcRecords, "vtc-records", true, "with --stop, copy the vtc run records written during the job into the artifact folder")
	fs.StringVar(&c.mark, "mark", "", "name of the workflow step that starts now; later samples carry it")
	fs.StringVar(&c.progressFile, "progress-file", "", "file the test runner tees its output into")
	fs.StringVar(&c.progressFormat, "progress-format", "auto", "gojson, vtc, junit, trx, jest, tap, libtest, specs or auto")
	fs.StringVar(&c.progressPlan, "progress-plan", "", "vtc plan.json, for the total of a shard")
	fs.IntVar(&c.progressTotal, "progress-total", 0, "expected number of tests, 0 when unknown")
	fs.IntVar(&c.progressShard, "progress-shard", 0, "vtc shard index")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if c.interval < minInterval {
		c.interval = minInterval
	}
	switch c.relay {
	case "none", "checkrun", "otlp":
	default:
		return c, fmt.Errorf("unknown relay %q", c.relay)
	}
	return c, nil
}

// Main runs the sampler command and returns the process exit code; it returns 0 on every error so a job never fails because of it.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cfg, err := parseFlags(args, os.Getenv, stderr)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			errorf(stderr, "invalid options, the sampler did not start: %v", err)
		}
		return 0
	}
	var runErr error
	switch {
	case cfg.mark != "":
		runErr = writeMark(cfg.markFile(os.Getenv), cfg.mark)
	case cfg.stop:
		runErr = stopSampler(ctx, cfg, os.Getenv, stderr)
	case cfg.background:
		runErr = startBackground(cfg, os.Getenv)
	default:
		runErr = runForeground(ctx, cfg, os.Getenv, stderr)
	}
	if runErr != nil {
		warnf(stderr, "%v", runErr)
	}
	return 0
}
