package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/uireport"
	"github.com/versatile-sh/mitoshi/internal/uicover"
)

const (
	uiFleetViews = 500
	uiFleetRules = 200
	uiMaxView    = 400
)

func (s *Handlers) uiProblem(w http.ResponseWriter, r *http.Request, run model.Run, err error) {
	if errors.Is(err, uireport.ErrReading) {
		httpx.DiagProblem(w, r, http.StatusServiceUnavailable, "not_ready", "Still reading", "the interface files of this run are still being read from its artifacts", e2eRetryAfter)
		return
	}
	s.log.WarnContext(r.Context(), "interface report failed", "repo", run.Repo, "run", run.ID, "err", err.Error())
	httpx.UpstreamProblem(s.now, w, r, err, "interface report unavailable")
}

func (s *Handlers) uiRun(w http.ResponseWriter, r *http.Request) (run model.Run, asCSV, ok bool) {
	if asCSV, ok = csvFormat(w, r); !ok {
		return model.Run{}, false, false
	}
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	return v.Run, asCSV, ok
}

// RunInterface serves which controls of the interface the tests of one run used, and what the run changed.
func (s *Handlers) RunInterface(w http.ResponseWriter, r *http.Request) {
	run, asCSV, ok := s.uiRun(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	got, err := s.ui.Coverage(ctx, run, asCSV)
	if err != nil {
		s.uiProblem(w, r, run, err)
		return
	}
	if asCSV {
		writeCSV(w, "interface-run-"+csvID(run.ID), uiControlCSV(run.RunRef), got.Controls)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, got)
}

func withoutMessages(rows []model.A11yProblemRow) {
	for i := range rows {
		rows[i].Message = ""
	}
}

// RunInterfaceView serves the controls of one view of a run with their places, the tests that used them and their accessibility problems.
func (s *Handlers) RunInterfaceView(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("view")
	if name == "" || len(name) > uiMaxView {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "view must be the address of a view")
		return
	}
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	got, found, err := s.ui.View(ctx, v.Run, name)
	switch {
	case err != nil:
		s.uiProblem(w, r, v.Run, err)
		return
	case !found:
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	if !s.CanDo(r, v.Run.Repo, rbac.ActionReadRuns, rbac.ActionExport) {
		withoutMessages(got.Problems)
	}
	httpx.WriteJSON(w, http.StatusOK, got)
}

// RunA11y serves the accessibility problems of the pages that the tests of one run opened, and what the run changed.
// What a tool said about an element stays out without the export permission.
func (s *Handlers) RunA11y(w http.ResponseWriter, r *http.Request) {
	run, asCSV, ok := s.uiRun(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	got, err := s.ui.Access(ctx, run, asCSV)
	if err != nil {
		s.uiProblem(w, r, run, err)
		return
	}
	if got.CanReadDetail = s.CanDo(r, run.Repo, rbac.ActionReadRuns, rbac.ActionExport); !got.CanReadDetail {
		withoutMessages(got.Problems)
		withoutMessages(got.Fixed)
	}
	if asCSV {
		writeCSV(w, "accessibility-run-"+csvID(run.ID), uiProblemCSV(run.RunRef, got.Rules), uiProblemPlaces(got))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, got)
}

// PRInterface serves what the runs on the head commit of a pull request changed on the interface.
// It answers within a few seconds with what is read by then and counts the rest.
func (s *Handlers) PRInterface(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	number, err := strconv.Atoi(r.URL.Query().Get("number"))
	if err != nil || number <= 0 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid number")
		return
	}
	src := s.prSource(repo)
	if src == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	pr, err := src.PullRequest(github.WithStale(r.Context()), repo, number)
	if err != nil {
		s.log.WarnContext(r.Context(), "pull request failed", "repo", repo, "number", number, "err", err.Error())
		httpx.UpstreamProblem(s.now, w, r, err, "pull request unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2ePullWait)
	defer cancel()
	out, err := s.ui.Pull(ctx, pr)
	if err != nil {
		s.uiProblem(w, r, model.Run{RunRef: model.RunRef{Repo: repo}}, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) uiOf(ctx context.Context, repo string, win model.E2EWindow) (model.UIFleet, error) {
	key := strings.Join([]string{
		strings.ToLower(repo), strconv.FormatInt(win.Since.Unix(), 10), strconv.FormatInt(win.Until.Unix(), 10), win.Workflow, win.RefClass,
	}, "\x00")
	if got, ok := s.uiCache.Get(key); ok {
		return got, nil
	}
	runs, more, err := s.ui.Runs(ctx, repo, win)
	if err != nil {
		return model.UIFleet{}, err
	}
	out := uicover.Fleet(runs)
	out.Coverage.Truncated = more
	s.uiCache.Put(key, out)
	return out, nil
}

// Interface serves the share of the interface that tests use over time, the views that they use least and the accessibility rules that come back most.
func (s *Handlers) Interface(w http.ResponseWriter, r *http.Request) {
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	list := r.URL.Query().Get("list")
	if !slices.Contains([]string{"", "runs", "views", "rules"}, list) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "list must be runs, views or rules")
		return
	}
	scan, ok := s.e2eScan(w, r, e2eRunsPerRepo)
	if !ok {
		return
	}
	if scan.window.RefClass == "" {
		scan.window.RefClass = model.RefDefault
	}
	if asCSV && (list == "" || list == "runs") {
		s.uiRunsCSV(w, r, scan)
		return
	}
	var parts []model.UIFleet
	for _, repo := range scan.repos {
		one, err := s.uiOf(r.Context(), repo, scan.window)
		if err != nil {
			s.e2eHistoryProblem(w, r, repo, err)
			return
		}
		parts = append(parts, one)
	}
	out := uicover.Together(parts, model.UIFleetNote{Repos: len(scan.repos), RunsPerRepo: e2eRunsPerRepo, StoredHistory: s.ui.Stored()})
	switch {
	case asCSV && list == "views":
		writeCSV(w, "interface-views", uiViewCSV, out.Views)
	case asCSV:
		writeCSV(w, "accessibility-rules", uiRuleCSV, out.Rules)
	default:
		out.Views = out.Views[:min(len(out.Views), uiFleetViews)]
		out.Rules = out.Rules[:min(len(out.Rules), uiFleetRules)]
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

func (s *Handlers) uiRunsCSV(w http.ResponseWriter, r *http.Request, scan e2eScan) {
	var all []model.UIRunSummary
	for _, repo := range scan.repos {
		runs, _, err := s.ui.Runs(r.Context(), repo, scan.window)
		if err != nil {
			s.e2eHistoryProblem(w, r, repo, err)
			return
		}
		for _, run := range runs {
			run.Views, run.Rules = nil, nil
			all = append(all, run)
		}
	}
	slices.SortStableFunc(all, func(a, b model.UIRunSummary) int { return b.At.Compare(a.At) })
	writeCSV(w, "interface-runs", uiRunCSV, all)
}

func newUI(cfg Config, tests uireport.Tests) *uireport.Service {
	return uireport.New(uireport.Config{Source: cfg.Source, Store: cfg.Store, Branches: cfg.Branches, Tests: tests, Log: cfg.Log, Now: cfg.Now})
}
