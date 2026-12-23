package uireport

import (
	"context"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

func (s *Service) source(repo string) model.E2EBaseSource {
	d, ok := sources.DiagFor(s.cfg.Source, repo)
	if !ok {
		return nil
	}
	src, _ := d.(model.E2EBaseSource)
	return src
}

type heldRuns struct {
	model.E2EBaseSource
	s *Service
}

func (h heldRuns) RunsBefore(ctx context.Context, run model.Run, branch string) ([]model.Run, error) {
	return h.s.runs.Get(ctx, keyOf(run)+"\x00"+branch, func(ctx context.Context) ([]model.Run, error) {
		return h.E2EBaseSource.RunsBefore(ctx, run, branch)
	})
}

func (s *Service) finder(repo string) uicover.Finder {
	f := uicover.Finder{Known: s.known, Read: s.report}
	if src := s.source(repo); src != nil {
		f.Source = heldRuns{src, s}
	}
	if d, ok := sources.DiagFor(s.cfg.Source, repo); ok {
		f.Artifacts, _ = d.(model.ArtifactSource)
	}
	if s.store != nil {
		f.Stored = func(ctx context.Context, w model.E2EWindow) ([]model.UIRunSummary, error) {
			runs, _, err := s.store.UIRuns(ctx, repo, w)
			return runs, err
		}
	}
	return f
}

func (s *Service) defaultBranch(ctx context.Context, repo string) string {
	if b := s.cfg.Branches.Get(repo); b != "" {
		return b
	}
	src := s.source(repo)
	if src == nil {
		return ""
	}
	b, err := s.branch.Get(ctx, strings.ToLower(repo), func(ctx context.Context) (string, error) { return src.DefaultBranch(ctx, repo) })
	if err == nil {
		s.cfg.Branches.Set(repo, b)
	}
	return b
}

func (s *Service) basesOf(ctx context.Context, run model.Run, rep *model.UIReport) (uicover.Bases, error) {
	if rep.Empty() {
		return uicover.Bases{}, nil
	}
	return s.bases.Get(ctx, keyOf(run), func(ctx context.Context) (uicover.Bases, error) {
		f := s.finder(run.Repo)
		to, err := f.Target(ctx, run, s.defaultBranch(ctx, run.Repo))
		if err != nil {
			s.cfg.Log.WarnContext(ctx, "base branch of a run unavailable", "repo", run.Repo, "run", run.ID, "err", err.Error())
		}
		return f.Find(ctx, run, to, rep)
	})
}
