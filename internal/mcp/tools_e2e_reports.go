package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxE2EChoices = 40
	clipRunName   = 120
)

// E2EErrorFilter picks the runs whose errors are read; Error is the id of one error and needs a repository.
type E2EErrorFilter struct {
	Repo, Workflow, Ref, Since, Until, Error string
	Limit                                    int
}

// E2EReportReader reads what browser tests add up to: the errors of a time range, the tests one of them hit, and what more machines would change for a run.
type E2EReportReader interface {
	E2EErrors(ctx context.Context, f E2EErrorFilter) (model.E2EErrors, error)
	E2EErrorTests(ctx context.Context, f E2EErrorFilter) (model.E2EErrorTests, error)
	E2EMachines(ctx context.Context, repo string, id int64, attempt int) ([]model.E2EMachines, error)
}

type e2eLastRun struct {
	RunID      int64             `json:"run_id"`
	RunAttempt int               `json:"run_attempt"`
	SHA        string            `json:"sha"`
	Untrusted  map[string]string `json:"untrusted"`
}

func e2eLastRunOf(r model.E2EErrorRun) e2eLastRun {
	return e2eLastRun{
		RunID: r.RunID, RunAttempt: r.RunAttempt, SHA: r.SHA,
		Untrusted: map[string]string{"workflow": clipText(r.Workflow, clipRunName), "branch": clipText(r.Branch, clipRunName)},
	}
}

type e2eErrorRow struct {
	Repo       string            `json:"repo"`
	ID         string            `json:"id"`
	Frameworks []string          `json:"frameworks"`
	Count      int               `json:"count"`
	Tests      int               `json:"tests"`
	Runs       int               `json:"runs"`
	DurationMS *int64            `json:"duration_ms"`
	FirstAt    time.Time         `json:"first_at"`
	LastAt     time.Time         `json:"last_at"`
	Last       e2eLastRun        `json:"last_run"`
	Untrusted  map[string]string `json:"untrusted"`
}

func e2eErrorRowOf(e model.E2EErrorStat) e2eErrorRow {
	return e2eErrorRow{
		Repo: e.Repo, ID: e.ID, Frameworks: e.Frameworks, Count: e.Count, Tests: e.Tests, Runs: e.Runs, DurationMS: e.DurationMS, FirstAt: e.FirstAt, LastAt: e.LastAt,
		Last: e2eLastRunOf(e.Last), Untrusted: map[string]string{"message": clipText(e.Message, clipMessage)},
	}
}

type e2eErrorTestRow struct {
	ID        string            `json:"id"`
	Framework string            `json:"framework"`
	Runs      int               `json:"runs"`
	FirstAt   time.Time         `json:"first_at"`
	LastAt    time.Time         `json:"last_at"`
	Last      e2eLastRun        `json:"last_run"`
	Untrusted map[string]string `json:"untrusted"`
}

func checkErrorID(id string) error {
	if len(id) != 16 || strings.Trim(id, "0123456789abcdef") != "" {
		return badArgs("error must be the 16 character id of an error")
	}
	return nil
}

func listE2EErrors(ctx context.Context, b E2EReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo     string `json:"repo"`
		Workflow string `json:"workflow"`
		Ref      string `json:"ref"`
		Since    string `json:"since"`
		Until    string `json:"until"`
		Error    string `json:"error"`
		Limit    int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, a.Error != ""); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultE2ERows, maxE2ERows)
	if err != nil {
		return nil, err
	}
	filter := E2EErrorFilter{Repo: a.Repo, Workflow: a.Workflow, Ref: a.Ref, Since: a.Since, Until: a.Until, Error: a.Error, Limit: limit}
	if a.Error != "" {
		if err := checkErrorID(a.Error); err != nil {
			return nil, err
		}
		return e2eErrorTests(ctx, b, filter)
	}
	rep, err := b.E2EErrors(ctx, filter)
	if err != nil {
		return nil, err
	}
	rows := make([]e2eErrorRow, 0, min(len(rep.Errors), limit))
	for _, e := range rep.Errors[:min(len(rep.Errors), limit)] {
		rows = append(rows, e2eErrorRowOf(e))
	}
	return map[string]any{
		"errors": rows, "total": rep.Total, "truncated": rep.Total > len(rows), "failures": rep.Failures, "can_read_text": rep.CanReadText,
		"coverage": rep.Coverage, "notice": UntrustedNotice,
	}, nil
}

