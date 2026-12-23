package api

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const logDefaultLimit = 1000

const logMaxLimit = 5000

const logMaxQuery = 512

const logRunsPerRepo = 30

const logRunsTotal = 150

const logMatchCap = 200000

// LogHistBuckets is the bucket count of a log histogram.
const LogHistBuckets = 48

const logFacetTop = 10

const logRunWorkers = 4

const logSearchBudget = 25 * time.Second

const logSourceCache = "cache"

const logSourceIndex = "index"

const logFacetRepo = "repo"

const logFacetWorkflow = "workflow"

const logFacetJob = "job"

const logFacetStep = "step"

const logFacetLevel = "level"

const logFieldRun = "run"

var logFields = []string{logFacetRepo, logFacetWorkflow, logFacetJob, logFacetStep, logFacetLevel, logFieldRun}

var logTokenPattern = regexp.MustCompile(`\s*(-?)(?:([A-Za-z_]+):)?(?:"([^"]*)"|(\S+))`)

// LogTerm is one term of a parsed log query.
type LogTerm struct {
	Field  string
	Value  string
	Negate bool
}

// ParseLogQuery splits a log search into field, negated and quoted terms.
func ParseLogQuery(q string) []LogTerm {
	var terms []LogTerm
	for _, m := range logTokenPattern.FindAllStringSubmatch(q, -1) {
		negate := m[1] == "-"
		name := strings.ToLower(m[2])
		quoted := m[3]
		value := quoted
		if value == "" {
			value = m[4]
		}
		if value == "" {
			continue
		}
		switch {
		case name != "" && slices.Contains(logFields, name):
			terms = append(terms, LogTerm{Field: name, Value: strings.ToLower(value), Negate: negate})
		case name != "":
			if m[4] == "" {
				value = `"` + value + `"`
			}
			terms = append(terms, LogTerm{Value: strings.ToLower(name + ":" + value), Negate: negate})
		default:
			terms = append(terms, LogTerm{Value: strings.ToLower(value), Negate: negate})
		}
	}
	return terms
}

func (t LogTerm) hits(l model.LogLine) bool {
	switch t.Field {
	case "":
		return strings.Contains(strings.ToLower(l.Text), t.Value)
	case logFieldRun:
		return strconv.FormatInt(l.RunID, 10) == t.Value
	case logFacetLevel:
		return l.Level == t.Value
	}
	return strings.Contains(strings.ToLower(logField(l, t.Field)), t.Value)
}

func logField(l model.LogLine, field string) string {
	switch field {
	case logFacetRepo:
		return l.Repo
	case logFacetWorkflow:
		return l.Workflow
	case logFacetJob:
		return l.Job
	case logFacetStep:
		return l.Step
	case logFacetLevel:
		return l.Level
	}
	return strconv.FormatInt(l.RunID, 10)
}

// MatchesLog reports whether a log line satisfies every term.
func MatchesLog(l model.LogLine, terms []LogTerm) bool {
	for _, t := range terms {
		if t.Negate && t.hits(l) {
			return false
		}
	}
	byField := map[string]bool{}
	for _, t := range terms {
		if t.Negate {
			continue
		}
		hit := t.hits(l)
		if t.Field == "" {
			if !hit {
				return false
			}
			continue
		}
		byField[t.Field] = byField[t.Field] || hit
	}
	for _, ok := range byField {
		if !ok {
			return false
		}
	}
	return true
}

func positiveValues(terms []LogTerm, field string) []string {
	var out []string
	for _, t := range terms {
		if t.Field == field && !t.Negate {
			out = append(out, t.Value)
		}
	}
	return out
}

func anyContains(values []string, s string) bool {
	if len(values) == 0 {
		return true
	}
	s = strings.ToLower(s)
	return slices.ContainsFunc(values, func(v string) bool { return strings.Contains(s, v) })
}

// LevelOf classifies a log line as error, warning or info.
func LevelOf(text string) string { return logs.LevelOf(text) }

func lineTime(raw string, fallback time.Time) time.Time { return logs.LineTime(raw, fallback) }

func (s *Handlers) requireLinked(w http.ResponseWriter, r *http.Request) bool {
	if s.opt.Auth == nil {
		return true
	}
	sess, ok := s.live(r)
	switch {
	case !ok:
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
		return false
	case !sess.Admitted():
		httpx.WriteProblemCode(w, r, http.StatusForbidden, model.CodeNotLinked, guard.MsgLinkRequired)
		return false
	}
	return true
}

