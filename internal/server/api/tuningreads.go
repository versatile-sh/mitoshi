package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/trail"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

const (
	factsLife   = 10 * time.Minute
	storageLife = 10 * time.Minute
	filesLife   = 30 * time.Minute
	samplesLife = 30 * time.Minute
	factsWhat   = "pull requests and deployments"
	factsNeeds  = "read access to the pull requests and deployments of the repository"
)

type workflowFile struct{ repo, path, sha string }

type tuningReads struct {
	runs      *reads[string, history]
	days      *reads[string, dayCounts]
	facts     *reads[string, model.DeliveryFacts]
	usage     *reads[string, model.CacheUsage]
	caches    *reads[string, model.CacheStore]
	artifacts *reads[string, model.ArtifactStore]
	files     *reads[workflowFile, []model.WorkflowJob]
	samples   *reads[model.RunRef, map[int64]tuning.Reading]
	logs      *reads[jobLogKey, jobLogRead]
}

func (s *Handlers) newTuningReads() *tuningReads {
	return &tuningReads{
		runs:      newReads(s.now, historyLife, s.fetchHistory),
		days:      newReads(s.now, dayCountLife, s.fetchDays),
		facts:     newReads(s.now, factsLife, s.fetchFacts),
		usage:     newReads(s.now, storageLife, storedRead(s, model.StorageSource.CacheUsage)),
		caches:    newReads(s.now, storageLife, storedRead(s, model.StorageSource.Caches)),
		artifacts: newReads(s.now, storageLife, storedRead(s, model.StorageSource.Artifacts)),
		files:     newReads(s.now, filesLife, s.fetchFile).unchanging(),
		samples:   newReads(s.now, samplesLife, s.fetchSamples).unchanging(),
		logs:      newReads(s.now, cacheLogLife, s.fetchJobCaches).unchanging(),
	}
}

func (s *Handlers) mountTuning(mux httpx.Router) {
	mux.HandleFunc("GET /api/cost/window", s.CostWindow)
	mux.HandleFunc("GET /api/cost/month", s.CostMonth)
	mux.HandleFunc("GET /api/queue/plan", s.QueuePlan)
	mux.HandleFunc("GET /api/trends/fleet", s.FleetTrends)
	mux.HandleFunc("GET /api/delivery", s.Delivery)
	mux.HandleFunc("GET /api/tuning", s.Tuning)
	mux.HandleFunc("GET /api/tuning/whatif", s.WhatIf)
	mux.HandleFunc("GET /api/tuning/runners", s.Runners)
	mux.HandleFunc("GET /api/tuning/storage", s.Storage)
	mux.HandleFunc("GET /api/run/cache", s.RunCache)
}

func (s *Handlers) fetchFacts(ctx context.Context, repo string, since time.Time, _ *readOf[model.DeliveryFacts]) (model.DeliveryFacts, time.Time, error) {
	src, ok := sourceFor[model.DeliverySource](s, repo)
	if !ok {
		return model.DeliveryFacts{}, since, errors.ErrUnsupported
	}
	f, err := src.DeliveryFacts(ctx, repo, since)
	return f, since, err
}

func (s *Handlers) fetchFile(ctx context.Context, key workflowFile, since time.Time, _ *readOf[[]model.WorkflowJob]) ([]model.WorkflowJob, time.Time, error) {
	defs, err := s.deps.Workflows.WorkflowJobs(ctx, model.Run{RunRef: model.RunRef{Repo: key.repo}, WorkflowPath: key.path, SHA: key.sha})
	return defs, since, err
}

func (s *Handlers) fetchSamples(ctx context.Context, ref model.RunRef, since time.Time, _ *readOf[map[int64]tuning.Reading]) (map[int64]tuning.Reading, time.Time, error) {
	ctx = github.WithHeld(trail.Without(ctx))
	v, err := s.loader.one(ctx, scanRef{repo: ref.Repo, rs: model.RunSummary{RunRef: ref}})
	if err != nil {
		return nil, since, err
	}
	out := map[int64]tuning.Reading{}
	for job, all := range s.loadSamples(ctx, v.Run) {
		if r, ok := tuning.Read(all); ok {
			out[job] = r
		}
	}
	return out, since, nil
}

func storedRead[V any](s *Handlers, read func(model.StorageSource, context.Context, string) (V, error)) fetchOf[string, V] {
	return func(ctx context.Context, repo string, _ time.Time, _ *readOf[V]) (V, time.Time, error) {
		src, ok := sourceFor[model.StorageSource](s, repo)
		if !ok {
			var none V
			return none, time.Time{}, errors.ErrUnsupported
		}
		v, err := read(src, ctx, repo)
		return v, time.Time{}, err
	}
}

type tuningAsk struct {
	repos        []string
	since, until time.Time
	filter       runFilter
	csv          bool
}

const defaultSpan = 7 * 24 * time.Hour

func (s *Handlers) tuningAsk(w http.ResponseWriter, r *http.Request, table bool) (tuningAsk, bool) {
	var ask tuningAsk
	if !s.requireLinked(w, r) {
		return ask, false
	}
	now := s.now()
	var ok bool
	if ask.since, ask.until, ok = timeRange(w, r, now); !ok {
		return ask, false
	}
	if ask.until.IsZero() || ask.until.After(now) {
		ask.until = now
	}
	if ask.since.IsZero() {
		ask.since = ask.until.Add(-defaultSpan)
	}
	if !ask.since.Before(ask.until) || ask.until.Sub(ask.since) > maxSpanDays*24*time.Hour {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "since must be before until, at most 366 days apart")
		return ask, false
	}
	org, ok := orgParam(w, r)
	if !ok {
		return ask, false
	}
	q := r.URL.Query()
	ask.filter = runFilter{ref: q.Get("ref"), workflow: q.Get("workflow")}
	if ask.filter.ref != "" && !model.ValidRefClass(ask.filter.ref) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return ask, false
	}
	format := q.Get("format")
	if format != "" && format != "json" && (format != "csv" || !table) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "format must be json or csv")
		return ask, false
	}
	ask.csv = format == "csv"
	actions := []rbac.Action{rbac.ActionReadRuns}
	if ask.csv {
		actions = append(actions, rbac.ActionExport)
	}
	ask.repos, ok = s.readableRepos(w, r, org, actions...)
	return ask, ok
}

func (s *Handlers) askedPrices(w http.ResponseWriter, r *http.Request) (cost.Prices, int, bool) {
	if s.deps.Prices == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return cost.Prices{}, 0, false
	}
	p, version, err := s.deps.Prices(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the price table could not be read")
		return cost.Prices{}, 0, false
	}
	return p, version, true
}

func (s *Handlers) modelConfig() model.Config {
	return configOf(s.actions())
}

func configOf(c *config.Config) model.Config {
	if c == nil {
		return detect.DefaultConfig()
	}
	return c.Apply(detect.DefaultConfig())
}
