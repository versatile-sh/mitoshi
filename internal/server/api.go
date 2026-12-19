package server

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/report"
)

// TrendPoint is one completed run of a workflow with the durations of its jobs and steps.
type TrendPoint = model.TrendPoint

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	var user any
	linked := true
	repos := s.configRepos()
	roles := []string{}
	var providers []ProviderInfo
	discovery := ""
	signedIn := s.opt.Auth == nil
	if a := s.opt.Auth; a != nil {
		providers = a.PublicProviders()
		repos = []string{}
		discovery = s.discoveryMode(nil)
		if sess, ok := s.liveSession(r); ok {
			signedIn = true
			user, linked = sess.login, sess.linked
			if !sess.linked {
				user = "sso"
			}
			roles = s.rolesOf(sess)
			discovery = s.discoveryMode(sess)
			repos = s.visibleRepos(r, false, "")
		}
	} else if s.opt.LocalUser != "" {
		user = s.opt.LocalUser
	}
	ac := s.opt.Actions
	if ac == nil {
		ac = config.Default()
	}
	doc := map[string]any{
		"mode":        s.opt.Mode,
		"repos":       repos,
		"user":        user,
		"linked":      linked,
		"roles":       roles,
		"providers":   providers,
		"sampler":     s.ingestToken() != "" || s.opt.OIDC != nil,
		"preferences": s.preferencesAvailable(),
	}
	if discovery != "" {
		doc["discovery"] = discovery
	}
	if signedIn {
		doc["features"] = featuresView{Features: ac.Features, AI: s.opt.AI.assistant()}
		doc["dashboard"] = ac.Dashboard
		if live, ok := s.settings.liveDashboard(); ok {
			doc["dashboard"] = live
		}
		doc["sinks"] = maskSinks(ac.Sinks)
		if s.opt.Retention != nil {
			doc["retention"] = s.opt.Retention.view()
		}
		if x := s.exportsView(ac); x != nil {
			doc["exports"] = x
		}
	}
	writeJSON(w, http.StatusOK, doc)
}

func (s *Server) configReposIn(org string) []string {
	all := s.configRepos()
	if org == "" {
		return all
	}
	in := make([]string, 0, len(all))
	for _, r := range all {
		if owner, _, _ := strings.Cut(r, "/"); strings.EqualFold(owner, org) {
			in = append(in, r)
		}
	}
	return in
}

func orgParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	org := r.URL.Query().Get("org")
	if org != "" && !tenantPattern.MatchString(org) {
		writeProblem(w, r, http.StatusBadRequest, "invalid org")
		return "", false
	}
	return org, true
}

func (s *Server) configRepos() []string {
	repos := make([]string, 0, len(s.opt.Repos))
	seen := map[string]struct{}{}
	add := func(list []string) {
		for _, r := range list {
			if _, dup := seen[r]; !dup {
				seen[r] = struct{}{}
				repos = append(repos, r)
			}
		}
	}
	if s.settings.canFollow() {
		add(s.settings.followed())
	} else {
		add(s.opt.Repos)
	}
	if s.deps.ExtraRepos != nil {
		add(s.deps.ExtraRepos())
	}
	return repos
}

type failFunc func(w http.ResponseWriter, r *http.Request, code int, msg string)

func plainFail(w http.ResponseWriter, r *http.Request, code int, msg string) {
	writeProblem(w, r, code, msg)
}

func problemFail(w http.ResponseWriter, r *http.Request, code int, msg string) {
	diagProblem(w, r, code, model.ProblemCodeFor(code), http.StatusText(code), msg, 0)
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request, repo string, actions ...Action) bool {
	return s.authorizeWith(w, r, plainFail, repo, actions...)
}

