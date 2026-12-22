package mcp

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// E2EComparer tells what a run, or the runs on the head commit of a pull request, did to the browser tests against the base branch.
type E2EComparer interface {
	E2EComparison(ctx context.Context, repo string, id int64, attempt int) (model.E2EComparison, error)
	E2EPull(ctx context.Context, repo string, number int) (model.E2EPullReport, error)
}

type e2eList struct {
	name string
	of   func(c model.E2EToolComparison) *model.E2EDelta
}

const changedSpecs = "changed"

var e2eLists = []e2eList{
	{"failed.new", func(c model.E2EToolComparison) *model.E2EDelta { return c.Failed.New }},
	{"failed.unknown", func(c model.E2EToolComparison) *model.E2EDelta { return c.Failed.Unknown }},
	{"flaky.new", func(c model.E2EToolComparison) *model.E2EDelta { return c.Flaky.New }},
	{"failed.known", func(c model.E2EToolComparison) *model.E2EDelta { return c.Failed.Known }},
	{"failed.fixed", func(c model.E2EToolComparison) *model.E2EDelta { return c.Failed.Fixed }},
	{"removed", func(c model.E2EToolComparison) *model.E2EDelta { return c.Removed }},
	{"added", func(c model.E2EToolComparison) *model.E2EDelta { return c.Added }},
	{"flaky.unknown", func(c model.E2EToolComparison) *model.E2EDelta { return c.Flaky.Unknown }},
	{"flaky.known", func(c model.E2EToolComparison) *model.E2EDelta { return c.Flaky.Known }},
	{"flaky.gone", func(c model.E2EToolComparison) *model.E2EDelta { return c.Flaky.Gone }},
	{changedSpecs, func(c model.E2EToolComparison) *model.E2EDelta { return c.Changed }},
}

func e2eListNames() []string {
	names := make([]string, 0, len(e2eLists))
	for _, l := range e2eLists {
		names = append(names, l.name)
	}
	return names
}

type e2eCount struct {
	Count   int  `json:"count"`
	Partial bool `json:"partial,omitempty"`
}

func countOf(d *model.E2EDelta) *e2eCount {
	if d == nil {
		return nil
	}
	return &e2eCount{Count: d.Count, Partial: d.Partial}
}

type e2eComparedRow struct {
	List           string            `json:"list"`
	ID             string            `json:"id"`
	Outcome        model.E2EOutcome  `json:"outcome,omitempty"`
	BaseOutcome    model.E2EOutcome  `json:"base_outcome,omitempty"`
	DurationMS     *int64            `json:"duration_ms"`
	BaseDurationMS *int64            `json:"base_duration_ms"`
	Failure        string            `json:"failure,omitempty"`
	Broken         bool              `json:"broken,omitempty"`
	FlakyReasons   []string          `json:"flaky_reasons,omitempty"`
	Added          bool              `json:"added,omitempty"`
	SpecChanged    bool              `json:"spec_changed,omitempty"`
	FromAttempt    int               `json:"from_attempt,omitempty"`
	Untrusted      map[string]string `json:"untrusted"`
}

func comparedRows(c model.E2EToolComparison, only string, limit int) (rows []e2eComparedRow, matched int) {
	rows = []e2eComparedRow{}
	for _, l := range e2eLists {
		d := l.of(c)
		if d == nil || (only == "" && l.name == changedSpecs) || (only != "" && l.name != only) {
			continue
		}
		matched += d.Count
		for _, t := range d.Tests[:min(len(d.Tests), limit-len(rows))] {
			rows = append(rows, e2eComparedRow{
				List: l.name, ID: t.ID, Outcome: t.Outcome, BaseOutcome: t.BaseOutcome, DurationMS: t.DurationMS, BaseDurationMS: t.BaseDurationMS,
				Failure: t.Failure, Broken: t.Broken, FlakyReasons: t.FlakyReasons, Added: t.Added, SpecChanged: t.SpecChanged, FromAttempt: t.FromAttempt, Untrusted: e2eName(t.Spec, t.Project, t.TitlePath),
			})
		}
	}
	return rows, matched
}

type e2eToolRow struct {
	Framework  string               `json:"framework"`
	Base       *model.E2EBase       `json:"base"`
	NoBase     string               `json:"no_base,omitempty"`
	Looked     int                  `json:"looked,omitempty"`
	Gaps       []string             `json:"gaps"`
	DurationMS *int64               `json:"duration_ms"`
	Totals     *model.E2ETotals     `json:"totals"`
	Failed     map[string]*e2eCount `json:"failed"`
	Flaky      map[string]*e2eCount `json:"flaky"`
	Added      *e2eCount            `json:"added"`
	Removed    *e2eCount            `json:"removed"`
	Changed    *e2eCount            `json:"changed"`
	Tests      []e2eComparedRow     `json:"tests"`
	Matched    int                  `json:"matched"`
	Truncated  bool                 `json:"truncated"`
}

