package report

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const browserWait = 5 * time.Minute

type browserSource interface {
	model.E2ESource
	model.E2EBaseSource
	model.UISource
	model.ArtifactSource
	GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error)
}

type browserReader struct {
	reports browserSource
	globs   []string
	here    string
	log     *slog.Logger
}

type browserViewer interface {
	BrowserTests(ctx context.Context, run model.Run) (model.E2EComparison, error)
}

type browserTests struct {
	c   model.E2EComparison
	err error
}

func (t browserTests) found() bool { return len(t.c.Runs) > 0 }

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

func (b browserReader) read(ctx context.Context, run model.Run) (model.E2ERunReport, error) {
	rec, err := b.reports.E2EReport(ctx, run, b.globs)
	return rec.Report(), err
}

func (b browserReader) target(ctx context.Context, run model.Run, f e2ebase.Finder) e2ebase.Target {
	def, err := b.reports.DefaultBranch(ctx, run.Repo)
	if err != nil {
		b.log.Warn("the default branch is not known, so there is nothing to compare browser tests with", "err", err.Error())
	}
	to, err := f.Target(ctx, run, def)
	if err != nil {
		b.log.Warn("the pull request of the run is not known, comparing browser tests with the default branch", "err", err.Error())
	}
	return to
}

func (b browserReader) PullOfRun(ctx context.Context, run model.Run) (model.RunPull, bool, error) {
	return b.reports.PullOfRun(ctx, run)
}

func (b browserReader) BrowserTests(ctx context.Context, run model.Run) (model.E2EComparison, error) {
	ctx, cancel := context.WithTimeout(ctx, browserWait)
	defer cancel()
	c, err := b.compare(ctx, settled(run, b.here))
	if err != nil {
		err = fmt.Errorf("read the browser test reports: %w", err)
		b.log.Warn("the browser tests of the run are not available", "err", err.Error())
	}
	return c, err
}

func (b browserReader) compare(ctx context.Context, run model.Run) (model.E2EComparison, error) {
	rep, err := b.read(ctx, run)
	if err != nil || len(rep.Runs) == 0 {
		return e2ebase.Compare(run, rep, e2ebase.Target{}, nil, nil), err
	}
	f := e2ebase.Finder{Source: b.reports, Read: b.read, Jobs: func(ctx context.Context, r model.Run) (model.Run, error) {
		return b.reports.GetRun(ctx, r.Repo, r.ID, r.Attempt)
	}}
	to := b.target(ctx, run, f)
	bases, err := f.Find(ctx, run, to, rep.Runs)
	if err != nil {
		return model.E2EComparison{}, err
	}
	e2ebase.Annotate(run, rep, to, bases)
	return e2ebase.Compare(run, rep, to, bases, nil), nil
}

func (o options) browserTests(ctx context.Context, v viewer, run model.Run) browserTests {
	bv, ok := v.(browserViewer)
	if !ok || (o.format != "md" && !o.summary && !o.comment && !o.status) {
		return browserTests{}
	}
	c, err := bv.BrowserTests(ctx, run)
	return browserTests{c, err}
}
