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
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/versatile-sh/mitoshi/internal/cli"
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

func parseFlags(args []string, getenv func(string) string, stdout io.Writer) (config, error) {
	var c config
	var wrong strings.Builder
	fs := cli.New("sample", "", "Records the CPU, memory, disk and tests of a job while it runs. The mitoshi action starts and stops it for you. It never fails the job: a wrong flag is an annotation, and it still exits 0.").
		Example("mitoshi sample --background", "start it in the first step of a job").
		Example("mitoshi sample --stop", "end it in the last step and write what is left").First("background", "stop", "relay", "out")
	fs.DurationVar(&c.interval, "interval", defaultInterval, "time between two samples")
	fs.StringVar(&c.out, "out", filepath.Join(tempDir(getenv), "mitoshi-samples.ndjson"), "write the samples to this NDJSON `file`")
	fs.StringVar(&c.relay, "relay", "none", "`checkrun|otlp|none`: how the samples go out while the job runs")
	fs.StringVar(&c.endpoint, "endpoint", "", "`URL` of the server that the otlp relay sends to")
	fs.StringVar(&c.audience, "audience", getenv(AudienceEnv), "OIDC `audience` of the ingest token, the same as oidc.audience of the server (default mitoshi)")
	fs.BoolVar(&c.background, "background", false, "go on in the background and return at once")
	fs.BoolVar(&c.stop, "stop", false, "stop the one in the background and write what is left")
	fs.BoolVar(&c.summary, "summary", false, "with --stop, append the footprint to the summary of the job")
	fs.BoolVar(&c.vtcRecords, "vtc-records", true, "with --stop, copy the run records that vtc wrote during the job into the folder of the artifact")
	fs.StringVar(&c.mark, "mark", "", "`name` of the workflow step that starts now; the samples after it carry it")
	fs.StringVar(&c.progressFile, "progress-file", "", "`file` that the test runner also writes its output to")
	fs.StringVar(&c.progressFormat, "progress-format", "auto", "`format` of that file: gojson, vtc, junit, trx, jest, tap, libtest, specs or auto")
	fs.StringVar(&c.progressPlan, "progress-plan", "", "plan.json of vtc, a `file`, for the total of a shard")
	fs.IntVar(&c.progressTotal, "progress-total", 0, "expected `number` of tests, 0 when it is not known")
	fs.IntVar(&c.progressShard, "progress-shard", 0, "`index` of the vtc shard")
	if _, _, ok := fs.Read(args, stdout, &wrong); !ok {
		if problem, _, found := strings.Cut(wrong.String(), "\n"); found {
			return c, errors.New(problem)
		}
		return c, flag.ErrHelp
	}
	if c.interval < minInterval {
		c.interval = minInterval
	}
	if relays := []string{"none", "checkrun", "otlp"}; !slices.Contains(relays, c.relay) {
		return c, cli.Choice("--relay", c.relay, relays)
	}
	return c, nil
}

func (c config) forPeople(getenv func(string) string) string {
	switch {
	case c.mark != "" || c.background:
		return ""
	case !c.stop:
		return fmt.Sprintf("This records the machine every %s into %s, until Ctrl+C.\nTo record one command and see it in the dashboard, use mitoshi run -- <command>.\n", c.interval, c.out)
	case readPID(c.pidFile(getenv)) > 0:
		return ""
	}
	return "Nothing records in the background here. mitoshi sample --background starts it.\n"
}

// Main runs the sampler command and returns the process exit code; it returns 0 on every error so a job never fails because of it.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	getenv := os.Getenv
	cfg, err := parseFlags(args, getenv, stdout)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			errorf(stderr, "invalid options, the sampler did not start: %v", err)
		}
		return 0
	}
	if term.IsTerminal(os.Stderr.Fd()) {
		_, _ = io.WriteString(stderr, cfg.forPeople(getenv))
	}
	var runErr error
	switch {
	case cfg.mark != "":
		runErr = writeMark(cfg.markFile(getenv), cfg.mark)
	case cfg.stop:
		runErr = stopSampler(ctx, cfg, getenv, stderr)
	case cfg.background:
		runErr = startBackground(cfg, getenv)
	default:
		runErr = runForeground(ctx, cfg, getenv, stderr)
	}
	if runErr != nil {
		warnf(stderr, "%v", runErr)
	}
	return 0
}
