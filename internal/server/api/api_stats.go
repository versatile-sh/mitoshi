package api

import (
	"cmp"
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const statsRunsPerRepo = 25

const statsRunsTotal = 150

// RefOf classifies a run as pull request, default branch or other.
func (s *Handlers) RefOf(repo string, rs model.RunSummary) string {
	if rs.RefClass != "" {
		return rs.RefClass
	}
	return model.RefClass(rs.Event, rs.Branch, s.deps.Branches.Get(repo))
}

func (s *Handlers) statsTargets(repos []string, since, until time.Time, ref, workflow string) (refs []scanRef, truncated bool) {
	scan := s.scan.or(Scan{PerRepo: statsRunsPerRepo, Total: statsRunsTotal})
	for _, repo := range repos {
		var picked []model.RunSummary
		for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
			if rs.Status != model.StatusCompleted || !model.OfWorkflow(rs.Workflow, workflow) {
				continue
			}
			if ref != "" && s.RefOf(repo, rs) != ref {
				continue
			}
			picked = append(picked, rs)
		}
		if len(picked) > scan.PerRepo {
			picked, truncated = picked[:scan.PerRepo], true
		}
		for _, rs := range picked {
			refs = append(refs, scanRef{repo: repo, rs: rs})
		}
	}
	refs, cut := shareRefs(refs, scan.Total)
	return refs, truncated || len(cut) > 0
}

// Stats serves the statistics of recent runs.
func (s *Handlers) Stats(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	ref, workflow := q.Get("ref"), q.Get("workflow")
	if ref != "" && !model.ValidRefClass(ref) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return
	}
	repos, ok := s.listedRepos(w, r, org, rbac.ActionReadRuns)
	if !ok {
		return
	}
	refs, truncated := s.statsTargets(repos, since, until, ref, workflow)
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	attempts, read, failed, pending := s.timedRuns(actx, refs)
	var prices cost.Table
	if ac := s.actions(); ac != nil {
		prices = cost.New(ac.Prices())
	}
	rep := BuildStats(attempts, prices)
	rep.Coverage = model.StatsCoverage{RunsConsidered: len(refs), RunsAnalysed: read, RunsFailed: failed, Truncated: truncated, Pending: pending}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func (s *Handlers) allowedRepos(w http.ResponseWriter, r *http.Request, org string, actions ...rbac.Action) ([]string, bool) {
	if one := r.URL.Query().Get("repo"); one != "" {
		if !s.CanDo(r, one, actions...) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
			return nil, false
		}
		return []string{one}, true
	}
	var repos []string
	for _, repo := range s.ConfigReposIn(org) {
		if s.CanDo(r, repo, actions...) {
			repos = append(repos, repo)
		}
	}
	return repos, true
}

func (s *Handlers) followed(ctx context.Context, repos []string) bool {
	for _, repo := range repos {
		s.runs(ctx, repo)
	}
	return !ahead.Missed(ctx)
}

func (s *Handlers) readableRepos(w http.ResponseWriter, r *http.Request, org string, actions ...rbac.Action) ([]string, bool) {
	repos, ok := s.allowedRepos(w, r, org, actions...)
	return repos, ok && s.followed(r.Context(), repos)
}

func (s *Handlers) listedRepos(w http.ResponseWriter, r *http.Request, org string, actions ...rbac.Action) ([]string, bool) {
	repos, ok := s.allowedRepos(w, r, org, actions...)
	if ok {
		s.listed(r.Context(), w, repos...)
	}
	return repos, ok && s.followed(r.Context(), repos)
}

type jobAcc struct {
	stat      model.JobStat
	durations []float64
	queues    []float64
}

type runnerAcc struct {
	stat   model.RunnerStat
	usd    float64
	priced bool
	queues []float64
}

type jobStatKey struct{ repo, workflow, job string }

type runnerStatKey struct{ runner, os string }

func nearestRank(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	rank := max(1, int(math.Ceil(p/100*float64(len(sorted)))))
	return sorted[min(len(sorted), rank)-1]
}

func percentileOf(v []float64, p float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return roundTo(nearestRank(s, p), 1)
}

