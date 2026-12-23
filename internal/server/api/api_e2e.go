package api

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2ereport"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/e2e"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	e2eWait         = 20 * time.Second
	e2eRetryAfter   = 5
	e2eMediaRate    = 10
	e2eMediaBurst   = 120
	e2eRunsPerRepo  = 200
	e2eRangeRuns    = 5000
	e2eHistoryRuns  = 1000
	e2eReadLimit    = 30 * time.Second
	e2eHistoryLimit = 200
	e2ePage         = 50
	e2eMaxPage      = 200
	e2eMaxProjects  = 50
	e2eMediaCSP     = "default-src 'none'; sandbox"
)

func (s *Handlers) e2eProblem(w http.ResponseWriter, r *http.Request, run model.Run, err error) {
	if errors.Is(err, e2e.ErrReading) {
		httpx.DiagProblem(w, r, http.StatusServiceUnavailable, "not_ready", "Still reading", "the reports of this run are still being read from its artifacts", e2eRetryAfter)
		return
	}
	s.log.WarnContext(r.Context(), "test results failed", "repo", run.Repo, "run", run.ID, "err", err.Error())
	httpx.UpstreamProblem(s.now, w, r, err, "test results unavailable")
}

// RunE2E serves the tests of one run attempt; the text of errors stays out without the export permission.
func (s *Handlers) RunE2E(w http.ResponseWriter, r *http.Request) {
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	rep, err := s.e2e.LiveReport(ctx, v.Run, s.liveTests(v.Run.RunRef))
	if err != nil {
		s.e2eProblem(w, r, v.Run, err)
		return
	}
	rep.CanReadDetail, rep.Jira = s.CanDo(r, v.Run.Repo, rbac.ActionReadRuns, rbac.ActionExport), s.actions().JiraFor(v.Run.Repo)
	if !rep.CanReadDetail {
		for i := range rep.Runs {
			for j := range rep.Runs[i].FailureGroups {
				rep.Runs[i].FailureGroups[j].Message, rep.Runs[i].FailureGroups[j].Others = "", nil
			}
		}
	}
	if asCSV {
		writeCSV(w, "e2e-run-"+csvID(v.Run.ID), e2eRunTestCSV(v.Run.RunRef), e2eRunTests(rep))
		return
	}
	if r.URL.Query().Get("tests") != "all" {
		e2estats.Shorten(rep.Runs, e2eRunRows)
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func validE2EID(id string) bool {
	return len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

// RunE2ETest serves one test with its attempts, errors, steps and media metadata.
func (s *Handlers) RunE2ETest(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("test")
	if !validE2EID(id) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "test must be a test id")
		return
	}
	v, ok := s.view(w, r, rbac.ActionReadRuns, rbac.ActionExport)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	d, found, err := s.e2e.Test(ctx, v.Run, id)
	switch {
	case err != nil:
		s.e2eProblem(w, r, v.Run, err)
	case !found:
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	default:
		httpx.WriteJSON(w, http.StatusOK, d)
	}
}

// RunE2ECauses serves why the tests of one run attempt failed, each cause with the text of one failure.
func (s *Handlers) RunE2ECauses(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, rbac.ActionReadRuns, rbac.ActionExport)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	c, err := s.e2e.Causes(ctx, v.Run)
	if err != nil {
		s.e2eProblem(w, r, v.Run, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

func (s *Handlers) causes(ctx context.Context, run model.Run) model.E2ECauses {
	ctx, cancel := context.WithTimeout(ctx, e2eWait)
	defer cancel()
	c, err := s.e2e.Causes(ctx, run)
	if err != nil {
		s.log.WarnContext(ctx, "test results are not in the prompt", "repo", run.Repo, "run", run.ID, "err", err.Error())
	}
	return c
}

// RunE2ETimeline serves the lanes of one run attempt.
func (s *Handlers) RunE2ETimeline(w http.ResponseWriter, r *http.Request) {
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	t, err := s.e2e.Timeline(ctx, v.Run)
	if err != nil {
		s.e2eProblem(w, r, v.Run, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, t)
}

// RunE2EMedia serves the bytes of one media item: inline only for the image and video types its bytes prove, a download otherwise.
func (s *Handlers) RunE2EMedia(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("media")
	if !validE2EID(id) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "media must be a media id")
		return
	}
	v, ok := s.view(w, r, rbac.ActionReadRuns, rbac.ActionExport)
	if !ok {
		return
	}
	actor := s.G.RequestActor(r)
	if !s.media.Allow(actor) {
		httpx.DiagProblem(w, r, http.StatusTooManyRequests, "rate_limited", "Too many media requests", "wait a moment before opening more media", 1)
		return
	}
	m, err := s.e2e.Media(r.Context(), v.Run, id)
	if err != nil {
		s.mediaProblem(w, r, v.Run, err)
		return
	}
	defer func() { _ = m.File.Close() }()
	h := w.Header()
	h.Set("Content-Type", m.ContentType)
	h.Set("Content-Security-Policy", e2eMediaCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "private, max-age=300")
	h.Set("ETag", `"`+id+`"`)
	if !m.Inline {
		name := "attachment.bin"
		switch m.Kind {
		case model.E2EMediaTrace:
			name = "trace.zip"
		case model.E2EMediaReplay:
			name = "recording.replay.ndjson"
		}
		h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
		s.G.Audit(r.Context(), actor, "e2e.download", v.Run.Repo, "run="+strconv.FormatInt(v.Run.ID, 10)+" kind="+m.Kind)
	}
	http.ServeContent(w, r, "", time.Time{}, m.File)
}

func (s *Handlers) mediaProblem(w http.ResponseWriter, r *http.Request, run model.Run, err error) {
	var api *github.APIError
	gone := errors.As(err, &api) && api.Status == http.StatusGone
	switch {
	case errors.Is(err, e2e.ErrNoMedia):
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	case errors.Is(err, e2e.ErrMediaDisabled):
		httpx.DiagProblem(w, r, http.StatusNotFound, "disabled", "Media is turned off", "tests.media is off on this server", 0)
	case errors.Is(err, e2e.ErrMediaExpired), gone:
		httpx.DiagProblem(w, r, http.StatusGone, "expired", "Media expired", "the artifact that held this media is gone", 0)
	case errors.Is(err, e2e.ErrMediaTooLarge):
		httpx.DiagProblem(w, r, http.StatusRequestEntityTooLarge, "too_large", "Media too large", "the media is over the size this server opens", 0)
	default:
		s.e2eProblem(w, r, run, err)
	}
}

type e2eScan struct {
	repos    []string
	window   model.E2EWindow
	page     int
	cursor   string
	coverage func(runs []model.E2ERunSummary, more bool) model.E2ECoverage
}

func (s *Handlers) e2eScan(w http.ResponseWriter, r *http.Request, perRepo int) (e2eScan, bool) {
	if !s.requireLinked(w, r) {
		return e2eScan{}, false
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return e2eScan{}, false
	}
	org, ok := orgParam(w, r)
	if !ok {
		return e2eScan{}, false
	}
	q := r.URL.Query()
	ref := q.Get("ref")
	if ref != "" && !model.ValidRefClass(ref) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return e2eScan{}, false
	}
	win := model.E2EWindow{
		Since: since.Truncate(time.Minute), Until: until.Truncate(time.Minute), Workflow: q.Get("workflow"), RefClass: ref, Branch: q.Get("branch"),
		Actor: q.Get("actor"), OS: q.Get("os"), Framework: q.Get("framework"), Project: q.Get("project"), Tag: q.Get("tag"),
	}
	if win.OS != "" && model.OSFamily(win.OS) != win.OS {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "os must be linux, windows or macos")
		return e2eScan{}, false
	}
	if win.Project+win.Tag != "" {
		perRepo = min(perRepo, e2eRunsPerRepo)
	}
	win.Runs = perRepo
	page, ok := httpx.IntParam(r, "limit", e2ePage, 1, e2eMaxPage)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit")
		return e2eScan{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(q.Get("cursor"))
	if err != nil || len(raw) > 512 {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid cursor")
		return e2eScan{}, false
	}
	repos, ok := s.readableRepos(w, r, org, rbac.ActionReadRuns)
	if !ok {
		return e2eScan{}, false
	}
	out := e2eScan{repos: repos, page: page, cursor: string(raw), window: win}
	out.coverage = func(runs []model.E2ERunSummary, more bool) model.E2ECoverage {
		return e2estats.Cover(len(repos), runs, more, perRepo, s.e2e.Stored())
	}
	return out, true
}

type e2eOfRepo struct {
	runs   []model.E2ERunSummary
	specs  []model.E2ESpecStat
	tests  []model.E2ETestStat
	errors []model.E2EErrorStat
	more   bool
}

type e2eRead string

const (
	e2eReadRuns   e2eRead = "runs"
	e2eReadRanks  e2eRead = "ranks"
	e2eReadErrors e2eRead = "errors"
)

func (s *Handlers) e2eOf(ctx context.Context, repo string, win model.E2EWindow, read e2eRead) (e2eOfRepo, error) {
	key := strings.Join([]string{
		strings.ToLower(repo), strconv.FormatInt(win.Since.Unix(), 10), strconv.FormatInt(win.Until.Unix(), 10), win.Workflow, win.RefClass, win.Branch, win.Actor, win.OS,
		win.Framework, win.Project, win.Tag, string(read), s.extensions().Digest(),
	}, "\x00")
	if got, ok := s.e2eCache.Get(key); ok {
		return got, nil
	}
	return s.e2eReads.Do(ctx, key, func() (e2eOfRepo, error) {
		if got, ok := s.e2eCache.Get(key); ok {
			return got, nil
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e2eReadLimit)
		defer cancel()
		got, err := s.readE2E(ctx, repo, win, read)
		if err == nil {
			s.e2eCache.Put(key, got)
		}
		return got, err
	})
}

func (s *Handlers) readE2E(ctx context.Context, repo string, win model.E2EWindow, read e2eRead) (e2eOfRepo, error) {
	var out e2eOfRepo
	var err error
	if read == e2eReadErrors {
		out.runs, out.errors, out.more, err = s.e2eErrors(ctx, repo, win)
	} else {
		out.runs, out.more, err = s.e2e.Runs(ctx, repo, win)
	}
	if err != nil {
		return e2eOfRepo{}, err
	}
	if part := win.Project+win.Tag != ""; (read == e2eReadRanks || part && read == e2eReadRuns) && len(out.runs) > 0 {
		facts, more, err := s.e2e.Facts(ctx, repo, win)
		if err != nil {
			return e2eOfRepo{}, err
		}
		if more {
			out.more, out.runs = true, e2estats.Read(out.runs, facts)
		}
		if part {
			out.runs = e2estats.Narrow(out.runs, facts)
		}
		if read == e2eReadRanks {
			out.specs, out.tests = e2estats.Specs(repo, facts), e2estats.Tests(repo, facts, model.Quarantine{})
		}
	}
	return out, nil
}

func (s *Handlers) e2eAll(w http.ResponseWriter, r *http.Request, scan e2eScan, read e2eRead) (e2eOfRepo, bool) {
	var all e2eOfRepo
	for _, repo := range scan.repos {
		one, err := s.e2eOf(r.Context(), repo, scan.window, read)
		if err != nil {
			s.e2eHistoryProblem(w, r, repo, err)
			return e2eOfRepo{}, false
		}
		all.runs = append(all.runs, one.runs...)
		all.specs = append(all.specs, one.specs...)
		all.tests = append(all.tests, one.tests...)
		all.errors = append(all.errors, one.errors...)
		all.more = all.more || one.more
	}
	return all, true
}

func encodeCursor(v string) string { return base64.RawURLEncoding.EncodeToString([]byte(v)) }

func compareE2ERuns(a, b model.E2ERunSummary) int {
	return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.Repo, b.Repo), cmp.Compare(b.RunID, a.RunID), cmp.Compare(b.RunAttempt, a.RunAttempt), cmp.Compare(a.Framework, b.Framework))
}

