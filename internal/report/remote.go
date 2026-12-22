package report

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/versatile-sh/mitoshi/internal/remote"
)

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
	if err := execute(ctx, o, repo, id, attempt, c, nil, os.Getenv("GITHUB_STEP_SUMMARY"), stdout); err != nil {
		_, _ = fmt.Fprintf(stderr, "mitoshi: analyze: %v\n", err)
		return exitCode(err)
	}
	return 0
}
