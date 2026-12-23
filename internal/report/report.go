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
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/runref"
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
	format  string
	screen  cli.Screen
	summary bool
	comment bool
	failOn  string
	notify  telling

	status     bool
	statusName string
	limits     config.TestLimits

	minCoverage *float64
	maxNewA11y  *int
	say         func(string)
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
	getenv := os.Getenv
	fs := cli.New("analyze", "[<run>]", "Says why a run failed, where its time went and what to change, for a person, a script or an AI agent.").
		Example("mitoshi analyze", "the newest run of the branch you are on, inside a clone").
		Example("mitoshi analyze https://github.com/owner/name/actions/runs/123", "this run").
		Example("mitoshi analyze owner/name#12 --format prompt | claude -p", "let an AI agent repair the newest run of a pull request").First("format", "fail-on")
	fs.StringVar(&o.format, "format", "", "`text|json|md|prompt`: text for a person, data for a program, a report in Markdown, or a prompt that asks an AI agent for the fix. Without it a terminal gets text, a file and a pipe get json")
	fs.BoolVar(&o.summary, "summary", false, "append the report to the summary of the job, $GITHUB_STEP_SUMMARY")
	fs.BoolVar(&o.comment, "comment", false, "keep one comment on the pull request up to date (needs pull-requests: write)")
	fs.BoolVar(&o.status, "status", false, "post the tests of the run as a commit status that a branch rule can require (needs statuses: write)")
	fs.StringVar(&o.statusName, "status-name", defaultStatusName, "`name` of that commit status, one for each workflow that posts it")
	fs.StringVar(&asidePath, "quarantine", "", "`file` with the tests in quarantine, whose failures are shown and count for nothing, or - for the standard input: what mitoshi tests quarantine list --format json prints")
	fs.StringVar(&o.failOn, "fail-on", "", "exit 3 when there is a finding of this `severity` or a higher one: critical, high, medium, low or info. Exit 1 is a failure at run time and 2 a wrong command")
	o.interfaceFlags(fs.Func)
	o.notify.flag(fs.FlagSet, getenv)
	fs.StringVar(&apiURL, "api-url", "", "GitHub API `URL`, for GitHub Enterprise Server (default $GITHUB_API_URL, else the one of github.com)")
	fs.StringVar(&serverURL, "server", "", "read the run from the team server at this `URL`, with the session of mitoshi login")
	fs.StringVar(&configPath, "config", "", "configuration `file` (default: mitoshi.yaml or .json here, if there is one)")
	words, code, ok := fs.Read(args, stdout, stderr)
	if !ok {
		return code
	}
	apiURL = github.APIURL(apiURL, getenv)
	o.screen = cli.ScreenOf(stdout, getenv)
	o.say = func(text string) { _, _ = fmt.Fprintf(stderr, "mitoshi analyze: %s\n", text) }
	if o.format == "" {
		o.format = formatFor(o.screen)
	}
	if err := o.validate(); err != nil {
		return fs.Misuse(stderr, cli.Sentence(err))
	}
	target, err := runref.Read(ctx, words, ".")
	if err != nil {
		return fs.Misuse(stderr, cli.Sentence(err))
	}
	if serverURL != "" {
		if asidePath != "" {
			return fs.Misuse(stderr, "--quarantine is for the runs read from GitHub: a team server has its own list.")
		}
		return remoteAnalyze(ctx, o, serverURL, target, stdout)
	}
	aside, err := readQuarantine(asidePath, time.Now())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi analyze: %v\n", err)
		return 2
	}
	token, err := github.Token(ctx, apiURL)
	if err != nil {
		o.say("no GitHub token found. " + github.NoTokenHelp)
		return 1
	}
	c := github.NewClient(token, apiURL)
	src := github.NewDiagSource(github.NewSource(c), c, nil)
	cfg, err := config.Open(configPath, ".", getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi analyze: %v\n", err)
		return 2
	}
	eng := engine.New(src, sampler.GitHubSamples(c))
	if err := cfg.Configure(eng); err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi analyze: %v\n", err)
		return 2
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))
	stop, err := o.notify.start(ctx, cfg, notify.Options{Getenv: getenv, Now: time.Now, Logger: log}, o.say)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi analyze: %v\n", err)
		return 2
	}
	defer stop()
	o.limits = cfg.TestLimits()
	v := engineViewer{src, eng, testReader{
		reports: src, globs: cfg.TestArtifactGlobs(), here: getenv("GITHUB_RUN_ID"), aside: aside, log: log,
	}}
	return o.run(ctx, target, src, v, c, stdout)
}

