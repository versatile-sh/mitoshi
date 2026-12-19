package api

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

// IndexedLogs returns the log service when indexing is on, otherwise nil.
func (s *Handlers) IndexedLogs() *logs.Service {
	if s.deps.Logs == nil || !s.deps.Logs.Indexing() {
		return nil
	}
	return s.deps.Logs
}

func (s *Handlers) storedJobLog(ctx context.Context, run model.Run, job model.Job) (model.JobLog, bool) {
	if s.deps.Logs == nil || job.Status != model.StatusCompleted {
		return model.JobLog{}, false
	}
	jl, ok, err := s.deps.Logs.Read(ctx, run.RunRef, job.ID)
	if err != nil {
		s.log.WarnContext(ctx, "stored job log failed", "repo", run.Repo, "job", job.ID, "err", err.Error())
		return model.JobLog{}, false
	}
	return jl, ok
}

type tenantScope struct {
	Repos  []string
	RunIDs []int64
}

// ScopesOf groups runs by tenant.
func ScopesOf(runs []model.Run) map[string]*tenantScope {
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
		if !slices.Contains(g.Repos, run.Repo) {
			g.Repos = append(g.Repos, run.Repo)
		}
		if !slices.Contains(g.RunIDs, run.ID) {
			g.RunIDs = append(g.RunIDs, run.ID)
		}
	}
	return out
}

func (s *Handlers) indexedJobs(ctx context.Context, svc *logs.Service, runs []model.Run) map[logs.JobKey]bool {
	out := map[logs.JobKey]bool{}
	scopes := ScopesOf(runs)
	for _, tenant := range slices.Sorted(maps.Keys(scopes)) {
		g := scopes[tenant]
		got, err := svc.Index.IndexedJobs(ctx, tenant, g.Repos, g.RunIDs)
		if err != nil {
			s.log.WarnContext(ctx, "indexed jobs lookup failed", "tenant", tenant, "err", err.Error())
			continue
		}
		maps.Copy(out, got)
	}
	return out
}

func addFilter(f *logs.Filter, t LogTerm) {
	if t.Negate {
		f.Exclude = append(f.Exclude, t.Value)
		return
	}
	f.Include = append(f.Include, t.Value)
}

// IndexQuery turns log terms and a range into an index query.
func IndexQuery(terms []LogTerm, since, until time.Time) logs.Query {
	q := logs.Query{Since: since, Until: until}
	var text []string
	for _, t := range terms {
		switch t.Field {
		case "":
			tok := t.Value
			if strings.ContainsAny(tok, " \t") {
				tok = `"` + tok + `"`
			}
			if t.Negate {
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

func (s *Handlers) searchIndexed(ctx context.Context, svc *logs.Service, sc *logScan, runs []model.Run) {
	base := IndexQuery(sc.terms, sc.since, sc.until)
	scopes := ScopesOf(runs)
	for _, tenant := range slices.Sorted(maps.Keys(scopes)) {
		g := scopes[tenant]
		q := base
		q.Tenant, q.Repos, q.RunIDs = tenant, g.Repos, g.RunIDs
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
