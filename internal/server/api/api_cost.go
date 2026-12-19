package api

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

type costResponse struct {
	cost.Report
	MicrosPerUnit int                 `json:"micros_per_unit"`
	PricesVersion int                 `json:"prices_version"`
	Coverage      model.StatsCoverage `json:"coverage"`
}

// CostLines prices every started job of the analysed runs with prices.
func CostLines(views []model.RunView, prices cost.Prices) []cost.Line {
	var lines []cost.Line
	for _, v := range views {
		for _, jv := range v.Jobs {
			if jv.Status != model.StatusCompleted {
				continue
			}
			ch := prices.Charge(jv.Job, v.At)
			if ch.Minutes == 0 {
				continue
			}
			lines = append(lines, cost.Line{Repo: v.Run.Repo, Workflow: v.Run.Workflow, Job: model.JobKey(jv.Job), At: v.Run.CreatedAt, Charge: ch})
		}
	}
	return lines
}

// Cost serves the billable minutes and cost of the analysed completed runs of the window, rolled up per repository, workflow and runner class; format=csv exports the roll-ups.
func (s *Handlers) Cost(w http.ResponseWriter, r *http.Request) {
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
	q := r.URL.Query()
	ref, workflow, format := q.Get("ref"), q.Get("workflow"), q.Get("format")
	if ref != "" && !model.ValidRefClass(ref) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return
	}
	if format != "" && format != "json" && format != "csv" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "format must be json or csv")
		return
	}
	actions := []rbac.Action{rbac.ActionReadRuns}
	if format == "csv" {
		actions = append(actions, rbac.ActionExport)
	}
	repos, ok := s.readableRepos(w, r, org, actions...)
	if !ok {
		return
	}
	if s.deps.Prices == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	prices, version, err := s.deps.Prices(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "the price table could not be read")
		return
	}
	refs, truncated := s.statsTargets(repos, since, until, ref, workflow, false)
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	views, failed := s.analysedRuns(actx, refs)
	out := costResponse{
		Report:        cost.BuildReport(CostLines(views, prices)),
		MicrosPerUnit: cost.MicrosPerUnit,
		PricesVersion: version,
		Coverage:      model.StatsCoverage{RunsConsidered: len(refs), RunsAnalysed: len(views), RunsFailed: failed, Truncated: truncated},
	}
	w.Header().Set("Cache-Control", "no-store")
	if format == "csv" {
		writeCostCSV(w, out.Report)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

var costColumns = []string{"dimension", "day", "repo", "workflow", "runner", "jobs", "minutes", "billable_minutes", "cost_usd", "self_hosted_minutes", "self_hosted_cost_usd"}

// UsdOf formats micro-USD as a decimal dollar amount with six places, using integers only.
func UsdOf(micros int64) string {
	sign := ""
	if micros < 0 {
		sign, micros = "-", -micros
	}
	frac := strconv.FormatInt(micros%cost.MicrosPerUnit, 10)
	return sign + strconv.FormatInt(micros/cost.MicrosPerUnit, 10) + "." + strings.Repeat("0", 6-len(frac)) + frac
}

func costRecord(dimension, day string, r cost.Row) []string {
	return []string{
		dimension, day, httpx.CSVCell(r.Repo), httpx.CSVCell(r.Workflow), httpx.CSVCell(r.Runner),
		strconv.Itoa(r.Jobs), strconv.Itoa(r.Minutes), strconv.Itoa(r.BillableMinutes), UsdOf(r.CostMicros),
		strconv.Itoa(r.SelfHostedMinutes), UsdOf(r.SelfHostedCostMicros),
	}
}

func writeCostCSV(w http.ResponseWriter, rep cost.Report) {
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="ci-cost.csv"`)
	cw := csv.NewWriter(w)
	defer cw.Flush()
	_ = cw.Write(costColumns)
	_ = cw.Write(costRecord("total", "", rep.Totals))
	for _, r := range rep.Repositories {
		_ = cw.Write(costRecord("repository", "", r))
	}
	for _, r := range rep.Workflows {
		_ = cw.Write(costRecord("workflow", "", r))
	}
	for _, r := range rep.Runners {
		_ = cw.Write(costRecord("runner", "", r))
	}
	for _, p := range rep.Trend {
		_ = cw.Write(costRecord("day", p.Day, p.Row))
	}
}
