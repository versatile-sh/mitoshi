// Package uireport reads, keeps and compares what the tests of a run left about the interface: the controls they used and the accessibility problems
// of the pages they opened.
package uireport

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

const (
	liveTTL     = 30 * time.Second
	settledTTL  = 10 * time.Minute
	baseTTL     = time.Minute
	readTimeout = 5 * time.Minute
	findTimeout = time.Minute
	readSlots   = 2
	recentBytes = 48 << 20
	recentRuns  = 256
	pullRuns    = 8
)

// ErrReading means that the files of the run are still being read; the same request answers a moment later.
var ErrReading = errors.New("uireport: the files are still being read")

// Tests reads the browser test reports of a run. The service waits for it, so that an artifact that holds both is downloaded once.
type Tests interface {
	Report(ctx context.Context, run model.Run) (model.E2ERunReport, error)
	Globs() []string
}

// Config carries the collaborators of a Service. Without a store that keeps such reports nothing outlives the process.
type Config struct {
	Source   model.Source
	Store    model.Store
	Branches *model.BranchBook
	Tests    Tests
	Log      *slog.Logger
	Now      func() time.Time
}

// Service answers questions about the interface that the tests of a run opened.
type Service struct {
	cfg    Config
	store  model.UIStore
	recent *memo.Weighted[*model.UIReport]
	reads  *memo.Answer[*model.UIReport]
	bases  *memo.Answer[uicover.Bases]
	runs   *memo.Answer[[]model.Run]
	branch *memo.Answer[string]
	slots  chan struct{}
}

// New builds a Service from cfg.
func New(cfg Config) *Service {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Branches == nil {
		cfg.Branches = &model.BranchBook{}
	}
	st, _ := cfg.Store.(model.UIStore)
	return &Service{
		cfg: cfg, store: st, slots: make(chan struct{}, readSlots),
		recent: memo.NewWeighted(recentBytes, recentRuns, uicover.Weight, cfg.Now),
		reads:  memo.NewAnswer[*model.UIReport](0, readTimeout, cfg.Now),
		bases:  memo.NewAnswer[uicover.Bases](baseTTL, findTimeout, cfg.Now),
		runs:   memo.NewAnswer[[]model.Run](baseTTL, findTimeout, cfg.Now),
		branch: memo.NewAnswer[string](settledTTL, findTimeout, cfg.Now),
	}
}

// Stored reports whether the reports outlive the process.
func (s *Service) Stored() bool { return s.store != nil }

func keyOf(run model.Run) string {
	key := strings.ToLower(run.Repo) + "#" + strconv.FormatInt(run.ID, 10) + "#" + strconv.Itoa(run.Attempt)
	if run.Status != model.StatusCompleted {
		key += "#open"
	}
	return key
}

func (s *Service) known(ctx context.Context, run model.Run) (*model.UIReport, bool, error) {
	key := keyOf(run)
	if rep, ok := s.recent.Get(key); ok {
		return rep, true, nil
	}
	if s.store == nil || run.Status != model.StatusCompleted {
		return nil, false, nil
	}
	rep, ok, err := s.store.UIRun(ctx, run.RunRef)
	if err != nil || !ok {
		return nil, false, err
	}
	s.recent.Put(key, &rep, settledTTL)
	return &rep, true, nil
}

func late(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		ahead.Miss(ctx)
		return ErrReading
	}
	return err
}

func (s *Service) report(ctx context.Context, run model.Run) (*model.UIReport, error) {
	rep, ok, err := s.known(ctx, run)
	if ok || err != nil {
		return rep, late(ctx, err)
	}
	rep, err = s.reads.Get(ctx, keyOf(run), func(ctx context.Context) (*model.UIReport, error) { return s.read(ctx, run) })
	return rep, late(ctx, err)
}

func failedTests(rep model.E2ERunReport) int {
	n := 0
	for _, r := range rep.Runs {
		if uicover.OpensPages(r.Framework) {
			n += r.Totals.Failed
		}
	}
	return n
}

