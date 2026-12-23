package e2e

import (
	"context"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func (s *Service) bases(repo string) model.E2EBaseSource {
	src, ok := s.source(repo).(model.E2EBaseSource)
	if !ok {
		return nil
	}
	return rememberedBase{src, s.asked}
}

func (s *Service) finder(repo string) e2ebase.Finder {
	f := e2ebase.Finder{Read: s.raw, Jobs: s.endings}
	if src := s.bases(repo); src != nil {
		f.Source = src
	}
	if s.store != nil {
		f.Stored = func(ctx context.Context, w model.E2EWindow) ([]model.E2ERunSummary, error) {
			runs, _, err := s.store.E2ERuns(ctx, repo, w)
			return runs, err
		}
	}
	return f
}

func (s *Service) defaultBranch(ctx context.Context, repo string) (string, error) {
	if b := s.cfg.Branches.Get(repo); b != "" {
		return b, nil
	}
	src := s.bases(repo)
	if src == nil {
		return "", nil
	}
	b, err := src.DefaultBranch(ctx, repo)
	if err == nil {
		s.cfg.Branches.Set(repo, b)
	}
	return b, err
}

func (s *Service) target(ctx context.Context, run model.Run) e2ebase.Target {
	t, err := s.asked.targets.get(ctx, keyOf(run.RunRef), func(ctx context.Context) (e2ebase.Target, error) {
		def, err := s.defaultBranch(ctx, run.Repo)
		if err != nil {
			return e2ebase.Target{}, err
		}
		return s.finder(run.Repo).Target(ctx, run, def)
	})
	if err != nil {
		s.cfg.Log.WarnContext(ctx, "base branch of a run unavailable", "repo", run.Repo, "run", run.ID, "err", err.Error())
		return e2ebase.Of(model.RunPull{}, s.cfg.Branches.Get(run.Repo))
	}
	return t
}

func (s *Service) earlier(ctx context.Context, run model.Run, to e2ebase.Target, tests []string) ([]model.E2ETestFact, error) {
	w := to.Window(run)
	w.Workflow, w.Tests, w.Runs, w.Whole = run.Workflow, tests, compareRuns, true
	own, _, err := s.store.E2EFacts(ctx, run.Repo, w)
	if err != nil {
		return nil, err
	}
	w.Workflow, w.Tests = "", e2estats.Unjudged(tests, own)
	if len(w.Tests) == 0 {
		return own, nil
	}
	other, _, err := s.store.E2EFacts(ctx, run.Repo, w)
	return append(own, other...), err
}

func (s *Service) comparedWith(ctx context.Context, run model.Run, to e2ebase.Target, facts []model.E2ETestFact) (string, error) {
	if len(facts) > 0 {
		return to.Branch, nil
	}
	w := to.Window(run)
	w.Runs = 1
	runs, _, err := s.store.E2ERuns(ctx, run.Repo, w)
	if err != nil || len(runs) == 0 {
		return "", err
	}
	return to.Branch, nil
}

func (s *Service) changes(ctx context.Context, repo string, pull int) *e2estats.Changes {
	src := s.bases(repo)
	if src == nil || pull == 0 {
		return nil
	}
	c, err := s.asked.files.get(ctx, strings.ToLower(repo)+"#"+strconv.Itoa(pull), func(ctx context.Context) (e2estats.Changes, error) {
		paths, whole, err := src.ChangedFiles(ctx, repo, pull)
		return e2estats.Changes{Paths: paths, Whole: whole}, err
	})
	if err != nil {
		return nil
	}
	return &c
}

func late(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		ahead.Miss(ctx)
		return ErrReading
	}
	return err
}

// Compare returns what a run did to the browser tests against the newest earlier run on its base branch.
// Reading the base also gives the failures of the run their states, so this answer and the one of Report agree.
func (s *Service) Compare(ctx context.Context, run model.Run) (model.E2EComparison, error) {
	rep, err := s.raw(ctx, run)
	if err != nil {
		return model.E2EComparison{}, err
	}
	if len(rep.Runs) == 0 {
		return e2ebase.Compare(run, rep, e2ebase.Target{}, nil, nil), nil
	}
	f, to := s.finder(run.Repo), s.target(ctx, run)
	bases, err := f.Find(ctx, run, to, rep.Runs)
	if err != nil {
		return model.E2EComparison{}, late(ctx, err)
	}
	run, rep = f.Inspect(ctx, run, rep, rep.Runs...)
	if _, err := s.annotate(ctx, run, &to, e2ebase.TestsOf(rep)); err != nil {
		return model.E2EComparison{}, late(ctx, err)
	}
	out := e2ebase.Compare(run, rep, to, bases, s.changes(ctx, run.Repo, to.Pull))
	return out, late(ctx, nil)
}