func runCursor(r model.E2ERunSummary) string {
	return strings.Join([]string{strconv.FormatInt(r.At.UnixNano(), 10), r.Repo, strconv.FormatInt(r.RunID, 10), strconv.Itoa(r.RunAttempt), r.Framework}, "|")
}

func parseRunCursor(raw string) (model.E2ERunSummary, bool) {
	p := strings.Split(raw, "|")
	if len(p) != 5 {
		return model.E2ERunSummary{}, false
	}
	at, err1 := strconv.ParseInt(p[0], 10, 64)
	id, err2 := strconv.ParseInt(p[2], 10, 64)
	attempt, err3 := strconv.Atoi(p[3])
	return model.E2ERunSummary{At: time.Unix(0, at), Repo: p[1], RunID: id, RunAttempt: attempt, Framework: p[4]}, errors.Join(err1, err2, err3) == nil
}

func (s *Handlers) e2eFacets(w http.ResponseWriter, r *http.Request, scan e2eScan) (model.E2EFacets, bool) {
	scan.window = model.E2EWindow{Since: scan.window.Since, Until: scan.window.Until, Runs: e2eRangeRuns}
	all, ok := s.e2eAll(w, r, scan, e2eReadRuns)
	return e2estats.Facets(all.runs), ok
}

func e2eStep(w http.ResponseWriter, r *http.Request) (time.Duration, bool) {
	switch r.URL.Query().Get("step") {
	case "", "day":
		return e2estats.Daily, true
	case "hour":
		return e2estats.Hourly, true
	}
	httpx.WriteProblem(w, r, http.StatusBadRequest, "step must be day or hour")
	return 0, false
}

