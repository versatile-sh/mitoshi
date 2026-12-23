package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/quarantine"
)

const testsWait = 5 * time.Minute

const unreadTests = "the test reports of the run could not be read"

type testSource interface {
	model.E2ESource
	model.E2EBaseSource
	model.UISource
	model.ArtifactSource
	GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error)
}

type testReader struct {
	reports testSource
	globs   []string
	here    string
	aside   model.Quarantine
	log     *slog.Logger
}

type testViewer interface {
	Tests(ctx context.Context, run model.Run) (testResults, error)
}

type testResults struct {
	model.E2EComparison
	Causes      []model.E2ECause `json:"causes"`
	CausesTotal int              `json:"causes_total"`
	Error       string           `json:"error,omitempty"`

	err error
}

func (t testResults) found() bool { return len(t.Runs) > 0 }

func (t *testResults) why() model.E2ECauses {
	if t == nil {
		return model.E2ECauses{}
	}
	return model.E2ECauses{Causes: t.Causes, Total: t.CausesTotal}
}

func settled(run model.Run, here string) model.Run {
	open := 0
	for _, j := range run.Jobs {
		if j.Status != model.StatusCompleted {
			open++
		}
	}
	if open == 1 && here == strconv.FormatInt(run.ID, 10) {
		run.Status = model.StatusCompleted
	}
	return run
}

func (b testReader) read(ctx context.Context, run model.Run) (model.E2ERunReport, error) {
	rec, err := b.reports.E2EReport(ctx, run, b.globs)
	return rec.Report(), err
}

func (b testReader) target(ctx context.Context, run model.Run, f e2ebase.Finder) e2ebase.Target {
	def, err := b.reports.DefaultBranch(ctx, run.Repo)
	if err != nil {
		b.log.Warn("the default branch is not known, so there is nothing to compare the tests with", "err", err.Error())
	}
	to, err := f.Target(ctx, run, def)
	if err != nil {
		b.log.Warn("the pull request of the run is not known, comparing the tests with the default branch", "err", err.Error())
	}
	return to
}

func (b testReader) PullOfRun(ctx context.Context, run model.Run) (model.RunPull, bool, error) {
	return b.reports.PullOfRun(ctx, run)
}

func (b testReader) Tests(ctx context.Context, run model.Run) (testResults, error) {
	ctx, cancel := context.WithTimeout(ctx, testsWait)
	defer cancel()
	t, err := b.compare(ctx, settled(run, b.here))
	if err != nil {
		err = fmt.Errorf("read the test reports: %w", err)
		b.log.Warn("the tests of the run are not available", "err", err.Error())
	}
	return t, err
}

func (b testReader) compare(ctx context.Context, run model.Run) (testResults, error) {
	rec, err := b.reports.E2EReport(ctx, run, b.globs)
	rep := rec.Report()
	if err != nil || len(rep.Runs) == 0 {
		return testResults{E2EComparison: e2ebase.Compare(run, rep, e2ebase.Target{}, nil, nil)}, err
	}
	f := e2ebase.Finder{Source: b.reports, Read: b.read, Jobs: func(ctx context.Context, r model.Run) (model.Run, error) {
		return b.reports.GetRun(ctx, r.Repo, r.ID, r.Attempt)
	}}
	to := b.target(ctx, run, f)
	bases, err := f.Find(ctx, run, to, rep.Runs)
	if err != nil {
		return testResults{}, err
	}
	e2ebase.Annotate(run, rep, to, bases)
	b.aside.Mark(e2ebase.TestsOf(rep))
	causes := e2estats.Causes(rep, rec.Details())
	out := testResults{E2EComparison: e2ebase.Compare(run, rep, to, bases, nil), Causes: causes.Causes, CausesTotal: causes.Total}
	out.CanReadDetail = true
	return out, nil
}

func testsOf(ctx context.Context, v viewer, run model.Run) *testResults {
	tv, ok := v.(testViewer)
	if !ok {
		return nil
	}
	t, err := tv.Tests(ctx, run)
	if errors.Is(err, errNoTests) {
		return nil
	}
	if t.err = err; err != nil {
		t.Error = unreadTests
	}
	if t.Runs == nil {
		t.Runs = []model.E2EToolComparison{}
	}
	if t.Coverage == nil {
		t.Coverage = []model.CoverageNote{}
	}
	if t.Causes == nil {
		t.Causes = []model.E2ECause{}
	}
	return &t
}

func readQuarantine(path string, now time.Time) (model.Quarantine, error) {
	if path == "" {
		return model.Quarantine{}, nil
	}
	var in io.ReadCloser = os.Stdin
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return model.Quarantine{}, fmt.Errorf("--quarantine: %w. mitoshi tests quarantine list --format json writes such a file", cli.Unread(path, err))
		}
		in = f
	}
	defer func() { _ = in.Close() }()
	entries, err := quarantine.Read(in)
	if err != nil {
		return model.Quarantine{}, fmt.Errorf("--quarantine: %w", err)
	}
	return model.NewQuarantine(entries, now), nil
}