func (s *Server) authorizeWith(w http.ResponseWriter, r *http.Request, fail failFunc, repo string, actions ...Action) bool {
	if !validRepo(repo) {
		fail(w, r, http.StatusBadRequest, "invalid repo")
		return false
	}
	if s.opt.Auth != nil {
		if code, msg := s.check(r, repo, actions...); code != 0 {
			if msg == msgLinkRequired {
				writeProblemCode(w, r, code, model.CodeNotLinked, msg)
			} else {
				fail(w, r, code, msg)
			}
			return false
		}
		return true
	}
	if !s.repos.allows(repo) {
		fail(w, r, http.StatusNotFound, "not found")
		return false
	}
	return true
}

func intParam(r *http.Request, name string, def, lo, hi int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return min(max(v, lo), hi), true
}

func runParams(w http.ResponseWriter, r *http.Request, fail failFunc) (repo string, id int64, attempt int, ok bool) {
	q := r.URL.Query()
	repo = q.Get("repo")
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, r, http.StatusBadRequest, "invalid id")
		return "", 0, 0, false
	}
	if a := q.Get("attempt"); a != "" {
		attempt, err = strconv.Atoi(a)
		if err != nil || attempt < 0 {
			fail(w, r, http.StatusBadRequest, "invalid attempt")
			return "", 0, 0, false
		}
	}
	return repo, id, attempt, true
}

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo := q.Get("repo")
	if !s.authorize(w, r, repo, ActionReadRuns) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	limit, ok := intParam(r, "limit", 50, 1, 200)
	if !ok {
		writeProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	workflow, branch, ref := q.Get("workflow"), q.Get("branch"), q.Get("ref")
	if ref != "" && !model.ValidRefClass(ref) {
		writeProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return
	}
	out := make([]model.RunSummary, 0, limit)
	for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
		if workflow != "" && !strings.EqualFold(rs.Workflow, workflow) {
			continue
		}
		if branch != "" && rs.Branch != branch {
			continue
		}
		if ref != "" && s.refOf(repo, rs) != ref {
			continue
		}
		out = append(out, rs)
		if len(out) == limit {
			break
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) view(w http.ResponseWriter, r *http.Request, actions ...Action) (model.RunView, bool) {
	return s.viewWith(w, r, plainFail, actions...)
}

func (s *Server) viewWith(w http.ResponseWriter, r *http.Request, fail failFunc, actions ...Action) (model.RunView, bool) {
	repo, id, attempt, ok := runParams(w, r, fail)
	if !ok || !s.authorizeWith(w, r, fail, repo, actions...) {
		return model.RunView{}, false
	}
	v, err := s.deps.Hub.View(r.Context(), repo, id, attempt)
	if err != nil {
		s.log.Warn("view failed", "repo", repo, "run", id, "err", err.Error())
		s.upstreamProblem(w, r, err, "run unavailable")
		return model.RunView{}, false
	}
	return v, true
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, ActionReadRuns)
	if !ok {
		return
	}
	if s.opt.Auth != nil {
		if code, _ := s.check(r, r.URL.Query().Get("repo"), ActionReadAnalysis); code != 0 {
			v.Analysis = model.Analysis{}
		}
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleSamples(w http.ResponseWriter, r *http.Request) {
	job, err := strconv.ParseInt(r.URL.Query().Get("job"), 10, 64)
	if err != nil || job <= 0 {
		writeProblem(w, r, http.StatusBadRequest, "invalid job")
		return
	}
	v, ok := s.view(w, r, ActionReadSamples)
	if !ok {
		return
	}
	out := s.loadSamples(r.Context(), v.Run)[job]
	if out == nil {
		out = []model.Sample{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) loadSamples(ctx context.Context, run model.Run) map[int64][]model.Sample {
	if s.deps.Store != nil {
		if m, err := s.deps.Store.Samples(ctx, run.RunRef); err == nil && len(m) > 0 {
			return m
		}
	}
	if s.deps.Samples != nil {
		if m, err := s.deps.Samples.Samples(ctx, run); err == nil {
			return m
		}
	}
	return nil
}

func (s *Server) handleAnalysis(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "md" && format != "prompt" {
		writeProblem(w, r, http.StatusBadRequest, "invalid format")
		return
	}
	action := ActionReadAnalysis
	if format == "md" || format == "prompt" {
		action = ActionExport
	}
	v, ok := s.view(w, r, action)
	if !ok {
		return
	}
	if format == "md" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte(report.Markdown(v)))
		return
	}
	if format == "prompt" {
		in := report.PromptInput{View: v}
		if v.Diagnosis != nil {
			in.Failures = v.Diagnosis.Failures
		}
		if wt, ok := s.deps.Workflows.(model.WorkflowTextSource); ok && !(s.opt.LocalRuns && isLocalRepo(v.Run.Repo)) {
			text, err := wt.WorkflowText(r.Context(), v.Run)
			if err != nil {
				s.log.Warn("workflow text unavailable", "repo", v.Run.Repo, "run", v.Run.ID, "err", err.Error())
			}
			in.WorkflowYAML = text
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte(report.Prompt(in)))
		return
	}
	writeJSON(w, http.StatusOK, v.Analysis)
}

func (s *Server) handleTrends(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, workflow := q.Get("repo"), q.Get("workflow")
	if !s.authorize(w, r, repo, ActionReadRuns) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	limit, ok := intParam(r, "limit", 30, 1, 100)
	if !ok {
		writeProblem(w, r, http.StatusBadRequest, "invalid limit")
		return
	}
	opt := model.ListOptions{Workflow: workflow, Limit: limit}
	seen := map[model.RunRef]struct{}{}
	var runs []model.Run
	add := func(list []model.Run) {
		for _, run := range list {
			if _, dup := seen[run.RunRef]; dup || run.Status != model.StatusCompleted || !within(run.CreatedAt, since, until) {
				continue
			}
			seen[run.RunRef] = struct{}{}
			runs = append(runs, run)
		}
	}
	if s.deps.Store != nil {
		if list, err := s.deps.Store.ListRuns(r.Context(), repo, opt); err == nil {
			add(list)
		}
	}
	if s.deps.Source != nil {
		if list, err := s.deps.Source.ListRuns(r.Context(), repo, opt); err == nil {
			add(list)
		}
	}
	points := make([]TrendPoint, 0, len(runs))
	have := map[int64]struct{}{}
	for _, run := range runs {
		have[run.ID] = struct{}{}
		points = append(points, trendPoint(run))
	}
	for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
		if _, dup := have[rs.ID]; dup || rs.Status != model.StatusCompleted || (workflow != "" && !strings.EqualFold(rs.Workflow, workflow)) {
			continue
		}
		have[rs.ID] = struct{}{}
		points = append(points, summaryPoint(rs))
	}
	sort.Slice(points, func(i, j int) bool { return points[i].CreatedAt.Before(points[j].CreatedAt) })
	if len(points) > limit {
		points = points[len(points)-limit:]
	}
	writeJSON(w, http.StatusOK, points)
}

func summaryPoint(rs model.RunSummary) TrendPoint {
	return TrendPoint{
		RunID: rs.ID, CreatedAt: rs.CreatedAt, DurationS: rs.DurationS, Conclusion: rs.Conclusion,
		Jobs: map[string]float64{}, Steps: map[string]float64{},
	}
}

func spanS(start *time.Time, end *time.Time) float64 {
	if start == nil || end == nil || end.Before(*start) {
		return 0
	}
	return end.Sub(*start).Seconds()
}

func trendPoint(run model.Run) TrendPoint {
	p := TrendPoint{
		RunID: run.ID, CreatedAt: run.CreatedAt, Conclusion: run.Conclusion,
		Jobs: map[string]float64{}, Steps: map[string]float64{},
	}
	start := run.StartedAt
	if start == nil {
		start = &run.CreatedAt
	}
	p.DurationS = spanS(start, run.CompletedAt)
	for _, j := range run.Jobs {
		p.Jobs[j.Name] = spanS(j.StartedAt, j.CompletedAt)
		for _, st := range j.Steps {
			p.Steps[j.Name+"/"+st.Name] = spanS(st.StartedAt, st.CompletedAt)
		}
	}
	return p
}