// E2E serves the stored runs with tests, their totals, the trend and what they can be filtered by.
func (s *Handlers) E2E(w http.ResponseWriter, r *http.Request) {
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	step, ok := e2eStep(w, r)
	if !ok {
		return
	}
	scan, ok := s.e2eScan(w, r, e2eRangeRuns)
	if !ok {
		return
	}
	var after model.E2ERunSummary
	if scan.cursor != "" {
		if after, ok = parseRunCursor(scan.cursor); !ok {
			httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid cursor")
			return
		}
	}
	all, ok := s.e2eAll(w, r, scan, e2eReadRuns)
	if !ok {
		return
	}
	slices.SortFunc(all.runs, compareE2ERuns)
	if asCSV {
		writeCSV(w, "e2e-runs", e2eRunCSV, all.runs)
		return
	}
	rep := e2estats.Fleet(all.runs, step)
	rep.Coverage = scan.coverage(all.runs, all.more)
	if rep.Facets, ok = s.e2eFacets(w, r, scan); !ok {
		return
	}
	if scan.cursor != "" {
		i, _ := slices.BinarySearchFunc(rep.Runs, after, func(row, target model.E2ERunSummary) int {
			if compareE2ERuns(row, target) <= 0 {
				return -1
			}
			return 1
		})
		rep.Runs = rep.Runs[i:]
	}
	if len(rep.Runs) > scan.page {
		rep.Runs = rep.Runs[:scan.page]
		rep.Next = encodeCursor(runCursor(rep.Runs[scan.page-1]))
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func pageOf[T any](list []T, scan e2eScan) (page []T, next string, ok bool) {
	from := 0
	if scan.cursor != "" {
		var err error
		if from, err = strconv.Atoi(scan.cursor); err != nil || from < 0 {
			return nil, "", false
		}
	}
	from = min(from, len(list))
	to := min(from+scan.page, len(list))
	if to < len(list) {
		next = encodeCursor(strconv.Itoa(to))
	}
	return append([]T{}, list[from:to]...), next, true
}

func e2eSort(w http.ResponseWriter, r *http.Request, def string) (string, bool) {
	sort := cmp.Or(r.URL.Query().Get("sort"), def)
	if e2estats.ValidSort(sort) || sort == def {
		return sort, true
	}
	orders := "slowest, failing or flaky"
	if !e2estats.ValidSort(def) {
		orders = def + ", " + orders
	}
	httpx.WriteProblem(w, r, http.StatusBadRequest, "sort must be "+orders)
	return "", false
}

// E2ESpecs serves the spec files ranked over the window.
func (s *Handlers) E2ESpecs(w http.ResponseWriter, r *http.Request) {
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	sort, ok := e2eSort(w, r, e2estats.SortSlowest)
	if !ok {
		return
	}
	scan, ok := s.e2eScan(w, r, e2eRunsPerRepo)
	if !ok {
		return
	}
	all, ok := s.e2eAll(w, r, scan, e2eReadRanks)
	if !ok {
		return
	}
	e2estats.SortSpecs(all.specs, sort)
	if asCSV {
		writeCSV(w, "e2e-specs", e2eSpecCSV, all.specs)
		return
	}
	page, next, ok := pageOf(all.specs, scan)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid cursor")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, model.E2ESpecs{Specs: page, Total: len(all.specs), Coverage: scan.coverage(all.runs, all.more), Next: next})
}

func e2eNamed(t model.E2ETestStat, q string) bool {
	return q == "" || strings.Contains(strings.ToLower(t.Spec+" "+strings.Join(t.TitlePath, " ")), q)
}

// E2ETests serves the tests over the window, optionally of one spec file, with a text in their name or of one band; a ranking holds only the tests that have what orders it: a failure, a flaky sign or a duration.
func (s *Handlers) E2ETests(w http.ResponseWriter, r *http.Request) {
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	sort, ok := e2eSort(w, r, e2estats.SortAll)
	if !ok {
		return
	}
	scan, ok := s.e2eScan(w, r, e2eRunsPerRepo)
	if !ok {
		return
	}
	all, ok := s.e2eAll(w, r, scan, e2eReadRanks)
	if !ok {
		return
	}
	q := r.URL.Query()
	spec, text, band := q.Get("spec"), strings.ToLower(q.Get("q")), q.Get("severity")
	if band != "" && !e2estats.ValidSeverity(band) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "severity must be often, sometimes or rarely")
		return
	}
	tests := slices.DeleteFunc(all.tests, func(t model.E2ETestStat) bool {
		return spec != "" && t.Spec != spec || !e2estats.Ranks(t, sort) || !e2eNamed(t, text)
	})
	var bands *model.E2ESeverity
	if sort == e2estats.SortFlaky {
		bands = e2estats.Severity(tests)
	}
	if band != "" {
		tests = slices.DeleteFunc(tests, func(t model.E2ETestStat) bool { return t.Severity != band })
	}
	s.markE2EQuarantined(r.Context(), scan.repos, tests)
	var failing *model.E2EFailing
	if sort == e2estats.SortFailing {
		failing = e2estats.Failing(tests)
	}
	e2estats.SortTests(tests, sort)
	if asCSV {
		writeCSV(w, e2eTestCSVName[sort], e2eTestCSV, tests)
		return
	}
	page, next, ok := pageOf(tests, scan)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid cursor")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, model.E2ETests{Tests: page, Total: len(tests), Sort: sort, Severity: bands, Failing: failing, Coverage: scan.coverage(all.runs, all.more), Next: next})
}

