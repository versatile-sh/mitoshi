package mcp

import (
	"context"
	"encoding/json"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultFlaky = 20
	maxFlaky     = 50
)

// FlakyReader ranks the tests that failed and passed on the same commit, for one repository or every readable one when repo is empty.
type FlakyReader interface {
	FlakyTests(ctx context.Context, repo, since, until string) (model.FlakyReport, error)
}

type flakyRow struct {
	Repo        string            `json:"repo"`
	Runs        int               `json:"runs"`
	SHAs        int               `json:"shas"`
	Flips       int               `json:"flips"`
	FlipRate    float64           `json:"flip_rate"`
	LastSeen    time.Time         `json:"last_seen"`
	LastFlip    time.Time         `json:"last_flip"`
	Quarantined bool              `json:"quarantined"`
	Untrusted   map[string]string `json:"untrusted"`
}

func flakyRows(in []model.FlakyTest, limit int) []flakyRow {
	rows := make([]flakyRow, 0, min(len(in), limit))
	for _, t := range in {
		if len(rows) == limit {
			break
		}
		u := map[string]string{
			"suite": clipText(t.Suite, clipLine), "name": clipText(t.Name, clipLine), "project": clipText(t.Project, clipLine), "file": clipText(t.File, clipLine), "workflow": clipText(t.Workflow, clipLine),
		}
		if t.Quarantine != nil {
			u["reason"] = clipText(t.Quarantine.Reason, clipMessage)
			u["quarantined_by"] = clipText(t.Quarantine.Actor, clipLine)
		}
		rows = append(rows, flakyRow{
			Repo: t.Repo, Runs: t.Runs, SHAs: t.SHAs, Flips: t.Flips, FlipRate: t.FlipRate, LastSeen: t.LastSeen, LastFlip: t.LastFlip,
			Quarantined: t.Quarantined, Untrusted: u,
		})
	}
	return rows
}

func getFlakyTests(ctx context.Context, b FlakyReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo  string `json:"repo"`
		Since string `json:"since"`
		Until string `json:"until"`
		Limit int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, false); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultFlaky, maxFlaky)
	if err != nil {
		return nil, err
	}
	rep, err := b.FlakyTests(ctx, a.Repo, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	tests, quarantined := flakyRows(rep.Tests, limit), flakyRows(rep.Quarantined, limit)
	return map[string]any{
		"tests":       tests,
		"quarantined": quarantined,
		"total":       len(rep.Tests),
		"truncated":   len(rep.Tests) > len(tests) || len(rep.Quarantined) > len(quarantined),
		"coverage":    rep.Coverage,
		"notice":      UntrustedNotice,
	}, nil
}

func init() {
	Register(Spec{
		Name:        "get_flaky_tests",
		Description: "Rank the tests that failed and passed on the same commit, flakiest first, with flip rate and last seen. Quarantined tests come apart and are not regressions. Optional repository; read from the JUnit reports of recent runs.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo":  prop("string", "Repository as owner/name. Default: every repository you can read."),
			"limit": prop("integer", "Maximum tests per list, 1 to 50. Default 20."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getFlakyTests)
}
