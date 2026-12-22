// Package report implements the analyze command: one run as JSON or Markdown, a step summary and a pull request comment.
package report

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/sampler"
)

const (
	exitFailure   = 1
	exitThreshold = 3
)

func exitCode(err error) int {
	if errors.Is(err, errThreshold) || errors.Is(err, errInterface) {
		return exitThreshold
	}
	return exitFailure
}

var errThreshold = errors.New("findings at or above the --fail-on severity")

type options struct {
	url     string
	format  string
	summary bool
	comment bool
	failOn  string
	notify  notifier

	status     bool
	statusName string
	limits     config.TestLimits

	minCoverage *float64
	maxNewA11y  *int
	say         func(string)
}

type notifier interface {
	Send(ctx context.Context, v model.RunView)
}

type viewer interface {
	RunView(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error)
}

type pullFinder interface {
	PullOfRun(ctx context.Context, run model.Run) (model.RunPull, bool, error)
}

type engineViewer struct {
	src model.Source
	eng *engine.Engine
	testReader
}

func (e engineViewer) WorkflowText(ctx context.Context, run model.Run) (string, error) {
	ws, ok := e.src.(model.WorkflowTextSource)
	if !ok {
		return "", errors.New("the source cannot read workflow files")
	}
	return ws.WorkflowText(ctx, run)
}

func (e engineViewer) RunView(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	run, err := e.src.GetRun(ctx, repo, id, attempt)
	if err != nil {
		return model.RunView{}, err
	}
	return e.eng.View(ctx, run)
}

// Main runs the analyze command and returns the process exit code.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	var o options
	var apiURL, configPath, serverURL, asidePath string
	fs := cli.New("analyze", "<run-url>", "Reads one run and prints what is slow, broken or flaky in it, for a person, a script or an AI agent.").First("format", "fail-on")
	fs.StringVar(&o.format, "format", "json", "`json|md|prompt`: data, a report, or a prompt that asks an AI agent for the fix")
	fs.BoolVar(&o.summary, "summary", false, "append the report to the summary of the job, $GITHUB_STEP_SUMMARY")
	fs.BoolVar(&o.comment, "comment", false, "keep one comment on the pull request up to date (needs pull-requests: write)")
	fs.BoolVar(&o.status, "status", false, "post the tests of the run as a commit status that a branch rule can require (needs statuses: write)")
	fs.StringVar(&o.statusName, "status-name", defaultStatusName, "`name` of that commit status, one for each workflow that posts it")
	fs.StringVar(&asidePath, "quarantine", "", "`file` with the tests in quarantine, whose failures are shown and count for nothing, or - for the standard input: what mitoshi tests quarantine list --format json prints")
	fs.StringVar(&o.failOn, "fail-on", "", "exit 3 when there is a finding of this `severity` or a higher one: critical, high, medium, low or info. Exit 1 is a failure at run time and 2 a wrong command")
	o.interfaceFlags(fs.Func)
	fs.StringVar(&apiURL, "api-url", "", "GitHub API `URL`, for GitHub Enterprise Server")
	fs.StringVar(&serverURL, "server", "", "read the run from the team server at this `URL`, with the session of mitoshi login")
	fs.StringVar(&configPath, "config", "", "configuration `file` (default: mitoshi.yaml or .json here, if there is one)")
	words, code, ok := fs.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	if len(words) != 1 {
		return fs.Misuse(stderr, "give it the address of one run, https://github.com/owner/name/actions/runs/123.")
	}
	o.url = words[0]
	if err := o.validate(); err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 2
	}
	repo, id, attempt, err := github.ParseRunURL(o.url)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 2
	}
	if serverURL != "" {
		if asidePath != "" {
			return fs.Misuse(stderr, "--quarantine is for the runs read from GitHub: a team server has its own list.")
		}
		return remoteAnalyze(ctx, o, serverURL, repo, id, attempt, stdout, stderr)
	}
	aside, err := readQuarantine(asidePath, time.Now())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 2
	}
	token, err := github.Token(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 1
	}
	c := github.NewClient(token, apiURL)
	src := github.NewSource(c)
	cfg, err := config.Open(configPath, ".", os.Getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 2
	}
	eng := engine.New(src, sampler.GitHubSamples(c))
	if err := cfg.Configure(eng); err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 2
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))
	n, err := cfg.Notifier(ctx, notify.Options{Getenv: os.Getenv, Now: time.Now, Logger: log})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 2
	}
	defer n.Close()
	o.notify, o.limits, o.say = n, cfg.TestLimits(), func(text string) { _, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %s\n", text) }
	v := engineViewer{src, eng, testReader{
		reports: github.NewDiagSource(src, c, nil), globs: cfg.TestArtifactGlobs(), here: os.Getenv("GITHUB_RUN_ID"), aside: aside, log: log,
	}}
	if err := execute(ctx, o, repo, id, attempt, v, c, os.Getenv("GITHUB_STEP_SUMMARY"), stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return exitCode(err)
	}
	return 0
}

