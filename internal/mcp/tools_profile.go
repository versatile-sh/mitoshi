package mcp

import (
	"context"
	"encoding/json"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultProfile = 10
	maxProfile     = 20
	maxTestMatch   = 256
)

// TestProfiler reads the test profile of one repository: the test report of its recent runs, narrowed to one test or package when test is set.
type TestProfiler interface {
	TestProfile(ctx context.Context, repo, test, since, until string) (model.TestsReport, error)
}

type profileRow struct {
	Runs      int               `json:"runs"`
	Failed    int               `json:"failed"`
	Skipped   int               `json:"skipped"`
	Flaky     int               `json:"flaky"`
	P50S      float64           `json:"p50_s"`
	P95S      float64           `json:"p95_s"`
	Cached    int               `json:"cached"`
	Retries   int               `json:"retries"`
	FromVTC   bool              `json:"from_vtc"`
	Untrusted map[string]string `json:"untrusted"`
}

func profileRows(in []model.TestStat, limit int) []profileRow {
	rows := make([]profileRow, 0, min(len(in), limit))
	for _, t := range in {
		if len(rows) == limit {
			break
		}
		rows = append(rows, profileRow{
			Runs: t.Runs, Failed: t.Failed, Skipped: t.Skipped, Flaky: t.Flaky, P50S: t.P50S, P95S: t.P95S, Cached: t.Cached, Retries: t.Retries, FromVTC: t.VTC,
			Untrusted: map[string]string{"suite": clipText(t.Suite, clipLine), "name": clipText(t.Name, clipLine), "project": clipText(t.Project, clipLine), "file": clipText(t.File, clipLine), "workflow": clipText(t.Workflow, clipLine)},
		})
	}
	return rows
}

type shardRow struct {
	RunID     int64             `json:"run_id"`
	Shards    int               `json:"shards"`
	MaxMS     int64             `json:"max_ms"`
	MeanMS    int64             `json:"mean_ms"`
	Balance   float64           `json:"balance"`
	Untrusted map[string]string `json:"untrusted"`
}

func getTestProfile(ctx context.Context, b TestProfiler, args json.RawMessage) (any, error) {
	var a struct {
		Repo  string `json:"repo"`
		Test  string `json:"test"`
		Since string `json:"since"`
		Until string `json:"until"`
		Limit int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, true); err != nil {
		return nil, err
	}
	if len(a.Test) > maxTestMatch {
		return nil, badArgs("test must be at most 256 characters")
	}
	limit, err := checkLimit(a.Limit, defaultProfile, maxProfile)
	if err != nil {
		return nil, err
	}
	rep, err := b.TestProfile(ctx, a.Repo, a.Test, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	shards := make([]shardRow, 0, len(rep.VTC.Shards))
	for _, s := range rep.VTC.Shards {
		shards = append(shards, shardRow{RunID: s.RunID, Shards: s.Shards, MaxMS: s.MaxMS, MeanMS: s.MeanMS, Balance: s.Balance, Untrusted: map[string]string{"task": clipText(s.Task, clipLine)}})
	}
	return map[string]any{
		"slowest": profileRows(rep.Slowest, limit),
		"failing": profileRows(rep.Failing, limit),
		"flaky":   profileRows(rep.Flaky, limit),
		"vtc": map[string]any{
			"records": rep.VTC.Records, "runs": rep.VTC.Runs, "cache_units": rep.VTC.CacheUnits, "cache_hits": rep.VTC.CacheHits,
			"hit_rate": rep.VTC.HitRate, "saved_ms": rep.VTC.SavedMS, "cpu_ms": rep.VTC.CPUMS, "peak_rss_kib": rep.VTC.PeakRSSKiB, "shards": shards,
		},
		"coverage": rep.Coverage,
		"notice":   UntrustedNotice,
	}, nil
}

func init() {
	Register(Spec{
		Name:        "get_test_profile",
		Description: "Profile the tests of one repository from its recent runs: slowest, failing and flaky tests with their usual time (p50), what the slowest 5% of their runs reach (p95), cache hits and retries, and the vtc totals (cache hit rate, time saved, CPU, peak memory, shard balance) read from vtc run records. Optionally narrow to one test or package.",
		Schema: objectSchema([]string{"repo"}, withWindow(map[string]any{
			"repo":  prop("string", "Repository as owner/name."),
			"test":  prop("string", "A test name, a package or suite, or suite.name. Default: every test."),
			"limit": prop("integer", "Maximum tests per list, 1 to 20. Default 10."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getTestProfile)
}
