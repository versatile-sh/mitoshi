package e2e

import (
	"context"

	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	newestRows   = 10
	joinAttempts = 10
)

// Newest returns the newest run of repo with stored browser tests, on its default branch or on the branch with exactly the given name.
// A pull request never counts, and an older run does not become the newest one because it ran again.
func (s *Service) Newest(ctx context.Context, repo, workflow, branch string) (newest model.E2ERunSummary, found bool, err error) {
	if s.store == nil {
		return newest, false, nil
	}
	classes := []string{model.RefDefault}
	if branch != "" {
		classes = append(classes, model.RefOther)
	}
	for _, class := range classes {
		rows, _, err := s.store.E2ERuns(ctx, repo, model.E2EWindow{RefClass: class, Workflow: workflow, Branch: branch, Runs: newestRows})
		if err != nil {
			return model.E2ERunSummary{}, false, err
		}
		for _, row := range rows {
			if !found || row.RunID > newest.RunID || row.RunID == newest.RunID && row.RunAttempt > newest.RunAttempt {
				newest, found = row, true
			}
		}
	}
	return newest, found, nil
}

// Verdict says how the tests of a stored run ended, joining its newest attempts.
func (s *Service) Verdict(ctx context.Context, run model.E2ERunSummary) (e2estats.Verdict, error) {
	var judge e2estats.Judge
	aside := s.quarantine(ctx, run.Repo)
	for n := run.RunAttempt; n > max(0, run.RunAttempt-joinAttempts); n-- {
		rep, ok, err := s.store.E2ERun(ctx, model.RunRef{Provider: "github", Repo: run.Repo, ID: run.RunID, Attempt: n})
		if err != nil {
			return e2estats.Verdict{}, err
		}
		if ok {
			aside.Mark(e2ebase.TestsOf(rep))
			judge.Add(rep)
		}
	}
	return judge.Verdict(), nil
}