func (o options) run(ctx context.Context, t runref.Target, from runref.Lister, v viewer, c *github.Client, stdout io.Writer) int {
	err := func() error {
		if err := t.OnGitHub(); err != nil {
			return err
		}
		if !t.Exact() {
			found, err := runref.Find(ctx, from, t)
			if err != nil {
				return github.Explain(err)
			}
			o.say(found.String() + ".")
			t = found.Target()
		}
		return execute(ctx, o, t.Repo, t.ID, t.Attempt, v, c, os.Getenv("GITHUB_STEP_SUMMARY"), stdout)
	}()
	if err == nil {
		return 0
	}
	o.say(err.Error())
	return exitCode(err)
}

const (
	formatText   = "text"
	formatJSON   = "json"
	formatMD     = "md"
	formatPrompt = "prompt"
)

var (
	formats    = []string{formatText, formatJSON, formatMD, formatPrompt}
	severities = []string{model.SeverityCritical, model.SeverityHigh, model.SeverityMedium, model.SeverityLow, model.SeverityInfo}
)

func formatFor(s cli.Screen) string {
	if s.Terminal {
		return formatText
	}
	return formatJSON
}

func (o options) validate() error {
	if !slices.Contains(formats, o.format) {
		return cli.Choice("--format", o.format, formats)
	}
	if o.failOn != "" && model.SeverityRank(o.failOn) == 0 {
		return cli.Choice("--fail-on", o.failOn, severities)
	}
	return o.validStatus()
}

type document struct {
	Schema     string           `json:"schema"`
	Run        model.RunRef     `json:"run"`
	URL        string           `json:"url,omitempty"`
	Status     model.Status     `json:"status"`
	Conclusion model.Conclusion `json:"conclusion,omitempty"`
	Failures   []failureDoc     `json:"failures"`
	model.Analysis
	Tests *testResults `json:"tests,omitempty"`
}

func documentOf(v model.RunView, tests *testResults) document {
	a := normalize(v.Analysis)
	return document{
		Schema: a.Schema, Run: a.Run, URL: a.URL, Status: a.Status, Conclusion: v.Run.Conclusion,
		Failures: failureDocs(v), Analysis: a, Tests: tests,
	}
}

func execute(ctx context.Context, o options, repo string, id int64, attempt int, v viewer, api ghAPI, summaryPath string, stdout io.Writer) error {
	view, err := v.RunView(ctx, repo, id, attempt)
	if err != nil {
		return github.Explain(err)
	}
	tests := testsOf(ctx, v, view.Run)
	ui := o.interfaceTests(ctx, v, view.Run, tests)
	md := tests.section(view.Run.URL, o.status) + ui.section(view.Run.URL) + markdown(view, tests)
	if o.format == formatPrompt {
		in := PromptInput{View: view, Tests: tests.why()}
		if wt, ok := v.(interface {
			WorkflowText(context.Context, model.Run) (string, error)
		}); ok {
			in.WorkflowYAML, _ = wt.WorkflowText(ctx, view.Run)
		}
		if _, err := io.WriteString(stdout, Prompt(in)); err != nil {
			return err
		}
	} else if o.format == formatMD {
		if _, err := io.WriteString(stdout, md); err != nil {
			return err
		}
	} else if o.format == formatText {
		if _, err := io.WriteString(stdout, text(view, tests, o.screen)); err != nil {
			return err
		}
	} else if err := writeJSON(stdout, documentOf(view, tests)); err != nil {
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
	o.tell(ctx, view)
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
