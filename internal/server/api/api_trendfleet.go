package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/trend"
)

// FleetTrends serves duration, success and results over time by repository and workflow against the period before, and the runs since which a workflow is slower or faster;
// format=csv exports the figures, and with table=changes the changes.
func (s *Handlers) FleetTrends(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, true)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	previous := ask.since.Add(-ask.until.Sub(ask.since))
	p := s.past(ctx, ask.repos, previous)
	listed := s.finished(p, ask.filter, previous, ask.until)
	runs := make([]trend.Run, len(listed))
	for i, l := range listed {
		runs[i] = trend.Run{RunRef: l.RunRef, Workflow: l.Workflow, Event: l.Event, Ref: l.class, Number: l.Number, SHA: l.SHA, At: l.CreatedAt, DurationS: l.seconds, Conclusion: l.Conclusion}
	}
	rep := trend.Build(trend.Input{Runs: runs, Since: ask.since, Until: ask.until, Reach: p.reach(), Config: s.modelConfig()})
	rep.Reads = p.state
	switch {
	case ask.csv && r.URL.Query().Get("table") == "changes":
		writeCSV(w, "ci-changes", trendChangeCSV, rep.Changes)
	case ask.csv:
		writeCSV(w, "ci-trends", trendCSV, trendRows(rep))
	default:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, rep)
	}
}

type trendRow struct {
	dimension string
	at        time.Time
	trend.Group
}

func trendRows(rep trend.Report) []trendRow {
	rows := []trendRow{{dimension: "total", Group: rep.Totals}}
	for _, g := range rep.Repositories {
		rows = append(rows, trendRow{dimension: "repository", Group: g})
	}
	for _, g := range rep.Workflows {
		rows = append(rows, trendRow{dimension: "workflow", Group: g})
	}
	for _, b := range rep.Buckets {
		rows = append(rows, trendRow{dimension: "bucket", at: b.At, Group: trend.Group{Now: b.Figures}})
	}
	return rows
}

func beforeOf(r trendRow, f func(trend.Figures) string) string {
	if r.Before == nil {
		return ""
	}
	return f(*r.Before)
}

var trendCSV = []csvColumn[trendRow]{
	{"dimension", func(r trendRow) string { return r.dimension }},
	{"at", func(r trendRow) string { return csvTime(r.at) }},
	{"repo", func(r trendRow) string { return r.Repo }},
	{"workflow", func(r trendRow) string { return r.Workflow }},
	{"runs", func(r trendRow) string { return strconv.Itoa(r.Now.Runs) }},
	{"success", func(r trendRow) string { return strconv.Itoa(r.Now.Success) }},
	{"failure", func(r trendRow) string { return strconv.Itoa(r.Now.Failure) }},
	{"cancelled", func(r trendRow) string { return strconv.Itoa(r.Now.Cancelled) }},
	{"success_pct", func(r trendRow) string { return csvKnown(r.Now.SuccessPct) }},
	{"p50_s", func(r trendRow) string { return csvKnown(r.Now.P50S) }},
	{"p95_s", func(r trendRow) string { return csvKnown(r.Now.P95S) }},
	{"before_runs", func(r trendRow) string {
		return beforeOf(r, func(f trend.Figures) string { return strconv.Itoa(f.Runs) })
	}},
	{"before_success_pct", func(r trendRow) string {
		return beforeOf(r, func(f trend.Figures) string { return csvKnown(f.SuccessPct) })
	}},
	{"before_p50_s", func(r trendRow) string { return beforeOf(r, func(f trend.Figures) string { return csvKnown(f.P50S) }) }},
	{"before_p95_s", func(r trendRow) string { return beforeOf(r, func(f trend.Figures) string { return csvKnown(f.P95S) }) }},
	{"delta_s", func(r trendRow) string { return csvKnown(r.DeltaS) }},
	{"delta_pct", func(r trendRow) string { return csvKnown(r.DeltaPct) }},
}

var trendChangeCSV = []csvColumn[trend.Change]{
	{"at", func(c trend.Change) string { return csvTime(c.At) }},
	{"repo", func(c trend.Change) string { return c.Repo }},
	{"workflow", func(c trend.Change) string { return c.Workflow }},
	{"event", func(c trend.Change) string { return c.Event }},
	{"ref_class", func(c trend.Change) string { return c.Ref }},
	{"first_run_id", func(c trend.Change) string { return csvID(c.First.ID) }},
	{"first_run_number", func(c trend.Change) string { return csvNumber(c.Number) }},
	{"sha", func(c trend.Change) string { return c.SHA }},
	{"before_s", func(c trend.Change) string { return csvSeconds(c.BeforeS) }},
	{"after_s", func(c trend.Change) string { return csvSeconds(c.AfterS) }},
	{"delta_pct", func(c trend.Change) string { return csvKnown(&c.DeltaPct) }},
	{"runs_before", func(c trend.Change) string { return strconv.Itoa(c.RunsBefore) }},
	{"runs_after", func(c trend.Change) string { return strconv.Itoa(c.RunsAfter) }},
	{"standing", func(c trend.Change) string { return strconv.FormatBool(c.Standing) }},
}
