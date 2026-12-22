package e2e

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
)

const (
	listTTL       = time.Minute
	lookupTimeout = 5 * time.Second
)

type answers struct {
	targets *memo.Cache[e2ebase.Target]
	runs    *memo.Cache[[]model.Run]
	files   *memo.Cache[e2estats.Changes]
}

func newAnswers(now func() time.Time) answers {
	return answers{targets: memo.NewCache[e2ebase.Target](settledTTL, now), runs: memo.NewCache[[]model.Run](listTTL, now), files: memo.NewCache[e2estats.Changes](listTTL, now)}
}

func once[T any](c *memo.Cache[T], key string, ask func() (T, error)) (T, error) {
	if v, ok := c.Get(key); ok {
		return v, nil
	}
	v, err := ask()
	if err == nil {
		c.Put(key, v)
	}
	return v, err
}

type rememberedBase struct {
	model.E2EBaseSource
	asked answers
}

func (r rememberedBase) RunsBefore(ctx context.Context, run model.Run, branch string) ([]model.Run, error) {
	return once(r.asked.runs, keyOf(run.RunRef)+"\x00"+branch, func() ([]model.Run, error) { return r.E2EBaseSource.RunsBefore(ctx, run, branch) })
}

func (r rememberedBase) RunsOf(ctx context.Context, repo, sha string) ([]model.Run, error) {
	return once(r.asked.runs, strings.ToLower(repo)+"@"+sha, func() ([]model.Run, error) { return r.E2EBaseSource.RunsOf(ctx, repo, sha) })
}

func (s *Service) bases(repo string) model.E2EBaseSource {
	src, ok := s.source(repo).(model.E2EBaseSource)
	if !ok {
		return nil
	}
	return rememberedBase{src, s.asked}
}

func (s *Service) finder(repo string) e2ebase.Finder {
	f := e2ebase.Finder{Read: s.raw, Jobs: func(ctx context.Context, run model.Run) (model.Run, error) {
		return s.cfg.Source.GetRun(ctx, run.Repo, run.ID, run.Attempt)
	}}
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

func (s *Service) defaultBranch(ctx context.Context, repo string) string {
	if b := s.cfg.Branches.Get(repo); b != "" {
		return b
	}
	src := s.bases(repo)
	if src == nil {
		return ""
	}
	b, err := src.DefaultBranch(ctx, repo)
	if err != nil {
		return ""
	}
	s.cfg.Branches.Set(repo, b)
	return b
}

func (s *Service) target(ctx context.Context, run model.Run) e2ebase.Target {
	key := keyOf(run.RunRef)
	if t, ok := s.asked.targets.Get(key); ok {
		return t
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	t, err := s.finder(run.Repo).Target(ctx, run, s.defaultBranch(ctx, run.Repo))
	switch {
	case err != nil:
		s.cfg.Log.WarnContext(ctx, "pull request of a run unavailable", "repo", run.Repo, "run", run.ID, "err", err.Error())
	case t.Branch != "":
		s.asked.targets.Put(key, t)
	}
	return t
}

func (s *Service) earlier(ctx context.Context, run model.Run, to *e2ebase.Target, tests []string) ([]model.E2ETestFact, error) {
	if to == nil {
		to = new(s.target(ctx, run))
	}
	w := to.Window(run)
	w.Workflow, w.Tests, w.Runs = run.Workflow, tests, compareRuns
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

func (s *Service) changes(ctx context.Context, repo string, pull int) *e2estats.Changes {
	src := s.bases(repo)
	if src == nil || pull == 0 {
		return nil
	}
	c, err := once(s.asked.files, strings.ToLower(repo)+"#"+strconv.Itoa(pull), func() (e2estats.Changes, error) {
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
	if err := s.annotate(ctx, run, &to, e2ebase.TestsOf(rep)); err != nil {
		return model.E2EComparison{}, late(ctx, err)
	}
	out := e2ebase.Compare(run, rep, to, bases, s.changes(ctx, run.Repo, to.Pull))
	return out, late(ctx, nil)
}
