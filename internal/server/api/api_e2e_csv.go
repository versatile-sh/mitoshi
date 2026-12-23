package api

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type csvColumn[T any] struct {
	name string
	cell func(T) string
}

func csvFormat(w http.ResponseWriter, r *http.Request) (asCSV, ok bool) {
	switch r.URL.Query().Get("format") {
	case "", "json":
		return false, true
	case "csv":
		return true, true
	}
	httpx.WriteProblem(w, r, http.StatusBadRequest, "format must be json or csv")
	return false, false
}

func writeCSV[T any](w http.ResponseWriter, name string, columns []csvColumn[T], rows []T) {
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	h.Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	defer cw.Flush()
	line := make([]string, len(columns))
	for i, c := range columns {
		line[i] = c.name
	}
	_ = cw.Write(line)
	for _, row := range rows {
		for i, c := range columns {
			line[i] = httpx.CSVCell(c.cell(row))
		}
		_ = cw.Write(line)
	}
}

func csvKnown[T int | int64 | float64](v *T) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(*v)
}

func csvID(v int64) string { return strconv.FormatInt(v, 10) }

func csvNumber(v int) string {
	if v == 0 {
		return ""
	}
	return strconv.Itoa(v)
}

func csvSame[T any](name, value string) csvColumn[T] {
	return csvColumn[T]{name, func(T) string { return value }}
}

func csvTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func csvUntil(q *model.QuarantineEntry) string {
	if q == nil || q.Until == nil {
		return ""
	}
	return csvTime(*q.Until)
}

func csvList(v []string) string { return strings.Join(v, ", ") }

func csvTitle(path []string) string { return strings.Join(path, " > ") }

func csvShards(s *model.E2EShards) (total, missing string) {
	if s == nil {
		return "", ""
	}
	var lost []string
	for _, n := range s.Missing {
		lost = append(lost, strconv.Itoa(n))
	}
	return strconv.Itoa(s.Total), csvList(lost)
}

var e2eRunCSV = []csvColumn[model.E2ERunSummary]{
	{"repo", func(r model.E2ERunSummary) string { return r.Repo }},
	{"run_id", func(r model.E2ERunSummary) string { return csvID(r.RunID) }},
	{"run_attempt", func(r model.E2ERunSummary) string { return strconv.Itoa(r.RunAttempt) }},
	{"run_number", func(r model.E2ERunSummary) string { return csvNumber(r.RunNumber) }},
	{"workflow", func(r model.E2ERunSummary) string { return r.Workflow }},
	{"branch", func(r model.E2ERunSummary) string { return r.Branch }},
	{"sha", func(r model.E2ERunSummary) string { return r.SHA }},
	{"ref_class", func(r model.E2ERunSummary) string { return r.RefClass }},
	{"at", func(r model.E2ERunSummary) string { return csvTime(r.At) }},
	{"framework", func(r model.E2ERunSummary) string { return r.Framework }},
	{"version", func(r model.E2ERunSummary) string { return r.Version }},
	{"source", func(r model.E2ERunSummary) string { return r.Source }},
	{"limited", func(r model.E2ERunSummary) string { return strconv.FormatBool(r.Limited) }},
	{"partial", func(r model.E2ERunSummary) string { return strconv.FormatBool(r.Partial) }},
	{"duration_ms", func(r model.E2ERunSummary) string { return csvKnown(r.DurationMS) }},
	{"projects", func(r model.E2ERunSummary) string { return csvList(r.Projects) }},
	{"shards", func(r model.E2ERunSummary) string { total, _ := csvShards(r.Shards); return total }},
	{"missing_shards", func(r model.E2ERunSummary) string { _, missing := csvShards(r.Shards); return missing }},
	{"specs", func(r model.E2ERunSummary) string { return strconv.Itoa(r.Specs) }},
	{"tests", func(r model.E2ERunSummary) string { return strconv.Itoa(r.Totals.Tests) }},
	{"carried", func(r model.E2ERunSummary) string { return strconv.Itoa(r.Carried) }},
	{"passed", func(r model.E2ERunSummary) string { return strconv.Itoa(r.Totals.Passed) }},
	{"failed", func(r model.E2ERunSummary) string { return strconv.Itoa(r.Totals.Failed) }},
	{"flaky", func(r model.E2ERunSummary) string { return csvKnown(r.Totals.Flaky) }},
	{"skipped", func(r model.E2ERunSummary) string { return strconv.Itoa(r.Totals.Skipped) }},
	{"not_run", func(r model.E2ERunSummary) string { return csvKnown(r.Totals.NotRun) }},
	{"actor", func(r model.E2ERunSummary) string { return r.Actor }},
	{"os", func(r model.E2ERunSummary) string { return csvList(r.OS) }},
	{"tags", func(r model.E2ERunSummary) string { return csvList(r.Tags) }},
}