// BuildStats builds the statistics report of the given attempts of runs; a job that an attempt only lists again is not one of its jobs.
func BuildStats(views []model.RunView, prices cost.Table) model.StatsReport {
	jobs := map[jobStatKey]*jobAcc{}
	runners := map[runnerStatKey]*runnerAcc{}
	for _, v := range views {
		for _, jv := range v.Ran() {
			if jv.Status != model.StatusCompleted || jv.Conclusion == model.ConclusionSkipped {
				continue
			}
			jk := jobStatKey{v.Run.Repo, model.WorkflowOf(v.Run.Workflow), model.JobKey(jv.Job)}
			a := jobs[jk]
			if a == nil {
				a = &jobAcc{stat: model.JobStat{Repo: jk.repo, Workflow: jk.workflow, Job: jk.job}}
				jobs[jk] = a
			}
			a.stat.Runs++
			a.stat.BilledMin += jv.BilledMin
			switch jv.Conclusion {
			case model.ConclusionFailure, model.ConclusionTimedOut:
				a.stat.Failed++
			case model.ConclusionCancelled:
				a.stat.Cancelled++
			}
			if jv.StartedAt == nil {
				continue
			}
			if jv.Conclusion == model.ConclusionSuccess || isFailure(jv.Conclusion) {
				a.durations = append(a.durations, jv.DurationS)
			}
			waited := !jv.CreatedAt.After(*jv.StartedAt)
			if waited {
				a.queues = append(a.queues, jv.QueueS)
			}
			rk := runnerStatKey{cost.Class(jv.Job), model.JobOS(jv.Job)}
			r := runners[rk]
			if r == nil {
				r = &runnerAcc{stat: model.RunnerStat{Runner: rk.runner, OS: rk.os}}
				runners[rk] = r
			}
			r.stat.Jobs++
			r.stat.RunnerS += jv.DurationS
			r.stat.BilledMin += jv.BilledMin
			r.usd += prices.Job(jv.Job, v.At)
			r.priced = true
			if waited {
				r.queues = append(r.queues, jv.QueueS)
			}
		}
	}
	rep := model.StatsReport{Jobs: []model.JobStat{}, Runners: []model.RunnerStat{}}
	for _, a := range jobs {
		a.stat.P50S = percentileOf(a.durations, 50)
		a.stat.P95S = percentileOf(a.durations, 95)
		a.stat.QueueP50S = percentileOf(a.queues, 50)
		rep.Jobs = append(rep.Jobs, a.stat)
	}
	for _, a := range runners {
		a.stat.RunnerS = roundTo(a.stat.RunnerS, 1)
		a.stat.QueueP50S = percentileOf(a.queues, 50)
		if a.priced {
			usd := roundTo(a.usd, 3)
			a.stat.CostUSD = &usd
		}
		rep.Runners = append(rep.Runners, a.stat)
	}
	slices.SortFunc(rep.Jobs, func(a, b model.JobStat) int {
		return cmp.Or(cmp.Compare(b.P95S, a.P95S), cmp.Compare(b.Runs, a.Runs), strings.Compare(a.Repo+"\x00"+a.Workflow+"\x00"+a.Job, b.Repo+"\x00"+b.Workflow+"\x00"+b.Job))
	})
	slices.SortFunc(rep.Runners, func(a, b model.RunnerStat) int {
		return cmp.Or(cmp.Compare(b.RunnerS, a.RunnerS), strings.Compare(a.Runner+"\x00"+a.OS, b.Runner+"\x00"+b.OS))
	})
	return rep
}

func (s *Handlers) exportsView(ac *config.Config) map[string]any {
	if s.deps.Export == nil {
		return nil
	}
	st := s.deps.Export.Status()
	if !st.Prometheus && !st.OTLP {
		return nil
	}
	doc := map[string]any{
		"prometheus": st.Prometheus,
		"otlp":       st.OTLP,
		"since":      st.Since.UTC(),
		"observed":   st.Observed,
	}
	if ac != nil && ac.Exports.GrafanaURL != "" {
		doc["grafana_url"] = ac.Exports.GrafanaURL
	}
	return doc
}

// InFlight lists, per repository, the runs still in flight.
func (s *Handlers) InFlight() []export.InFlight {
	repos := s.configRepos()
	out := make([]export.InFlight, 0, len(repos))
	for _, repo := range repos {
		if !httpx.ValidRepo(repo) {
			continue
		}
		f := export.InFlight{Repo: repo}
		for _, rs := range s.deps.Hub.Runs(repo) {
			switch rs.Status {
			case model.StatusQueued, model.StatusWaiting, model.StatusPending:
				f.Queued++
			case model.StatusInProgress:
				f.Running++
			}
		}
		out = append(out, f)
	}
	return out
}
