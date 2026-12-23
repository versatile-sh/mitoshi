package mcp

import (
	"cmp"
	"context"
	"encoding/json"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxCauseTests = 5

// E2ETestFilter ranks the tests of the runs it picks; Sort is failing, slowest, flaky or all, Severity a band of flaky tests and Text a part of a name.
type E2ETestFilter struct {
	E2EFilter
	Sort     string `json:"sort"`
	Severity string `json:"severity"`
	Text     string `json:"text"`
}

// E2ERankReader ranks the tests of a time range.
type E2ERankReader interface {
	E2ETests(ctx context.Context, f E2ETestFilter) (model.E2ETests, error)
}

// E2ECauseReader tells why the tests of a run failed.
type E2ECauseReader interface {
	E2ECauses(ctx context.Context, repo string, id int64, attempt int) (model.E2ECauses, error)
}

func listE2ETests(ctx context.Context, b E2ERankReader, args json.RawMessage) (any, error) {
	var a E2ETestFilter
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := a.check(false); err != nil {
		return nil, err
	}
	a.Sort = cmp.Or(a.Sort, "failing")
	rep, err := b.E2ETests(ctx, a)
	if err != nil {
		return nil, err
	}
	rows := make([]e2eStatRow, 0, a.Limit)
	for _, t := range rep.Tests[:min(len(rep.Tests), a.Limit)] {
		rows = append(rows, e2eStatRowOf(t))
	}
	out := map[string]any{"tests": rows, "total": rep.Total, "truncated": rep.Total > len(rows), "sort": rep.Sort, "coverage": rep.Coverage, "notice": UntrustedNotice}
	if rep.Severity != nil {
		out["severity"] = rep.Severity
	}
	if rep.Failing != nil {
		out["failing"] = rep.Failing
	}
	return out, nil
}

type causeTestRow struct {
	ID          string            `json:"id"`
	Outcome     model.E2EOutcome  `json:"outcome"`
	Failure     string            `json:"failure,omitempty"`
	Broken      bool              `json:"broken,omitempty"`
	Quarantined bool              `json:"quarantined,omitempty"`
	Untrusted   map[string]string `json:"untrusted"`
}

type causeRow struct {
	ID        string            `json:"id"`
	Framework string            `json:"framework"`
	Total     int               `json:"tests_total"`
	Tests     []causeTestRow    `json:"tests"`
	Line      int               `json:"line,omitempty"`
	Untrusted map[string]string `json:"untrusted"`
}

func getE2ECauses(ctx context.Context, b E2ECauseReader, args json.RawMessage) (any, error) {
	var a e2eRunArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	rep, err := b.E2ECauses(ctx, a.Repo, a.RunID, a.Attempt)
	if err != nil {
		return nil, err
	}
	rows := make([]causeRow, 0, len(rep.Causes))
	for _, c := range rep.Causes {
		row := causeRow{ID: c.ID, Framework: c.Framework, Total: c.Total, Tests: []causeTestRow{}, Line: c.Error.Line, Untrusted: map[string]string{
			"message": clipText(c.Error.Message, clipMessage), "stack": clipText(c.Error.Stack, clipMessage), "file": clipText(c.Error.File, clipLine),
		}}
		for _, t := range c.Tests[:min(len(c.Tests), maxCauseTests)] {
			row.Tests = append(row.Tests, causeTestRow{
				ID: t.ID, Outcome: t.Outcome, Failure: t.Failure, Broken: t.Broken, Quarantined: t.Quarantined, Untrusted: e2eName(t.Spec, t.Project, t.TitlePath),
			})
		}
		rows = append(rows, row)
	}
	return map[string]any{"repo": a.Repo, "run_id": a.RunID, "causes": rows, "total": rep.Total, "truncated": rep.Total > len(rows), "notice": UntrustedNotice}, nil
}

func init() {
	Register(Spec{
		Name:        "list_e2e_tests",
		Description: "Rank the tests of a time range, of any stack: those that fail most, the slowest, the flaky ones, or all of them. failing holds only tests that failed, and says how many still do. severity says in what share of its runs a flaky test was flaky: often (1 in 5 or more), sometimes (1 in 20 or more) or rarely. A null number means that no report could tell. Reads stored results only.",
		Schema: objectSchema(nil, e2eFilterProps(map[string]any{
			"sort":     map[string]any{"type": "string", "description": "Order. Default: failing.", "enum": []string{"failing", "slowest", "flaky", "all"}},
			"severity": map[string]any{"type": "string", "description": "Only flaky tests of this band; use it with sort flaky.", "enum": []string{model.E2EFlakyOften, model.E2EFlakySometimes, model.E2EFlakyRarely}},
			"text":     prop("string", "Only tests with this text in their file or title."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, listE2ETests)
	Register(Spec{
		Name:        "get_e2e_causes",
		Description: "Say why the tests of one run failed, of any stack: one row per cause, the ones with new failures first, each with the text and the place of one failure and the first tests it broke. Failed tests whose report has no message are one row with an empty message. Use it before get_e2e_test.",
		Schema: objectSchema([]string{"repo", "run_id"}, map[string]any{
			"repo":        prop("string", "Repository as owner/name."),
			"run_id":      prop("integer", "GitHub Actions run id."),
			"run_attempt": prop("integer", "Run attempt. Default: the latest."),
		}),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassDiagnostics},
	}, getE2ECauses)
}