var e2eSpecCSV = []csvColumn[model.E2ESpecStat]{
	{"repo", func(s model.E2ESpecStat) string { return s.Repo }},
	{"framework", func(s model.E2ESpecStat) string { return s.Framework }},
	{"spec", func(s model.E2ESpecStat) string { return s.Path }},
	{"projects", func(s model.E2ESpecStat) string { return csvList(s.Projects) }},
	{"tests", func(s model.E2ESpecStat) string { return strconv.Itoa(s.Tests) }},
	{"runs", func(s model.E2ESpecStat) string { return strconv.Itoa(s.Runs) }},
	{"failed", func(s model.E2ESpecStat) string { return strconv.Itoa(s.Failed) }},
	{"flaky", func(s model.E2ESpecStat) string { return csvKnown(s.Flaky) }},
	{"failure_rate", func(s model.E2ESpecStat) string { return csvKnown(&s.FailureRate) }},
	{"flaky_rate", func(s model.E2ESpecStat) string { return csvKnown(s.FlakyRate) }},
	{"p50_ms", func(s model.E2ESpecStat) string { return csvKnown(s.P50MS) }},
	{"p95_ms", func(s model.E2ESpecStat) string { return csvKnown(s.P95MS) }},
	{"last_outcome", func(s model.E2ESpecStat) string { return string(s.LastOutcome) }},
	{"last_at", func(s model.E2ESpecStat) string { return csvTime(s.LastAt) }},
}

var e2eTestCSV = []csvColumn[model.E2ETestStat]{
	{"repo", func(t model.E2ETestStat) string { return t.Repo }},
	{"framework", func(t model.E2ETestStat) string { return t.Framework }},
	{"test", func(t model.E2ETestStat) string { return t.ID }},
	{"spec", func(t model.E2ETestStat) string { return t.Spec }},
	{"project", func(t model.E2ETestStat) string { return t.Project }},
	{"title", func(t model.E2ETestStat) string { return csvTitle(t.TitlePath) }},
	{"runs", func(t model.E2ETestStat) string { return strconv.Itoa(t.Runs) }},
	{"failed", func(t model.E2ETestStat) string { return strconv.Itoa(t.Failed) }},
	{"flaky", func(t model.E2ETestStat) string { return csvKnown(t.Flaky) }},
	{"mixed_commits", func(t model.E2ETestStat) string { return strconv.Itoa(t.MixedCommits) }},
	{"skipped", func(t model.E2ETestStat) string { return strconv.Itoa(t.Skipped) }},
	{"failure_rate", func(t model.E2ETestStat) string { return csvKnown(&t.FailureRate) }},
	{"flaky_rate", func(t model.E2ETestStat) string { return csvKnown(t.FlakyRate) }},
	{"p50_ms", func(t model.E2ETestStat) string { return csvKnown(t.P50MS) }},
	{"p95_ms", func(t model.E2ETestStat) string { return csvKnown(t.P95MS) }},
	{"broken", func(t model.E2ETestStat) string { return strconv.FormatBool(t.Broken) }},
	{"quarantined", func(t model.E2ETestStat) string { return strconv.FormatBool(t.Quarantined) }},
	{"last_outcome", func(t model.E2ETestStat) string { return string(t.LastOutcome) }},
	{"last_at", func(t model.E2ETestStat) string { return csvTime(t.LastAt) }},
	{"last_run_id", func(t model.E2ETestStat) string { return csvID(t.LastRunID) }},
	{"last_run_attempt", func(t model.E2ETestStat) string { return strconv.Itoa(t.LastAttempt) }},
	{"severity", func(t model.E2ETestStat) string { return t.Severity }},
	{"quarantined_until", func(t model.E2ETestStat) string { return csvUntil(t.Quarantine) }},
}

