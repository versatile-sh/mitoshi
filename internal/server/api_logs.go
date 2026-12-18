package server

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
)

const (
	logDefaultLimit  = 1000
	logMaxLimit      = 5000
	logMaxQuery      = 512
	logRunsPerRepo   = 30
	logRunsTotal     = 150
	logMatchCap      = 200000
	logHistBuckets   = 48
	logFacetTop      = 10
	logRunWorkers    = 4
	logSearchBudget  = 25 * time.Second
	runCacheTTL      = 10 * time.Minute
	logSourceCache   = "cache"
	logFacetRepo     = "repo"
	logFacetWorkflow = "workflow"
	logFacetJob      = "job"
	logFacetStep     = "step"
	logFacetLevel    = "level"
	logFieldRun      = "run"
)

var logFields = []string{logFacetRepo, logFacetWorkflow, logFacetJob, logFacetStep, logFacetLevel, logFieldRun}

var logTokenPattern = regexp.MustCompile(`\s*(-?)(?:([A-Za-z_]+):)?(?:"([^"]*)"|(\S+))`)

type logTerm struct {
	field  string
	value  string
	negate bool
}

func parseLogQuery(q string) []logTerm {
	var terms []logTerm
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
			terms = append(terms, logTerm{field: name, value: strings.ToLower(value), negate: negate})
		case name != "":
			if m[4] == "" {
				value = `"` + value + `"`
			}
			terms = append(terms, logTerm{value: strings.ToLower(name + ":" + value), negate: negate})
		default:
			terms = append(terms, logTerm{value: strings.ToLower(value), negate: negate})
		}
	}
	return terms
}

func (t logTerm) hits(l model.LogLine) bool {
	switch t.field {
	case "":
		return strings.Contains(strings.ToLower(l.Text), t.value)
	case logFieldRun:
		return strconv.FormatInt(l.RunID, 10) == t.value
	case logFacetLevel:
		return l.Level == t.value
	}
	return strings.Contains(strings.ToLower(logField(l, t.field)), t.value)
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

func matchesLog(l model.LogLine, terms []logTerm) bool {
	for _, t := range terms {
		if t.negate && t.hits(l) {
			return false
		}
	}
	byField := map[string]bool{}
	for _, t := range terms {
		if t.negate {
			continue
		}
		hit := t.hits(l)
		if t.field == "" {
			if !hit {
				return false
			}
			continue
		}
		byField[t.field] = byField[t.field] || hit
	}
	for _, ok := range byField {
		if !ok {
			return false
		}
	}
	return true
}

func positiveValues(terms []logTerm, field string) []string {
	var out []string
	for _, t := range terms {
		if t.field == field && !t.negate {
			out = append(out, t.value)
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

func levelOf(text string) string {
	l := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.HasPrefix(l, "##[error]"), strings.HasPrefix(l, "::error"), strings.HasPrefix(l, "error"),
		strings.HasPrefix(l, "fatal"), strings.HasPrefix(l, "panic:"), strings.HasPrefix(l, "--- fail"),
		strings.HasPrefix(l, "fail\t"), strings.HasPrefix(l, "fail "), strings.HasPrefix(l, "npm err!"):
		return model.LevelError
	case strings.HasPrefix(l, "##[warning]"), strings.HasPrefix(l, "::warning"), strings.HasPrefix(l, "warn"),
		strings.HasPrefix(l, "npm warn"):
		return model.LevelWarn
	}
	return model.LevelInfo
}

func lineTime(raw string, fallback time.Time) time.Time {
	i := strings.IndexByte(raw, ' ')
	if i < 20 || i > 34 || raw[i-1] != 'Z' {
		return fallback
	}
	if t, err := time.Parse(time.RFC3339Nano, raw[:i]); err == nil {
		return t
	}
	return fallback
}

func (s *Server) requireLinked(w http.ResponseWriter, r *http.Request) bool {
	if s.opt.Auth == nil {
		return true
	}
	sess, ok := s.liveSession(r)
	switch {
	case !ok:
		writeProblem(w, r, http.StatusUnauthorized, "login required")
		return false
	case !sess.linked:
		writeProblemCode(w, r, http.StatusForbidden, model.CodeNotLinked, msgLinkRequired)
		return false
	}
	return true
}

func (s *Server) canDo(r *http.Request, repo string, actions ...Action) bool {
	if !validRepo(repo) {
		return false
	}
	if s.opt.Auth != nil {
		code, _ := s.check(r, repo, actions...)
		return code == 0
	}
	return s.repos.allows(repo)
}

func (s *Server) repoRun(ctx context.Context, repo string, rs model.RunSummary) (model.Run, bool) {
	key := repo + "#" + strconv.FormatInt(rs.ID, 10) + "#" + strconv.Itoa(rs.Attempt)
	if run, ok := s.runCache.get(key); ok {
		return run, true
	}
	if s.deps.Source == nil {
		return model.Run{}, false
	}
	run, err := s.deps.Source.GetRun(ctx, repo, rs.ID, rs.Attempt)
	if err != nil {
		return model.Run{}, false
	}
	s.runCache.put(key, run)
	return run, true
}

type scanRef struct {
	repo string
	rs   model.RunSummary
}

func failedRun(c model.Conclusion) bool {
	return c == model.ConclusionFailure || c == model.ConclusionTimedOut || c == model.ConclusionCancelled
}

func (s *Server) logTargets(r *http.Request, terms []logTerm, since, until time.Time, org string) ([]scanRef, bool) {
	repoTerms := positiveValues(terms, logFacetRepo)
	wfTerms := positiveValues(terms, logFacetWorkflow)
	runTerms := positiveValues(terms, logFieldRun)
	var refs []scanRef
	truncated := false
	for _, repo := range s.configReposIn(org) {
		if !anyContains(repoTerms, repo) || !s.canDo(r, repo, ActionReadRuns, ActionExport) {
			continue
		}
		var failed, other []model.RunSummary
		for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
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
		if len(picked) > logRunsPerRepo {
			picked, truncated = picked[:logRunsPerRepo], true
		}
		for _, rs := range picked {
			refs = append(refs, scanRef{repo: repo, rs: rs})
		}
	}
	if len(refs) > logRunsTotal {
		refs, truncated = refs[:logRunsTotal], true
	}
	return refs, truncated
}

func (s *Server) loadRuns(ctx context.Context, refs []scanRef) []model.Run {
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
	terms     []logTerm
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
				T: t.UTC(), Repo: run.Repo, Workflow: run.Workflow, RunID: run.ID, Attempt: run.Attempt,
				Job: job.Name, JobID: job.ID, Step: seg.Name, Text: seg.Lines[i],
			}
			l.Level = levelOf(l.Text)
			if matchesLog(l, sc.terms) {
				sc.add(l)
			}
		}
	}
}

