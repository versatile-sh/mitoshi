package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/remote"
)

var errNoTests = errors.New("the server does not answer for the tests of a run")

type remoteViewer struct{ *remote.Client }

func absent(err error) bool {
	var refused *remote.StatusError
	return errors.As(err, &refused) && refused.Code == http.StatusNotFound
}

func (v remoteViewer) Tests(ctx context.Context, run model.Run) (testResults, error) {
	ctx, cancel := context.WithTimeout(ctx, testsWait)
	defer cancel()
	c, err := v.Comparison(ctx, run.RunRef)
	if absent(err) {
		return testResults{}, errNoTests
	}
	if err != nil {
		return testResults{}, fmt.Errorf("read the tests from the server: %w", err)
	}
	why, err := v.Causes(ctx, run.RunRef)
	if absent(err) {
		err = nil
	}
	return testResults{E2EComparison: c, Causes: why.Causes, CausesTotal: why.Total}, err
}

func remoteAnalyze(ctx context.Context, o options, server, repo string, id int64, attempt int, stdout, stderr io.Writer) int {
	if o.comment || o.status {
		_, _ = fmt.Fprintln(stderr, "mitoshi: analyze: --comment and --status need GitHub access and cannot be combined with --server")
		return 2
	}
	if o.minCoverage != nil || o.maxNewA11y != nil {
		_, _ = fmt.Fprintln(stderr, "mitoshi: analyze: --min-interface-coverage and --max-new-a11y need GitHub access and cannot be combined with --server")
		return 2
	}
	c, err := remote.Open(server, os.Getenv, os.UserHomeDir, time.Now())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return 1
	}
	if err := execute(ctx, o, repo, id, attempt, remoteViewer{c}, nil, os.Getenv("GITHUB_STEP_SUMMARY"), stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return exitCode(err)
	}
	return 0
}