var e2eTestCSVName = map[string]string{"all": "e2e-tests", "failing": "e2e-failing", "flaky": "e2e-flaky", "slowest": "e2e-slowest"}

var e2eErrorCSV = []csvColumn[model.E2EErrorStat]{
	{"repo", func(e model.E2EErrorStat) string { return e.Repo }},
	{"error", func(e model.E2EErrorStat) string { return e.ID }},
	{"frameworks", func(e model.E2EErrorStat) string { return csvList(e.Frameworks) }},
	{"count", func(e model.E2EErrorStat) string { return strconv.Itoa(e.Count) }},
	{"tests", func(e model.E2EErrorStat) string { return strconv.Itoa(e.Tests) }},
	{"runs", func(e model.E2EErrorStat) string { return strconv.Itoa(e.Runs) }},
	{"duration_ms", func(e model.E2EErrorStat) string { return csvKnown(e.DurationMS) }},
	{"first_at", func(e model.E2EErrorStat) string { return csvTime(e.FirstAt) }},
	{"last_at", func(e model.E2EErrorStat) string { return csvTime(e.LastAt) }},
	{"last_run_id", func(e model.E2EErrorStat) string { return csvID(e.Last.RunID) }},
	{"last_run_attempt", func(e model.E2EErrorStat) string { return strconv.Itoa(e.Last.RunAttempt) }},
	{"last_branch", func(e model.E2EErrorStat) string { return e.Last.Branch }},
	{"last_sha", func(e model.E2EErrorStat) string { return e.Last.SHA }},
	{"message", func(e model.E2EErrorStat) string { return e.Message }},
}

func e2eErrorTestCSV(repo, id string) []csvColumn[model.E2EErrorTest] {
	return append([]csvColumn[model.E2EErrorTest]{csvSame[model.E2EErrorTest]("repo", repo), csvSame[model.E2EErrorTest]("error", id)}, e2eErrorTestColumns...)
}

var e2eErrorTestColumns = []csvColumn[model.E2EErrorTest]{
	{"framework", func(t model.E2EErrorTest) string { return t.Framework }},
	{"test", func(t model.E2EErrorTest) string { return t.ID }},
	{"spec", func(t model.E2EErrorTest) string { return t.Spec }},
	{"project", func(t model.E2EErrorTest) string { return t.Project }},
	{"title", func(t model.E2EErrorTest) string { return csvTitle(t.TitlePath) }},
	{"runs", func(t model.E2EErrorTest) string { return strconv.Itoa(t.Runs) }},
	{"first_at", func(t model.E2EErrorTest) string { return csvTime(t.FirstAt) }},
	{"last_at", func(t model.E2EErrorTest) string { return csvTime(t.LastAt) }},
	{"last_run_id", func(t model.E2EErrorTest) string { return csvID(t.Last.RunID) }},
	{"last_run_attempt", func(t model.E2EErrorTest) string { return strconv.Itoa(t.Last.RunAttempt) }},
}

