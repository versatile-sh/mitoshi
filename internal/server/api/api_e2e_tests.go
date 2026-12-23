package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	e2eRunRows    = 5000
	e2eRunPage    = 200
	e2eMaxRunPage = 1000
)

func e2eRunPrefix(repo string) string { return strings.ToLower(repo) + "#" }

func (s *Handlers) forgetE2ERuns(repo string) {
	s.e2eRuns.DropWhere(func(key string) bool { return strings.HasPrefix(key, e2eRunPrefix(repo)) })
}

func sizeOfRunE2E(rep model.E2ERunReport) int {
	n := sizeKeptRow
	for i := range rep.Runs {
		for j := range rep.Runs[i].Tests {
			t := &rep.Runs[i].Tests[j]
			n += sizeKeptRow + textBytes(t.Spec, t.Project) + textBytes(t.TitlePath...) + textBytes(t.Tags...)
		}
	}
	return n
}

func (s *Handlers) wholeE2E(ctx context.Context, run model.Run) (model.E2ERunReport, error) {
	key := e2eRunPrefix(run.Repo) + strconv.FormatInt(run.ID, 10) + "#" + strconv.Itoa(run.Attempt) + "#" + s.extensions().Digest()
	if rep, ok := s.e2eRuns.Get(key); ok {
		return rep, nil
	}
	rep, err := s.e2e.Report(ctx, run)
	if err != nil {
		return model.E2ERunReport{}, err
	}
	if run.Status == model.StatusCompleted {
		for i := range rep.Runs {
			rep.Runs[i].Specs, rep.Runs[i].FailureGroups = nil, nil
		}
		if !ahead.Is(ctx) {
			s.e2eRuns.Put(key, rep)
		}
	}
	return rep, nil
}

func filled(values []string) []string {
	return slices.DeleteFunc(values, func(v string) bool { return v == "" })
}

// RunE2ETests serves the tests of one run attempt a page at a time, picked on the server: a run can have more than its report lists.
func (s *Handlers) RunE2ETests(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pick := e2estats.RunFilter{
		Framework: q.Get("framework"), Outcome: filled(q["outcome"]), Project: filled(q["project"]), Spec: filled(q["spec"]), Tag: filled(q["tag"]),
		Text: q.Get("q"), Sort: cmp.Or(q.Get("sort"), e2estats.SortReport),
	}
	outcomes := []string{string(model.E2EPassed), string(model.E2EFailed), string(model.E2EFlaky), string(model.E2ESkipped), string(model.E2ENotRun)}
	unknown := slices.ContainsFunc(pick.Outcome, func(o string) bool { return !slices.Contains(outcomes, o) })
	if unknown || !slices.Contains([]string{e2estats.SortReport, e2estats.SortWorst, e2estats.SortSlowest}, pick.Sort) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "outcome must be passed, failed, flaky, skipped or not_run, and sort report, worst or slowest")
		return
	}
	page, ok := httpx.IntParam(r, "limit", e2eRunPage, 1, e2eMaxRunPage)
	from, okFrom := httpx.IntParam(r, "from", 0, 0, 1<<30)
	if !ok || !okFrom {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid limit or from")
		return
	}
	v, ok := s.view(w, r, rbac.ActionReadRuns)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), e2eWait)
	defer cancel()
	rep, err := s.wholeE2E(ctx, v.Run)
	if err != nil {
		s.e2eProblem(w, r, v.Run, err)
		return
	}
	list := e2estats.Pick(rep.Runs, pick)
	from = min(from, len(list))
	httpx.WriteJSON(w, http.StatusOK, model.E2ERunTests{Tests: list[from:min(from+page, len(list))], Total: len(list), From: from})
}
