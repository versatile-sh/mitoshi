package e2e

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	knownRuns = 50
	guesses   = 8
)

var likelyTests = regexp.MustCompile(`(?i)e2e|end.to.end|playwright|cypress|browser|test`)

type pullRun struct {
	run   model.Run
	known bool
	got   model.E2EComparison
	err   error
}

func (s *Service) workflowsWithTests(ctx context.Context, repo string) (map[string]bool, error) {
	runs, _, err := s.Runs(ctx, repo, model.E2EWindow{Runs: knownRuns})
	known := map[string]bool{}
	for _, r := range runs {
		known[strings.ToLower(r.Workflow)] = true
	}
	return known, err
}

func pick(runs []model.Run, known map[string]bool) (picked []pullRun, left int) {
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b model.Run) int { return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID)) })
	seen := map[string]bool{}
	var likely, others []pullRun
	for _, r := range runs {
		file := cmp.Or(r.WorkflowPath, r.Workflow)
		if seen[file] || model.NeverRan(r.Conclusion) {
			continue
		}
		seen[file] = true
		switch {
		case known[strings.ToLower(r.Workflow)]:
			picked = append(picked, pullRun{run: r, known: true})
		case likelyTests.MatchString(r.Workflow + " " + r.WorkflowPath):
			likely = append(likely, pullRun{run: r})
		default:
			others = append(others, pullRun{run: r})
		}
	}
	others = append(likely, others...)
	n := min(len(others), guesses)
	return append(picked, others[:n]...), len(others) - n
}

// Pull compares the newest run of each workflow on the head commit of a pull request, when it has browser tests, by the name of the workflow.
// It looks into every workflow known to have such tests and at most 8 others, and counts what ctx leaves no time for. A known workflow that is
// still going, or that failed and left no report, comes back without any tool.
func (s *Service) Pull(ctx context.Context, pr model.PRSummary) (model.E2EPullReport, error) {
	out := model.E2EPullReport{Repo: pr.Repo, Number: pr.Number, SHA: pr.HeadSHA, Runs: []model.E2EComparison{}}
	src := s.bases(pr.Repo)
	if src == nil || pr.HeadSHA == "" {
		return out, nil
	}
	runs, err := src.RunsOf(ctx, pr.Repo, pr.HeadSHA)
	if err != nil {
		return out, late(ctx, err)
	}
	known, err := s.workflowsWithTests(ctx, pr.Repo)
	if err != nil {
		return out, late(ctx, err)
	}
	def, err := s.defaultBranch(ctx, pr.Repo)
	picked, left := pick(runs, known)
	var wg sync.WaitGroup
	for i := range picked {
		p := &picked[i]
		if err == nil && model.RefClassOf(p.run, def) != model.RefDefault {
			s.asked.targets.kept.Put(keyOf(p.run.RunRef), e2ebase.Of(model.RunPull{Number: pr.Number, Base: pr.Base}, def))
		}
		wg.Go(func() { p.got, p.err = s.Compare(ctx, p.run) })
	}
	wg.Wait()
	for _, p := range picked {
		switch {
		case errors.Is(p.err, ErrReading) && p.known:
			out.Reading++
		case errors.Is(p.err, ErrReading):
			out.Looking++
		case p.err != nil:
			left++
			s.cfg.Log.WarnContext(ctx, "browser tests of a pull request unavailable", "repo", pr.Repo, "run", p.run.ID, "err", p.err.Error())
		case len(p.got.Runs) > 0 || (p.known && (p.got.Running || e2estats.Broke(p.run))):
			out.Runs = append(out.Runs, p.got)
		}
	}
	out.NotRead = left
	slices.SortStableFunc(out.Runs, func(a, b model.E2EComparison) int {
		return cmp.Compare(strings.ToLower(a.Workflow), strings.ToLower(b.Workflow))
	})
	return out, nil
}
