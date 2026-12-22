package api

import (
	"net/http"
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

var e2eSuiteCSV = []csvColumn[model.E2ESuiteStat]{
	{"repo", func(s model.E2ESuiteStat) string { return s.Repo }},
	{"framework", func(s model.E2ESuiteStat) string { return s.Framework }},
	{"runs", func(s model.E2ESuiteStat) string { return strconv.Itoa(s.Runs) }},
	{"failed", func(s model.E2ESuiteStat) string { return strconv.Itoa(s.Failed) }},
	{"flaky", func(s model.E2ESuiteStat) string { return csvKnown(s.Flaky) }},
	{"failure_rate", func(s model.E2ESuiteStat) string { return csvKnown(&s.FailureRate) }},
	{"flaky_rate", func(s model.E2ESuiteStat) string { return csvKnown(s.FlakyRate) }},
	{"p50_ms", func(s model.E2ESuiteStat) string { return csvKnown(s.P50MS) }},
	{"p95_ms", func(s model.E2ESuiteStat) string { return csvKnown(s.P95MS) }},
	{"tests", func(s model.E2ESuiteStat) string { return csvKnown(s.Tests) }},
	{"last_outcome", func(s model.E2ESuiteStat) string { return string(s.LastOutcome) }},
	{"last_at", func(s model.E2ESuiteStat) string { return csvTime(s.LastAt) }},
}

// E2ESuites serves the stacks of each repository ranked over the window.
func (s *Handlers) E2ESuites(w http.ResponseWriter, r *http.Request) {
	asCSV, ok := csvFormat(w, r)
	if !ok {
		return
	}
	sort, ok := e2eSort(w, r, e2estats.SortFailing)
	if !ok {
		return
	}
	scan, ok := s.e2eScan(w, r, e2eRangeRuns)
	if !ok {
		return
	}
	all, ok := s.e2eAll(w, r, scan, e2eReadRuns)
	if !ok {
		return
	}
	suites := e2estats.Suites(all.runs)
	e2estats.SortSuites(suites, sort)
	if asCSV {
		writeCSV(w, "e2e-suites", e2eSuiteCSV, suites)
		return
	}
	page, next, ok := pageOf(suites, scan)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid cursor")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, model.E2ESuites{Suites: page, Total: len(suites), Coverage: scan.coverage(all.runs, all.more), Next: next})
}
