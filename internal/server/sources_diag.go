package server

import (
	"context"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type diagSource interface {
	JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error)
	Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error)
	CheckSuites(ctx context.Context, repo, sha string) ([]model.CheckSuite, error)
	Deliveries(ctx context.Context, from, to time.Time) ([]model.DeliveryIssue, error)
}

func (s *Server) diagSource(repo string) (diagSource, bool) {
	src := s.deps.Source
	if m, ok := src.(sourceMux); ok {
		src = m.pick(repo)
	}
	d, ok := src.(diagSource)
	return d, ok
}

func tokenSourceOf(getenv func(string) string, hasToken bool) string {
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

func (m sourceMux) RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error) {
	t, ok := m.pick(repo).(testReportSource)
	if !ok {
		return model.RunTests{Cases: []model.TestCase{}}, nil
	}
	return t.RunTests(ctx, repo, runID, globs)
}

type testReportSource interface {
	RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error)
}