func e2eErrorTests(ctx context.Context, b E2EReader, f E2EErrorFilter) (any, error) {
	rep, err := b.E2EErrorTests(ctx, f)
	if err != nil {
		return nil, err
	}
	errs, failures, readable := []e2eErrorRow{}, 0, true
	if e := rep.Error; e != nil {
		errs, failures, readable = append(errs, e2eErrorRowOf(*e)), e.Count, e.Message != ""
	}
	tests := make([]e2eErrorTestRow, 0, min(len(rep.Tests), f.Limit))
	for _, t := range rep.Tests[:min(len(rep.Tests), f.Limit)] {
		tests = append(tests, e2eErrorTestRow{
			ID: t.ID, Framework: t.Framework, Runs: t.Runs, FirstAt: t.FirstAt, LastAt: t.LastAt, Last: e2eLastRunOf(t.Last), Untrusted: e2eName(t.Spec, t.Project, t.TitlePath),
		})
	}
	return map[string]any{
		"errors": errs, "total": len(errs), "failures": failures, "can_read_text": readable, "tests": tests, "tests_total": rep.Total, "truncated": rep.Total > len(tests),
		"coverage": rep.Coverage, "notice": UntrustedNotice,
	}, nil
}

type e2eLimitRow struct {
	Machines   int               `json:"machines"`
	DurationMS int64             `json:"duration_ms"`
	Tests      int               `json:"tests,omitempty"`
	Untrusted  map[string]string `json:"untrusted"`
}

type e2eForecastRow struct {
	model.E2EMachineForecast
	Limit *e2eLimitRow `json:"limit"`
}

type e2eMachinesRow struct {
	Framework string          `json:"framework"`
	Reason    string          `json:"reason,omitempty"`
	Forecast  *e2eForecastRow `json:"forecast"`
}

func e2eMachinesRowOf(m model.E2EMachines) e2eMachinesRow {
	row := e2eMachinesRow{Framework: m.Framework, Reason: m.Reason}
	if m.Forecast == nil {
		return row
	}
	f := e2eForecastRow{E2EMachineForecast: *m.Forecast}
	from := 0
	if l := m.Forecast.Limit; l != nil {
		from = l.Machines
		f.Limit = &e2eLimitRow{Machines: l.Machines, DurationMS: l.DurationMS, Tests: l.Tests, Untrusted: map[string]string{}}
		for key, text := range map[string]string{"job": l.Job, "spec": l.Spec, "project": l.Project, "title": l.Title} {
			if text != "" {
				f.Limit.Untrusted[key] = clipText(text, clipLine)
			}
		}
	}
	step := (len(f.Choices) + maxE2EChoices - 1) / maxE2EChoices
	f.Choices = make([]model.E2EMachineChoice, 0, maxE2EChoices+4)
	for _, c := range m.Forecast.Choices {
		if c.Machines%step == 0 || c.Machines == 1 || c.Machines == f.Machines || c.Machines == f.Best || c.Machines == from {
			f.Choices = append(f.Choices, c)
		}
	}
	row.Forecast = &f
	return row
}

func getE2EMachines(ctx context.Context, b E2EReader, args json.RawMessage) (any, error) {
	var a e2eRunArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	list, err := b.E2EMachines(ctx, a.Repo, a.RunID, a.Attempt)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, Public("no forecast: the run is not over, or it has no browser test report")
	}
	rows := make([]e2eMachinesRow, 0, len(list))
	for _, m := range list {
		rows = append(rows, e2eMachinesRowOf(m))
	}
	return map[string]any{"repo": a.Repo, "run_id": a.RunID, "tools": rows, "notice": UntrustedNotice}, nil
}

func init() {
	Register(Spec{
		Name:        "list_e2e_errors",
		Description: "List the errors of the browser tests over a time range, most frequent first: failed attempts, different tests and runs, first and last seen, and the newest run. One row is one cause, whatever values, ids and times its text had. Set error to list the tests that had it. Reads stored results only.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo":     prop("string", "Repository as owner/name. Default: every repository you can read. Needed with error."),
			"workflow": prop("string", "Only runs of this workflow."),
			"ref":      map[string]any{"type": "string", "description": "Only runs of the default branch, of pull requests, or of other branches.", "enum": []string{model.RefDefault, model.RefPR, model.RefOther}},
			"error":    prop("string", "Id of one error from this tool, to get its tests."),
			"limit":    prop("integer", "Maximum rows, 1 to 50. Default 20."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassDiagnostics, UIKind: "e2e_errors"},
	}, listE2EErrors)
	Register(Spec{
		Name:        "get_e2e_machines",
		Description: "Say how long the browser tests of one finished run would take on another number of machines (shards) and what those machines cost, from 1 to twice the present number, with the files divided by their measured times. best is the fewest machines within 10% of the shortest time; limit is the file or job that keeps more machines from helping; reason says why there is no forecast. model_ms is the same arithmetic for the run as it was, to compare with duration_ms.",
		Schema: objectSchema([]string{"repo", "run_id"}, map[string]any{
			"repo":        prop("string", "Repository as owner/name."),
			"run_id":      prop("integer", "GitHub Actions run id."),
			"run_attempt": prop("integer", "Run attempt. Default: the latest."),
		}),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getE2EMachines)
}
