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
	"github.com/versatile-sh/mitoshi/internal/runref"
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

func remoteAnalyze(ctx context.Context, o options, server string, target runref.Target, stdout io.Writer) int {
	if o.comment || o.status {
		o.say("--comment and --status need GitHub access and cannot be combined with --server.")
		return 2
	}
	if o.notify.on && o.notify.asked {
		o.say("--notify is for a run read from GitHub: a team server tells its own destinations.")
		return 2
	}
	if o.minCoverage != nil || o.maxNewA11y != nil {
		o.say("--min-interface-coverage and --max-new-a11y need GitHub access and cannot be combined with --server.")
		return 2
	}
	c, err := remote.Open(server, os.Getenv, os.UserHomeDir, time.Now())
	if err != nil {
		o.say(err.Error())
		return 1
	}
	return o.run(ctx, target, c, remoteViewer{c}, nil, stdout)
}