func (s *Service) read(ctx context.Context, run model.Run) (rep *model.UIReport, err error) {
	defer func() {
		if p := recover(); p != nil {
			rep, err = nil, errors.New("uireport: reading the files failed")
			s.cfg.Log.Error("interface files panicked", "repo", run.Repo, "run", run.ID)
		}
	}()
	d, ok := sources.DiagFor(s.cfg.Source, run.Repo)
	src, readable := d.(model.UISource)
	if !ok || !readable {
		return &model.UIReport{}, nil
	}
	failed := 0
	if s.cfg.Tests != nil {
		tests, err := s.cfg.Tests.Report(ctx, run)
		if err != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		failed = failedTests(tests)
	}
	if !ahead.Is(ctx) {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	var globs []string
	if s.cfg.Tests != nil {
		globs = s.cfg.Tests.Globs()
	}
	got, err := src.UIReport(ctx, run, globs)
	if err != nil {
		return nil, err
	}
	got.Failed = failed
	if ahead.Is(ctx) {
		if run.Status == model.StatusCompleted && s.lasts(got) {
			ahead.Miss(ctx)
			return nil, ahead.ErrNotHeld
		}
		return &got, nil
	}
	if run.Status != model.StatusCompleted {
		s.recent.Put(keyOf(run), &got, liveTTL)
		return &got, nil
	}
	s.keep(ctx, run, got)
	s.recent.Put(keyOf(run), &got, settledTTL)
	return &got, nil
}

func (s *Service) lasts(rep model.UIReport) bool {
	unread := slices.ContainsFunc(rep.Notes, func(n model.CoverageNote) bool { return n.Reason == model.SkipFailed })
	return s.store != nil && !rep.Empty() && !unread
}

func (s *Service) keep(ctx context.Context, run model.Run, rep model.UIReport) {
	if !s.lasts(rep) {
		return
	}
	if err := s.store.PutUI(ctx, uicover.Record(run, model.RefClassOf(run, s.cfg.Branches.Get(run.Repo)), rep)); err != nil {
		s.cfg.Log.Warn("interface report not stored", "repo", run.Repo, "run", run.ID, "err", err.Error())
	}
}

// Keep reads and stores the report of a run that just ended.
func (s *Service) Keep(ctx context.Context, run model.Run) {
	if s.store == nil {
		return
	}
	if _, err := s.report(ctx, run); err != nil && ctx.Err() == nil {
		s.cfg.Log.Warn("interface files unavailable", "repo", run.Repo, "run", run.ID, "err", err.Error())
	}
}

// Runs lists the stored runs of one repository, newest first; more says that older ones were left out.
func (s *Service) Runs(ctx context.Context, repo string, w model.E2EWindow) (runs []model.UIRunSummary, more bool, err error) {
	if s.store == nil {
		return nil, false, nil
	}
	return s.store.UIRuns(ctx, repo, w)
}

type answer struct {
	report *model.UIReport
	bases  uicover.Bases
}

func (s *Service) answer(ctx context.Context, run model.Run) (answer, error) {
	rep, err := s.report(ctx, run)
	if err != nil {
		return answer{}, err
	}
	bases, err := s.basesOf(ctx, run, rep)
	return answer{rep, bases}, late(ctx, err)
}

func (s *Service) base(ctx context.Context, b e2ebase.Base) uicover.Base {
	return uicover.BaseOf(ctx, b, s.report)
}

// Coverage answers which controls the tests of a run used and what the run changed. Every lists all of them instead of the first.
func (s *Service) Coverage(ctx context.Context, run model.Run, every bool) (model.UIRunCoverage, error) {
	a, err := s.answer(ctx, run)
	if err != nil {
		return model.UIRunCoverage{}, err
	}
	return uicover.Coverage(run, *a.report, s.base(ctx, a.bases.Controls), every), late(ctx, nil)
}

// View answers what stands where on one view of a run; false when no test of the run opened it.
func (s *Service) View(ctx context.Context, run model.Run, name string) (model.UIViewMap, bool, error) {
	a, err := s.answer(ctx, run)
	if err != nil {
		return model.UIViewMap{}, false, err
	}
	out, ok := uicover.View(*a.report, s.base(ctx, a.bases.Controls), s.base(ctx, a.bases.Access), name)
	return out, ok, late(ctx, nil)
}

// Access answers which accessibility problems the tested pages of a run have and what the run changed. Every lists all of them instead of the first.
func (s *Service) Access(ctx context.Context, run model.Run, every bool) (model.A11yRun, error) {
	a, err := s.answer(ctx, run)
	if err != nil {
		return model.A11yRun{}, err
	}
	return uicover.Access(run, *a.report, s.base(ctx, a.bases.Access), every), late(ctx, nil)
}

func newestOfEach(runs []model.Run) []model.Run {
	runs = slices.Clone(runs)
	slices.SortStableFunc(runs, func(a, b model.Run) int { return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID)) })
	seen := map[string]bool{}
	return slices.DeleteFunc(runs, func(r model.Run) bool {
		file := cmp.Or(r.WorkflowPath, r.Workflow)
		if seen[file] || model.NeverRan(r.Conclusion) {
			return true
		}
		seen[file] = true
		return false
	})
}