func (s *Handlers) markE2EQuarantined(ctx context.Context, repos []string, tests []model.E2ETestStat) {
	aside := s.quarantines(ctx, repos)
	for i, t := range tests {
		e := aside[strings.ToLower(t.Repo)].Of(t.Spec, t.TitlePath)
		tests[i].Quarantine, tests[i].Quarantined = e, e.Holds()
	}
}

// E2EHistory serves the past results of one test and the same test under every project.
func (s *Handlers) E2EHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, id := q.Get("repo"), q.Get("test")
	if !validE2EID(id) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "test must be a test id")
		return
	}
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	if !s.Authorize(w, r, repo, rbac.ActionReadRuns) {
		return
	}
	limit := e2eHistoryLimit
	if asCSV {
		limit = e2eHistoryRuns
	}
	h, found, err := s.e2eHistory(r.Context(), repo, id, limit)
	switch {
	case err != nil:
		s.e2eHistoryProblem(w, r, repo, err)
	case !found:
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
	default:
		s.markE2EQuarantined(r.Context(), []string{repo}, h.Projects)
		if i := slices.IndexFunc(h.Projects, func(t model.E2ETestStat) bool { return t.ID == id }); i >= 0 {
			h.Test = h.Projects[i]
		}
		if asCSV {
			writeCSV(w, "e2e-history", e2eHistoryCSV(h.Test), h.Results)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, h)
	}
}