func histogramOf(times []int64, errs []bool, since, until time.Time) []model.LogBucket {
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
	size := float64(to-from) / logHistBuckets
	out := make([]model.LogBucket, logHistBuckets)
	for i := range out {
		out[i].T = time.UnixMilli(from + int64(float64(i)*size)).UTC()
	}
	for i, ms := range times {
		b := min(logHistBuckets-1, max(0, int(float64(ms-from)/size)))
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

func (s *Server) handleLogSearch(w http.ResponseWriter, r *http.Request) {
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
		writeProblem(w, r, http.StatusBadRequest, "query is too long")
		return
	}
	limit, ok := intParam(r, "limit", logDefaultLimit, 1, logMaxLimit)
	if !ok {
		writeProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	sc := &logScan{terms: parseLogQuery(q), since: since, until: until, limit: limit, facets: map[string]map[string]int{}}
	refs, truncated := s.logTargets(r, sc.terms, since, until, org)
	lctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	runs := s.loadRuns(lctx, refs)
	ctx := model.WithCachedLogsOnly(lctx)
	jobTerms := positiveValues(sc.terms, logFacetJob)
	for _, run := range runs {
		src, hasSrc := s.diagSource(run.Repo)
		for _, job := range run.Jobs {
			if ctx.Err() != nil {
				break
			}
			if job.Status != model.StatusCompleted || !anyContains(jobTerms, job.Name) {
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
	writeJSON(w, http.StatusOK, model.LogSearch{
		Lines:     sc.kept,
		Total:     sc.total,
		Histogram: histogramOf(sc.times, sc.errs, since, until),
		Fields:    facetsOf(sc.facets),
		Coverage: model.LogCoverage{
			Source: logSourceCache, RunsScanned: len(runs), JobsSearched: sc.jobsFound,
			JobsNotCached: sc.jobsMiss, Truncated: truncated || sc.capped,
		},
	})
}
