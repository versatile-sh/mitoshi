package server

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// TrendPoint is one completed run of a workflow with the durations of its jobs and steps.
type TrendPoint struct {
	RunID      int64              `json:"run_id"`
	CreatedAt  time.Time          `json:"created_at"`
	DurationS  float64            `json:"duration_s"`
	Conclusion model.Conclusion   `json:"conclusion"`
	Jobs       map[string]float64 `json:"jobs"`
	Steps      map[string]float64 `json:"steps"`
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	var user any
	linked := true
	if s.opt.Auth != nil {
		if sess, ok := s.opt.Auth.session(r); ok {
			user, linked = sess.login, sess.linked
			if !sess.linked {
				user = "sso"
			}
		}
	}
	repos := s.opt.Repos
	if repos == nil {
		repos = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":    s.opt.Mode,
		"repos":   repos,
		"user":    user,
		"linked":  linked,
		"sampler": s.opt.IngestToken != "" || s.opt.OIDC != nil,
	})
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request, repo string, actions ...Action) bool {
	if !validRepo(repo) {
		writeErr(w, http.StatusBadRequest, "invalid repo")
		return false
	}
	if s.opt.Auth != nil {
		if code, msg := s.check(r, repo, actions...); code != 0 {
			writeErr(w, code, msg)
			return false
		}
		return true
	}
	if !s.repos.allows(repo) {
		writeErr(w, http.StatusNotFound, "not found")
		return false
	}
	return true
}

func intParam(r *http.Request, name string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	return min(max(v, lo), hi)
}

func runParams(w http.ResponseWriter, r *http.Request) (repo string, id int64, attempt int, ok bool) {
	q := r.URL.Query()
	repo = q.Get("repo")
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return "", 0, 0, false
	}
	if a := q.Get("attempt"); a != "" {
		attempt, err = strconv.Atoi(a)
		if err != nil || attempt < 0 {
			writeErr(w, http.StatusBadRequest, "invalid attempt")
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
	limit := intParam(r, "limit", 50, 1, 200)
	workflow, branch := q.Get("workflow"), q.Get("branch")
	out := make([]model.RunSummary, 0, limit)
	for _, rs := range s.deps.Hub.Runs(repo) {
		if workflow != "" && !strings.EqualFold(rs.Workflow, workflow) {
			continue
		}
		if branch != "" && rs.Branch != branch {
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
	repo, id, attempt, ok := runParams(w, r)
	if !ok || !s.authorize(w, r, repo, actions...) {
		return model.RunView{}, false
	}
	v, err := s.deps.Hub.View(r.Context(), repo, id, attempt)
	if err != nil {
		s.log.Warn("view failed", "repo", repo, "run", id, "err", err.Error())
		writeErr(w, http.StatusBadGateway, "run unavailable")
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
		writeErr(w, http.StatusBadRequest, "invalid job")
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
	if format != "" && format != "json" && format != "md" {
		writeErr(w, http.StatusBadRequest, "invalid format")
		return
	}
	action := ActionReadAnalysis
	if format == "md" {
		action = ActionExport
	}
	v, ok := s.view(w, r, action)
	if !ok {
		return
	}
	if format == "md" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte(renderMarkdown(v.Analysis)))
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
	limit := intParam(r, "limit", 30, 1, 100)
	opt := model.ListOptions{Workflow: workflow, Limit: limit}
	seen := map[model.RunRef]struct{}{}
	var runs []model.Run
	add := func(list []model.Run) {
		for _, run := range list {
			if _, dup := seen[run.RunRef]; dup || run.Status != model.StatusCompleted {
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
	sort.Slice(runs, func(i, j int) bool { return runs[i].CreatedAt.After(runs[j].CreatedAt) })
	if len(runs) > limit {
		runs = runs[:limit]
	}
	out := make([]TrendPoint, 0, len(runs))
	for i := len(runs) - 1; i >= 0; i-- {
		out = append(out, trendPoint(runs[i]))
	}
	writeJSON(w, http.StatusOK, out)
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

func renderMarkdown(a model.Analysis) string {
	var b strings.Builder
	b.WriteString("# Run ")
	b.WriteString(strconv.FormatInt(a.Run.ID, 10))
	b.WriteString(" attempt ")
	b.WriteString(strconv.Itoa(a.Run.Attempt))
	b.WriteString("\n\n")
	b.WriteString("- repo: " + inline(a.Run.Repo) + "\n")
	b.WriteString("- status: " + inline(string(a.Status)) + "\n")
	b.WriteString("- wall: " + strconv.FormatFloat(a.Totals.WallS, 'f', 0, 64) + " s\n")
	b.WriteString("- runner time: " + strconv.FormatFloat(a.Totals.RunnerS, 'f', 0, 64) + " s\n")
	b.WriteString("\n## Findings\n\n")
	if len(a.Findings) == 0 {
		b.WriteString("No findings.\n")
	}
	for _, f := range a.Findings {
		b.WriteString("- [" + inline(f.Severity) + "] " + inline(f.ID) + " " + inline(f.Title))
		if f.Action.Text != "" {
			b.WriteString(": " + inline(f.Action.Text))
		}
		b.WriteString("\n")
		keys := make([]string, 0, len(f.Untrusted))
		for k := range f.Untrusted {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.WriteString("  - " + inline(k) + " (untrusted data): `" + inline(f.Untrusted[k]) + "`\n")
		}
	}
	if len(a.Coverage.Skipped) > 0 {
		b.WriteString("\n## Skipped detectors\n\n")
		for _, sk := range a.Coverage.Skipped {
			b.WriteString("- " + inline(sk.ID) + ": " + inline(sk.Reason) + "\n")
		}
	}
	return b.String()
}

func inline(s string) string {
	s = strings.NewReplacer("`", "'", "\r", " ", "\n", " ", "<", "&lt;", ">", "&gt;").Replace(s)
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}