func toolRowOf(c model.E2EToolComparison, only string, limit int) e2eToolRow {
	rows, matched := comparedRows(c, only, limit)
	out := e2eToolRow{
		Framework: c.Framework, Base: c.Base, NoBase: c.NoBase, Looked: c.Looked, Gaps: c.Gaps, DurationMS: c.DurationMS,
		Failed: map[string]*e2eCount{"new": countOf(c.Failed.New), "known": countOf(c.Failed.Known), "unknown": countOf(c.Failed.Unknown), "fixed": countOf(c.Failed.Fixed)},
		Flaky:  map[string]*e2eCount{"new": countOf(c.Flaky.New), "known": countOf(c.Flaky.Known), "unknown": countOf(c.Flaky.Unknown), "gone": countOf(c.Flaky.Gone)},
		Added:  countOf(c.Added), Removed: countOf(c.Removed), Changed: countOf(c.Changed), Tests: rows, Matched: matched, Truncated: matched > len(rows),
	}
	if !slices.Contains(c.Gaps, model.E2EGapReport) {
		out.Totals = &c.Totals
	}
	return out
}

type e2eComparisonRow struct {
	RunID       int64             `json:"run_id"`
	RunAttempt  int               `json:"run_attempt"`
	RunNumber   int               `json:"run_number,omitempty"`
	Running     bool              `json:"running"`
	PullRequest int               `json:"pull_request,omitempty"`
	Tools       []e2eToolRow      `json:"tools"`
	Coverage    []noteRow         `json:"coverage"`
	Untrusted   map[string]string `json:"untrusted"`
}

func comparisonRows(list []model.E2EComparison, only string, limit int) []e2eComparisonRow {
	rows := make([]e2eComparisonRow, 0, len(list))
	for _, c := range list {
		row := e2eComparisonRow{
			RunID: c.RunID, RunAttempt: c.RunAttempt, RunNumber: c.RunNumber, Running: c.Running, PullRequest: c.PullRequest, Tools: make([]e2eToolRow, 0, len(c.Runs)),
			Coverage: noteRows(c.Coverage), Untrusted: map[string]string{"workflow": clipText(c.Workflow, clipLine), "base_branch": clipText(c.BaseBranch, clipLine)},
		}
		for _, t := range c.Runs {
			row.Tools = append(row.Tools, toolRowOf(t, only, limit))
		}
		rows = append(rows, row)
	}
	return rows
}

func getE2EComparison(ctx context.Context, b E2EComparer, args json.RawMessage) (any, error) {
	var a struct {
		Repo    string `json:"repo"`
		RunID   int64  `json:"run_id"`
		Attempt int    `json:"run_attempt"`
		Number  int    `json:"number"`
		List    string `json:"list"`
		Limit   int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, true); err != nil {
		return nil, err
	}
	if a.RunID < 0 || a.Attempt < 0 || a.Number < 0 || (a.RunID == 0) == (a.Number == 0) {
		return nil, badArgs("give the run_id of a run or the number of a pull request")
	}
	limit, err := checkLimit(a.Limit, defaultE2ERows, maxE2ERows)
	if err != nil {
		return nil, err
	}
	if a.Number == 0 {
		c, err := b.E2EComparison(ctx, a.Repo, a.RunID, a.Attempt)
		if err != nil {
			return nil, err
		}
		return map[string]any{"repo": c.Repo, "runs": comparisonRows([]model.E2EComparison{c}, a.List, limit), "notice": UntrustedNotice}, nil
	}
	p, err := b.E2EPull(ctx, a.Repo, a.Number)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"repo": p.Repo, "number": p.Number, "sha": p.SHA, "runs": comparisonRows(p.Runs, a.List, limit), "reading": p.Reading, "looking": p.Looking, "not_read": p.NotRead, "notice": UntrustedNotice,
	}, nil
}

func init() {
	Register(Spec{
		Name: "get_e2e_comparison",
		Description: "Compare the browser tests of a run, or of the runs on the head commit of a pull request, with the newest earlier run on the base branch: which tests fail now and did not before, failed already, are fixed, became flaky, were removed or added. " +
			"A null list means that nobody can tell, partial that there may be more; gaps and no_base say why. While reading or looking is above zero, runs are still being read: ask again.",
		Schema: objectSchema([]string{"repo"}, map[string]any{
			"repo":        prop("string", "Repository as owner/name."),
			"run_id":      prop("integer", "GitHub Actions run id. Give this or number."),
			"run_attempt": prop("integer", "Run attempt. Default: the latest."),
			"number":      prop("integer", "Pull request number. Give this or run_id."),
			"list":        map[string]any{"type": "string", "description": "Only the tests of this list. Default: every list but changed, which holds each test of the spec files that the pull request changes.", "enum": e2eListNames()},
			"limit":       prop("integer", "Maximum tests per tool, 1 to 50. Default 20."),
		}),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata, UIKind: "e2e_comparison"},
	}, getE2EComparison)
}
