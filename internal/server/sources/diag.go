package sources

import (
	"context"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// DiagSource is a source that can serve job logs, annotations, check suites and webhook deliveries.
type DiagSource interface {
	JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error)
	Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error)
	CheckSuites(ctx context.Context, repo, sha string) ([]model.CheckSuite, error)
	Deliveries(ctx context.Context, from, to time.Time) ([]model.DeliveryIssue, error)
}

// DiagFor returns the diagnostics source behind src for repo, unwrapping a Mux.
func DiagFor(src model.Source, repo string) (DiagSource, bool) {
	if m, ok := src.(Mux); ok {
		src = m.Pick(repo)
	}
	d, ok := src.(DiagSource)
	return d, ok
}

// TokenSourceOf names the environment variable that supplies the GitHub token, "gh" for a CLI token, or "none".
func TokenSourceOf(getenv func(string) string, hasToken bool) string {
	for _, name := range []string{"MITOSHI_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		if strings.TrimSpace(getenv(name)) != "" {
			return name
		}
	}
	if hasToken {
		return "gh"
	}
	return "none"
}

// RunTests delegates to the picked source and returns no cases when it keeps no test reports.
func (m Mux) RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error) {
	t, ok := m.Pick(repo).(TestReportSource)
	if !ok {
		return model.RunTests{Cases: []model.TestCase{}}, nil
	}
	return t.RunTests(ctx, repo, runID, globs)
}

// TestReportSource is a source that can serve the parsed test report of a run.
type TestReportSource interface {
	RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error)
}
