package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func validE2EErrorID(id string) bool {
	return len(id) == 16 && strings.Trim(id, "0123456789abcdef") == ""
}

func summariesOf(list []model.E2ERunFailures) []model.E2ERunSummary {
	out := make([]model.E2ERunSummary, len(list))
	for i, f := range list {
		out[i] = f.Run
	}
	return out
}

func (s *Handlers) e2eErrors(ctx context.Context, repo string, win model.E2EWindow) ([]model.E2ERunSummary, []model.E2EErrorStat, bool, error) {
	list, more, err := s.e2e.Failures(ctx, repo, win)
	return summariesOf(list), e2estats.Errors(repo, e2estats.NarrowFailures(list, win)), more, err
}

func (s *Handlers) hideE2EErrorText(r *http.Request, repos []string, list []model.E2EErrorStat) (readable bool) {
	may := make(map[string]bool, len(repos))
	readable = true
	for _, repo := range repos {
		may[repo] = s.CanDo(r, repo, rbac.ActionReadRuns, rbac.ActionExport)
		readable = readable && may[repo]
	}
	for i := range list {
		if !may[list[i].Repo] {
			list[i].Message = ""
		}
	}
	return readable
}

// E2EErrors serves the causes of the failures of the window, most frequent first; their text needs the export permission on the repository.
func (s *Handlers) E2EErrors(w http.ResponseWriter, r *http.Request) {
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	scan, ok := s.e2eScan(w, r, e2eRangeRuns)
	if !ok {
		return
	}
	all, ok := s.e2eAll(w, r, scan, e2eReadErrors)
	if !ok {
		return
	}
	e2estats.SortErrors(all.errors)
	out := model.E2EErrors{Total: len(all.errors), CanReadText: s.hideE2EErrorText(r, scan.repos, all.errors), Coverage: scan.coverage(all.runs, all.more)}
	if asCSV {
		writeCSV(w, "e2e-errors", e2eErrorCSV, all.errors)
		return
	}
	for _, e := range all.errors {
		out.Failures += e.Count
	}
	if out.Errors, out.Next, ok = pageOf(all.errors, scan); !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid cursor")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// E2EErrorTests serves the tests one error hit in the window, the one it hit in most runs first.
func (s *Handlers) E2EErrorTests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, id := q.Get("repo"), q.Get("error")
	if repo == "" || !validE2EErrorID(id) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "repo and error are required, and error must be the id of an error")
		return
	}
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	scan, ok := s.e2eScan(w, r, e2eRangeRuns)
	if !ok {
		return
	}
	list, more, err := s.e2e.Failures(r.Context(), repo, scan.window)
	if err != nil {
		s.e2eHistoryProblem(w, r, repo, err)
		return
	}
	runs := summariesOf(list)
	list = e2estats.NarrowFailures(list, scan.window)
	tests := e2estats.ErrorTests(list, id)
	if asCSV {
		writeCSV(w, "e2e-error-tests", e2eErrorTestCSV(repo, id), tests)
		return
	}
	out := model.E2EErrorTests{Total: len(tests), Coverage: scan.coverage(runs, more)}
	stats := e2estats.Errors(repo, list)
	if i := slices.IndexFunc(stats, func(e model.E2EErrorStat) bool { return e.ID == id }); i >= 0 {
		s.hideE2EErrorText(r, scan.repos, stats[i:i+1])
		out.Error = &stats[i]
	}
	if out.Tests, out.Next, ok = pageOf(tests, scan); !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid cursor")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) e2eHistoryProblem(w http.ResponseWriter, r *http.Request, repo string, err error) {
	s.log.WarnContext(r.Context(), "browser test history failed", "repo", repo, "err", err.Error())
	httpx.WriteProblem(w, r, http.StatusInternalServerError, "the stored results could not be read")
}