func (o options) validate() error {
	if o.format != "json" && o.format != "md" && o.format != "prompt" {
		return fmt.Errorf("unknown --format %q", o.format)
	}
	if o.failOn != "" && model.SeverityRank(o.failOn) == 0 {
		return fmt.Errorf("unknown --fail-on severity %q", o.failOn)
	}
	return o.validStatus()
}

type document struct {
	model.Analysis
	Tests *testResults `json:"tests,omitempty"`
}

func execute(ctx context.Context, o options, repo string, id int64, attempt int, v viewer, api ghAPI, summaryPath string, stdout io.Writer) error {
	view, err := v.RunView(ctx, repo, id, attempt)
	if err != nil {
		return err
	}
	tests := testsOf(ctx, v, view.Run)
	ui := o.interfaceTests(ctx, v, view.Run, tests)
	md := tests.section(view.Run.URL, o.status) + ui.section(view.Run.URL) + Markdown(view)
	if o.format == "prompt" {
		in := PromptInput{View: view, Tests: tests.why()}
		if wt, ok := v.(interface {
			WorkflowText(context.Context, model.Run) (string, error)
		}); ok {
			in.WorkflowYAML, _ = wt.WorkflowText(ctx, view.Run)
		}
		if _, err := io.WriteString(stdout, Prompt(in)); err != nil {
			return err
		}
	} else if o.format == "md" {
		if _, err := io.WriteString(stdout, md); err != nil {
			return err
		}
	} else if err := writeJSON(stdout, document{normalize(view.Analysis), tests}); err != nil {
		return err
	}
	if o.summary {
		if summaryPath == "" {
			return errors.New("--summary needs GITHUB_STEP_SUMMARY")
		}
		if err := appendFile(summaryPath, md); err != nil {
			return err
		}
	}
	if err := o.publish(ctx, v, api, repo, view.Run, md, tests); err != nil {
		return err
	}
	if o.notify != nil {
		o.notify.Send(ctx, view)
	}
	var failed error
	if o.failOn != "" && hasAtLeast(view.Analysis.Findings, o.failOn) {
		failed = errThreshold
	}
	return errors.Join(failed, o.judgeInterface(ui))
}

func (o options) publish(ctx context.Context, v viewer, api ghAPI, repo string, run model.Run, md string, tests *testResults) error {
	var failed error
	if o.comment && run.SHA == "" {
		failed = errors.New("--comment: the run has no head SHA")
	} else if o.comment {
		var ofFork pullLookup
		if f, ok := v.(pullFinder); ok {
			ofFork = func(ctx context.Context) (model.RunPull, bool, error) { return f.PullOfRun(ctx, run) }
		}
		failed = upsertComments(ctx, api, repo, run, md, ofFork)
	}
	if o.status && tests != nil {
		failed = errors.Join(failed, tests.err, postStatus(ctx, api, repo, run, o.statusName, judge(*tests, o.limits)))
	}
	return failed
}

func hasAtLeast(fs []model.Finding, sev string) bool {
	min := model.SeverityRank(sev)
	for _, f := range fs {
		if r := model.SeverityRank(f.Severity); r > 0 && r >= min {
			return true
		}
	}
	return false
}

func normalize(a model.Analysis) model.Analysis {
	if a.Findings == nil {
		a.Findings = []model.Finding{}
	}
	if a.Coverage.Sources == nil {
		a.Coverage.Sources = []string{}
	}
	if a.Coverage.Skipped == nil {
		a.Coverage.Skipped = []model.Skipped{}
	}
	return a
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func appendFile(path, s string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(f, s+"\n"); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
