package e2e

import (
	"context"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const (
	alertWithin = 6 * time.Hour
	flakyRuns   = 50
)

// Alerts is told what each run of a default branch changed in its browser tests; TakesTests says whether somebody asked for that of repo.
type Alerts interface {
	TakesTests(repo string) bool
	ObserveTests(v notify.TestsView)
}

func (s *Service) keep(ctx context.Context, run model.Run, rec model.E2ERecord) error {
	steps, ok := s.store.(model.E2EStepper)
	if !ok || rec.RefClass != model.RefDefault || s.cfg.Alerts == nil || !s.cfg.Alerts.TakesTests(run.Repo) {
		return s.store.PutE2E(ctx, rec)
	}
	ignored := s.quarantined(ctx, run.Repo)
	var change model.E2EChange
	err := steps.E2EStep(ctx, run.Repo, func(ctx context.Context, tx model.E2ETx) error {
		window := model.E2EWindow{RefClass: model.RefDefault, Runs: e2estats.ChangeRuns}
		runs, _, err := tx.E2ERuns(ctx, run.Repo, window)
		if err != nil {
			return err
		}
		var facts []model.E2ETestFact
		if window.Tests = failedIn(rec); len(window.Tests) > 0 {
			if facts, _, err = tx.E2EFacts(ctx, run.Repo, window); err != nil {
				return err
			}
		}
		change = e2estats.Change(rec, runs, facts, ignored)
		return tx.PutE2E(ctx, rec)
	})
	if err != nil {
		s.cfg.Log.Warn("browser test alerts skipped", "repo", run.Repo, "run", run.ID, "err", err.Error())
		return s.store.PutE2E(ctx, rec)
	}
	if ended := endOf(run); !ended.Before(s.cfg.AlertsSince) && s.cfg.Now().Sub(ended) <= alertWithin {
		s.cfg.Alerts.ObserveTests(notify.TestsView{Run: run, Change: change, Page: s.page(run.Repo), Flaky: func() []model.E2ETestStat { return s.worstFlaky(ctx, run.Repo) }})
	}
	return nil
}

func failedIn(rec model.E2ERecord) []string {
	var out []string
	for _, r := range rec.Runs {
		for _, t := range r.Run.Tests {
			if own, here := t.Own(); here && own.Outcome == model.E2EFailed {
				out = append(out, t.ID)
			}
		}
	}
	return out
}

func endOf(run model.Run) time.Time {
	if run.CompletedAt != nil {
		return *run.CompletedAt
	}
	return run.UpdatedAt
}

func (s *Service) page(repo string) string {
	if s.cfg.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(s.cfg.PublicURL, "/") + "/#/e2e/" + repo
}

func (s *Service) quarantined(ctx context.Context, repo string) func(model.E2ETest) bool {
	st, ok := s.cfg.Store.(model.QuarantineStore)
	if !ok {
		return nil
	}
	list, err := st.ListQuarantine(ctx, repo)
	if err != nil {
		s.cfg.Log.Warn("quarantine unavailable", "repo", repo, "err", err.Error())
	}
	set := map[string]bool{}
	for _, e := range list {
		set[e.Key()] = true
	}
	return func(t model.E2ETest) bool {
		return set[model.QuarantineEntry{Suite: t.Spec, Name: strings.Join(t.TitlePath, " › ")}.Key()]
	}
}

func (s *Service) worstFlaky(ctx context.Context, repo string) []model.E2ETestStat {
	facts, _, err := s.store.E2EFacts(ctx, repo, model.E2EWindow{RefClass: model.RefDefault, Runs: flakyRuns})
	if err != nil {
		s.cfg.Log.Warn("flaky browser tests not listed", "repo", repo, "err", err.Error())
	}
	return e2estats.WorstFlaky(repo, facts)
}