func e2eHistoryCSV(t model.E2ETestStat) []csvColumn[model.E2EResult] {
	return append([]csvColumn[model.E2EResult]{
		csvSame[model.E2EResult]("repo", t.Repo), csvSame[model.E2EResult]("framework", t.Framework), csvSame[model.E2EResult]("test", t.ID),
		csvSame[model.E2EResult]("spec", t.Spec), csvSame[model.E2EResult]("project", t.Project), csvSame[model.E2EResult]("title", csvTitle(t.TitlePath)),
	}, e2eResultColumns...)
}

var e2eResultColumns = []csvColumn[model.E2EResult]{
	{"run_id", func(r model.E2EResult) string { return csvID(r.RunID) }},
	{"run_attempt", func(r model.E2EResult) string { return strconv.Itoa(r.RunAttempt) }},
	{"run_number", func(r model.E2EResult) string { return csvNumber(r.RunNumber) }},
	{"workflow", func(r model.E2EResult) string { return r.Workflow }},
	{"branch", func(r model.E2EResult) string { return r.Branch }},
	{"sha", func(r model.E2EResult) string { return r.SHA }},
	{"at", func(r model.E2EResult) string { return csvTime(r.At) }},
	{"outcome", func(r model.E2EResult) string { return string(r.Outcome) }},
	{"duration_ms", func(r model.E2EResult) string { return csvKnown(r.DurationMS) }},
	{"retries", func(r model.E2EResult) string { return csvKnown(r.Retries) }},
}

type e2eRunTest struct {
	framework string
	test      model.E2ETest
	causes    []string
}

func e2eRunTests(rep model.E2ERunReport) []e2eRunTest {
	var out []e2eRunTest
	for _, run := range rep.Runs {
		causes := map[string][]string{}
		for _, g := range run.FailureGroups {
			for _, id := range g.Tests {
				if text := cmp.Or(g.Others[id], g.Message); text != "" {
					causes[id] = append(causes[id], text)
				}
			}
		}
		for _, t := range run.Tests {
			out = append(out, e2eRunTest{run.Framework, t, causes[t.ID]})
		}
	}
	return out
}

func e2eRunTestCSV(run model.RunRef) []csvColumn[e2eRunTest] {
	return append([]csvColumn[e2eRunTest]{
		csvSame[e2eRunTest]("repo", run.Repo), csvSame[e2eRunTest]("run_id", csvID(run.ID)), csvSame[e2eRunTest]("run_attempt", strconv.Itoa(run.Attempt)),
	}, e2eRunTestColumns...)
}

var e2eRunTestColumns = []csvColumn[e2eRunTest]{
	{"framework", func(t e2eRunTest) string { return t.framework }},
	{"test", func(t e2eRunTest) string { return t.test.ID }},
	{"spec", func(t e2eRunTest) string { return t.test.Spec }},
	{"project", func(t e2eRunTest) string { return t.test.Project }},
	{"title", func(t e2eRunTest) string { return csvTitle(t.test.TitlePath) }},
	{"tags", func(t e2eRunTest) string { return csvList(t.test.Tags) }},
	{"from_attempt", func(t e2eRunTest) string { return csvNumber(t.test.FromAttempt) }},
	{"outcome", func(t e2eRunTest) string { return string(t.test.Outcome) }},
	{"expected", func(t e2eRunTest) string { return t.test.Expected }},
	{"duration_ms", func(t e2eRunTest) string { return csvKnown(t.test.DurationMS) }},
	{"retries", func(t e2eRunTest) string { return csvKnown(t.test.Retries) }},
	{"failure", func(t e2eRunTest) string { return t.test.Failure }},
	{"broken", func(t e2eRunTest) string { return strconv.FormatBool(t.test.Broken) }},
	{"flaky_reasons", func(t e2eRunTest) string { return csvList(t.test.FlakyReasons) }},
	{"error", func(t e2eRunTest) string { return strings.Join(t.causes, "\n\n") }},
}
