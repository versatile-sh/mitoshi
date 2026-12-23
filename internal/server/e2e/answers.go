package e2e

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/e2ebase"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/flight"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
)

const (
	listTTL       = time.Minute
	lookupTimeout = 5 * time.Second
	listTimeout   = 20 * time.Second

	answerBytes = 8 << 20
	sizeRun     = 600
)

type answer[T any] struct {
	kept  *memo.Cache[T]
	calls flight.Group[T]
	limit time.Duration
}

func newAnswer[T any](ttl, limit time.Duration, now func() time.Time) *answer[T] {
	return &answer[T]{kept: memo.NewCache[T](ttl, now), limit: limit}
}

func (a *answer[T]) get(ctx context.Context, key string, ask func(context.Context) (T, error)) (T, error) {
	v, ok := a.kept.Held(ctx, key)
	if ok || ctx.Err() != nil {
		return v, ctx.Err()
	}
	if ahead.Is(ctx) {
		return ask(ctx)
	}
	type result struct {
		v   T
		err error
	}
	got := make(chan result, 1)
	go func() {
		own, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.limit)
		defer cancel()
		v, err := a.calls.Do(own, key, func() (T, error) { return a.kept.Of(own, key, ask) })
		got <- result{v, err}
	}()
	select {
	case r := <-got:
		if r.err == nil {
			a.kept.Note(ctx, key)
		}
		return r.v, r.err
	case <-ctx.Done():
		return v, ctx.Err()
	}
}

type answers struct {
	branches *answer[string]
	targets  *answer[e2ebase.Target]
	runs     *answer[[]model.Run]
	jobs     *answer[model.Run]
	files    *answer[e2estats.Changes]
}

func sizeOfRuns(list []model.Run) int {
	n := 0
	for i := range list {
		n += sizeRun * (1 + len(list[i].Jobs))
	}
	return n
}

func sizeOfChanges(c e2estats.Changes) int {
	n := sizeRun
	for _, p := range c.Paths {
		n += 16 + len(p)
	}
	return n
}

func newAnswers(now func() time.Time) answers {
	a := answers{
		branches: newAnswer[string](settledTTL, lookupTimeout, now),
		targets:  newAnswer[e2ebase.Target](settledTTL, lookupTimeout, now),
		runs:     newAnswer[[]model.Run](listTTL, listTimeout, now),
		jobs:     newAnswer[model.Run](settledTTL, listTimeout, now),
		files:    newAnswer[e2estats.Changes](listTTL, listTimeout, now),
	}
	a.runs.kept.Within(answerBytes, sizeOfRuns)
	a.files.kept.Within(answerBytes, sizeOfChanges)
	return a
}

type rememberedBase struct {
	model.E2EBaseSource
	asked answers
}

func (r rememberedBase) DefaultBranch(ctx context.Context, repo string) (string, error) {
	return r.asked.branches.get(ctx, strings.ToLower(repo), func(ctx context.Context) (string, error) { return r.E2EBaseSource.DefaultBranch(ctx, repo) })
}

func (r rememberedBase) RunsBefore(ctx context.Context, run model.Run, branch string) ([]model.Run, error) {
	return r.asked.runs.get(ctx, keyOf(run.RunRef)+"\x00"+branch, func(ctx context.Context) ([]model.Run, error) { return r.E2EBaseSource.RunsBefore(ctx, run, branch) })
}

func (r rememberedBase) RunsOf(ctx context.Context, repo, sha string) ([]model.Run, error) {
	return r.asked.runs.get(ctx, strings.ToLower(repo)+"@"+sha, func(ctx context.Context) ([]model.Run, error) { return r.E2EBaseSource.RunsOf(ctx, repo, sha) })
}

func (s *Service) endings(ctx context.Context, run model.Run) (model.Run, error) {
	return s.asked.jobs.get(ctx, keyOf(run.RunRef), func(ctx context.Context) (model.Run, error) {
		full, err := s.cfg.Source.GetRun(ctx, run.Repo, run.ID, run.Attempt)
		out := model.Run{RunRef: run.RunRef, Conclusion: full.Conclusion}
		for _, j := range full.Jobs {
			if !slices.ContainsFunc(out.Jobs, func(k model.Job) bool { return k.Conclusion == j.Conclusion }) {
				out.Jobs = append(out.Jobs, model.Job{Conclusion: j.Conclusion})
			}
		}
		return out, err
	})
}