// CanDo reports whether the caller may perform every action on repo, without writing a response.
func (s *Handlers) CanDo(r *http.Request, repo string, actions ...rbac.Action) bool {
	if !httpx.ValidRepo(repo) {
		return false
	}
	if s.opt.Auth != nil {
		code, _ := s.G.Check(r, repo, actions...)
		return code == 0
	}
	return s.repos.Allows(repo)
}

func (s *Handlers) repoRun(ctx context.Context, repo string, rs model.RunSummary) (model.Run, bool) {
	key := repo + "#" + strconv.FormatInt(rs.ID, 10) + "#" + strconv.Itoa(rs.Attempt)
	if s.deps.Source == nil {
		return model.Run{}, false
	}
	run, err := s.cache.Run.Of(ctx, key, func(ctx context.Context) (model.Run, error) {
		return s.deps.Source.GetRun(ctx, repo, rs.ID, rs.Attempt)
	})
	return run, err == nil
}

type scanRef struct {
	repo string
	rs   model.RunSummary
}

func failedRun(c model.Conclusion) bool {
	return c == model.ConclusionFailure || c == model.ConclusionTimedOut || c == model.ConclusionCancelled
}

func (s *Handlers) logTargets(w http.ResponseWriter, r *http.Request, terms []LogTerm, since, until time.Time, org string) ([]scanRef, bool) {
	repoTerms := positiveValues(terms, logFacetRepo)
	wfTerms := positiveValues(terms, logFacetWorkflow)
	runTerms := positiveValues(terms, logFieldRun)
	scan := s.scan.or(Scan{PerRepo: logRunsPerRepo, Total: logRunsTotal})
	var refs []scanRef
	truncated := false
	repos := slices.DeleteFunc(slices.Clone(s.ConfigReposIn(org)), func(repo string) bool {
		return !anyContains(repoTerms, repo) || !s.CanDo(r, repo, rbac.ActionReadRuns, rbac.ActionExport)
	})
	s.listed(r.Context(), w, repos...)
	for _, repo := range repos {
		var failed, other []model.RunSummary
		for _, rs := range inRange(s.runs(r.Context(), repo), since, until) {
			if rs.Status != model.StatusCompleted || !anyContains(wfTerms, rs.Workflow) {
				continue
			}
			if len(runTerms) > 0 && !slices.Contains(runTerms, strconv.FormatInt(rs.ID, 10)) {
				continue
			}
			if failedRun(rs.Conclusion) {
				failed = append(failed, rs)
			} else {
				other = append(other, rs)
			}
		}
		picked := append(failed, other...)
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

func (s *Handlers) loadRuns(ctx context.Context, refs []scanRef) []model.Run {
	runs := make([]model.Run, len(refs))
	ok := make([]bool, len(refs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, logRunWorkers)
	for i := range refs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			runs[i], ok[i] = s.repoRun(ctx, refs[i].repo, refs[i].rs)
		}()
	}
	wg.Wait()
	out := runs[:0]
	for i, run := range runs {
		if ok[i] {
			out = append(out, run)
		}
	}
	return out
}

type logScan struct {
	terms     []LogTerm
	since     time.Time
	until     time.Time
	limit     int
	total     int
	capped    bool
	kept      []model.LogLine
	times     []int64
	errs      []bool
	facets    map[string]map[string]int
	jobsFound int
	jobsMiss  int
}

func (sc *logScan) add(l model.LogLine) {
	sc.total++
	sc.times = append(sc.times, l.T.UnixMilli())
	sc.errs = append(sc.errs, l.Level == model.LevelError)
	for _, f := range logFields[:5] {
		if sc.facets[f] == nil {
			sc.facets[f] = map[string]int{}
		}
		sc.facets[f][logField(l, f)]++
	}
	sc.kept = append(sc.kept, l)
	if len(sc.kept) > 4*sc.limit {
		sc.trim()
	}
}

func (sc *logScan) trim() {
	slices.SortStableFunc(sc.kept, func(a, b model.LogLine) int { return b.T.Compare(a.T) })
	sc.kept = sc.kept[:min(len(sc.kept), sc.limit)]
}

func (sc *logScan) job(run model.Run, job model.Job, jl model.JobLog) {
	fallback := run.CreatedAt
	if job.StartedAt != nil {
		fallback = *job.StartedAt
	}
	for _, seg := range diag.Split(jl.Text, jl.SkippedLines, job.Steps) {
		for i, raw := range seg.Raw {
			if sc.total >= logMatchCap {
				sc.capped = true
				return
			}
			t := lineTime(raw, fallback)
			if !within(t, sc.since, sc.until) {
				continue
			}
			l := model.LogLine{
				T: t.UTC(), N: seg.First + i, Repo: run.Repo, Workflow: run.Workflow, RunID: run.ID, Attempt: run.Attempt,
				Job: job.Name, JobID: job.ID, Step: seg.Name, Text: seg.Lines[i],
			}
			l.Level = LevelOf(l.Text)
			if MatchesLog(l, sc.terms) {
				sc.add(l)
			}
		}
	}
}

// HistogramOf buckets log times and error flags into a fixed number of buckets.
func HistogramOf(times []int64, errs []bool, since, until time.Time) []model.LogBucket {
	if len(times) == 0 {
		return []model.LogBucket{}
	}
	from, to := slices.Min(times), slices.Max(times)
	if !since.IsZero() {
		from = since.UnixMilli()
	}
	if !until.IsZero() {
		to = until.UnixMilli()
	}
	if to <= from {
		to = from + 1000
	}
	size := float64(to-from) / LogHistBuckets
	out := make([]model.LogBucket, LogHistBuckets)
	for i := range out {
		out[i].T = time.UnixMilli(from + int64(float64(i)*size)).UTC()
	}
	for i, ms := range times {
		b := min(LogHistBuckets-1, max(0, int(float64(ms-from)/size)))
		out[b].Count++
		if errs[i] {
			out[b].Errors++
		}
	}
	return out
}

func facetsOf(counts map[string]map[string]int) map[string][]model.FacetValue {
	out := map[string][]model.FacetValue{}
	for _, f := range logFields[:5] {
		vals := make([]model.FacetValue, 0, len(counts[f]))
		for v, n := range counts[f] {
			vals = append(vals, model.FacetValue{Value: v, Count: n})
		}
		slices.SortFunc(vals, func(a, b model.FacetValue) int {
			if a.Count != b.Count {
				return b.Count - a.Count
			}
			return strings.Compare(a.Value, b.Value)
		})
		out[f] = vals[:min(len(vals), logFacetTop)]
	}
	return out
}

// LogSearch serves the log search across runs.
func (s *Handlers) LogSearch(w http.ResponseWriter, r *http.Request) {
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
	q := r.URL.Query().Get("query")
	if len(q) > logMaxQuery {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "query is too long")
		return
	}
	limit, ok := httpx.IntParam(r, "limit", logDefaultLimit, 1, logMaxLimit)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	sc := &logScan{terms: ParseLogQuery(q), since: since, until: until, limit: limit, facets: map[string]map[string]int{}}
	refs, truncated := s.logTargets(w, r, sc.terms, since, until, org)
	lctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	runs := s.loadRuns(lctx, refs)
	ctx := model.WithCachedLogsOnly(lctx)
	jobTerms := positiveValues(sc.terms, logFacetJob)
	source := logSourceCache
	indexed := map[logs.JobKey]bool{}
	if svc := s.IndexedLogs(); svc != nil {
		source = logSourceIndex
		indexed = s.indexedJobs(lctx, svc, runs)
		s.searchIndexed(lctx, svc, sc, runs)
	}
	for _, run := range runs {
		src, hasSrc := s.diagSource(run.Repo)
		for _, job := range run.Jobs {
			if ctx.Err() != nil {
				break
			}
			if job.Status != model.StatusCompleted || !anyContains(jobTerms, job.Name) {
				continue
			}
			if indexed[logs.JobKey{Repo: run.Repo, RunID: run.ID, Attempt: run.Attempt, JobID: job.ID}] {
				sc.jobsFound++
				continue
			}
			if !hasSrc {
				sc.jobsMiss++
				continue
			}
			jl, err := src.JobLog(ctx, run.Repo, job.ID, true)
			if err != nil {
				sc.jobsMiss++
				continue
			}
			sc.jobsFound++
			sc.job(run, job, jl)
		}
	}
	sc.trim()
	if sc.kept == nil {
		sc.kept = []model.LogLine{}
	}
	httpx.WriteJSON(w, http.StatusOK, model.LogSearch{
		Lines:     sc.kept,
		Total:     sc.total,
		Histogram: HistogramOf(sc.times, sc.errs, since, until),
		Fields:    facetsOf(sc.facets),
		Coverage: model.LogCoverage{
			Source: source, RunsScanned: len(runs), JobsSearched: sc.jobsFound,
			JobsNotCached: sc.jobsMiss, Truncated: truncated || sc.capped,
		},
	})
}
