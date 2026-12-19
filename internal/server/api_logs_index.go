package server

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

func (s *Server) indexedLogs() *logs.Service {
	p := s.deps.Platform
	if p == nil || p.Logs == nil || !p.Logs.Indexing() {
		return nil
	}
	return p.Logs
}

func (s *Server) storedJobLog(ctx context.Context, run model.Run, job model.Job) (model.JobLog, bool) {
	p := s.deps.Platform
	if p == nil || p.Logs == nil || job.Status != model.StatusCompleted {
		return model.JobLog{}, false
	}
	jl, ok, err := p.Logs.Read(ctx, run.RunRef, job.ID)
	if err != nil {
		s.log.WarnContext(ctx, "stored job log failed", "repo", run.Repo, "job", job.ID, "err", err.Error())
		return model.JobLog{}, false
	}
	return jl, ok
}

type tenantScope struct {
	repos  []string
	runIDs []int64
}

func scopesOf(runs []model.Run) map[string]*tenantScope {
	out := map[string]*tenantScope{}
	for _, run := range runs {
		owner, _, ok := strings.Cut(run.Repo, "/")
		if !ok {
			continue
		}
		tenant := strings.ToLower(owner)
		g := out[tenant]
		if g == nil {
			g = &tenantScope{}
			out[tenant] = g
		}
		if !slices.Contains(g.repos, run.Repo) {
			g.repos = append(g.repos, run.Repo)
		}
		if !slices.Contains(g.runIDs, run.ID) {
			g.runIDs = append(g.runIDs, run.ID)
		}
	}
	return out
}

func (s *Server) indexedJobs(ctx context.Context, svc *logs.Service, runs []model.Run) map[logs.JobKey]bool {
	out := map[logs.JobKey]bool{}
	scopes := scopesOf(runs)
	for _, tenant := range slices.Sorted(maps.Keys(scopes)) {
		g := scopes[tenant]
		got, err := svc.Index.IndexedJobs(ctx, tenant, g.repos, g.runIDs)
		if err != nil {
			s.log.WarnContext(ctx, "indexed jobs lookup failed", "tenant", tenant, "err", err.Error())
			continue
		}
		maps.Copy(out, got)
	}
	return out
}

func addFilter(f *logs.Filter, t logTerm) {
	if t.negate {
		f.Exclude = append(f.Exclude, t.value)
		return
	}
	f.Include = append(f.Include, t.value)
}

func indexQuery(terms []logTerm, since, until time.Time) logs.Query {
	q := logs.Query{Since: since, Until: until}
	var text []string
	for _, t := range terms {
		switch t.field {
		case "":
			tok := t.value
			if strings.ContainsAny(tok, " \t") {
				tok = `"` + tok + `"`
			}
			if t.negate {
				tok = "-" + tok
			}
			text = append(text, tok)
		case logFacetRepo:
			addFilter(&q.Repo, t)
		case logFacetWorkflow:
			addFilter(&q.Workflow, t)
		case logFacetJob:
			addFilter(&q.Job, t)
		case logFacetStep:
			addFilter(&q.Step, t)
		case logFacetLevel:
			addFilter(&q.Level, t)
		case logFieldRun:
			addFilter(&q.Run, t)
		}
	}
	q.Text = strings.Join(text, " ")
	return q
}

func (s *Server) searchIndexed(ctx context.Context, svc *logs.Service, sc *logScan, runs []model.Run) {
	base := indexQuery(sc.terms, sc.since, sc.until)
	scopes := scopesOf(runs)
	for _, tenant := range slices.Sorted(maps.Keys(scopes)) {
		g := scopes[tenant]
		q := base
		q.Tenant, q.Repos, q.RunIDs = tenant, g.repos, g.runIDs
		err := svc.Index.SearchLogs(ctx, q, func(l model.LogLine) bool {
			if sc.total >= logMatchCap {
				sc.capped = true
				return false
			}
			sc.add(l)
			return true
		})
		if err != nil {
			s.log.WarnContext(ctx, "log index search failed", "tenant", tenant, "err", err.Error())
			sc.capped = true
		}
	}
}