// Pull answers what the runs on the head commit of a pull request changed on the interface, and counts those that ctx leaves no time to read.
func (s *Service) Pull(ctx context.Context, pr model.PRSummary) (model.UIPull, error) {
	out := model.UIPull{Repo: pr.Repo, Number: pr.Number, SHA: pr.HeadSHA, Runs: []model.UIPullRun{}}
	src := s.source(pr.Repo)
	if src == nil || pr.HeadSHA == "" {
		return out, nil
	}
	all, err := s.runs.Get(ctx, strings.ToLower(pr.Repo)+"@"+pr.HeadSHA, func(ctx context.Context) ([]model.Run, error) { return src.RunsOf(ctx, pr.Repo, pr.HeadSHA) })
	if err != nil {
		return out, late(ctx, err)
	}
	list := newestOfEach(all)
	s.usedBefore(ctx, pr.Repo, list)
	list = list[:min(len(list), pullRuns)]
	type result struct {
		run   model.UIPullRun
		empty bool
		err   error
	}
	got := make([]result, len(list))
	var wg sync.WaitGroup
	for i, run := range list {
		wg.Go(func() {
			a, err := s.answer(ctx, run)
			if err != nil {
				got[i].err = err
				return
			}
			got[i].empty = a.report.Empty()
			got[i].run = uicover.Pull(run, uicover.Coverage(run, *a.report, s.base(ctx, a.bases.Controls), true), uicover.Access(run, *a.report, s.base(ctx, a.bases.Access), true))
			got[i].err = late(ctx, nil)
		})
	}
	wg.Wait()
	for i, g := range got {
		switch {
		case errors.Is(g.err, ErrReading):
			out.Reading++
		case g.err != nil:
			s.cfg.Log.WarnContext(ctx, "interface of a pull request unavailable", "repo", pr.Repo, "run", list[i].ID, "err", g.err.Error())
		case !g.empty:
			out.Runs = append(out.Runs, g.run)
		}
	}
	slices.SortStableFunc(out.Runs, func(a, b model.UIPullRun) int {
		return cmp.Compare(strings.ToLower(a.Workflow), strings.ToLower(b.Workflow))
	})
	return out, nil
}

func (s *Service) usedBefore(ctx context.Context, repo string, runs []model.Run) {
	stored, _, err := s.Runs(ctx, repo, model.E2EWindow{Runs: 50})
	if err != nil {
		return
	}
	used := map[string]bool{}
	for _, r := range stored {
		used[strings.ToLower(r.Workflow)] = true
	}
	rank := func(r model.Run) int {
		if used[strings.ToLower(r.Workflow)] {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(runs, func(a, b model.Run) int { return cmp.Compare(rank(a), rank(b)) })
}