func (s *Handlers) e2eHistory(ctx context.Context, repo, id string, limit int) (model.E2EHistory, bool, error) {
	facts, more, err := s.e2e.Facts(ctx, repo, model.E2EWindow{Tests: []string{id}, Runs: e2eHistoryRuns})
	if err != nil || len(facts) == 0 {
		return model.E2EHistory{}, false, err
	}
	runs, _, err := s.e2e.Runs(ctx, repo, model.E2EWindow{Runs: e2eRunsPerRepo})
	if err != nil {
		return model.E2EHistory{}, false, err
	}
	ids, last := []string{id}, facts[0]
	for _, run := range runs {
		for _, project := range run.Projects {
			sibling := e2ereport.TestID(last.Framework, project, last.Test.Spec, last.Test.TitlePath)
			if run.Framework == last.Framework && !slices.Contains(ids, sibling) && len(ids) < e2eMaxProjects {
				ids = append(ids, sibling)
			}
		}
	}
	if len(ids) > 1 {
		if facts, more, err = s.e2e.Facts(ctx, repo, model.E2EWindow{Tests: ids, Runs: e2eHistoryRuns}); err != nil {
			return model.E2EHistory{}, false, err
		}
	}
	h, found := e2estats.History(repo, id, facts, limit)
	h.Truncated = h.Truncated || more
	return h, found, nil
}
