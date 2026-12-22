package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultE2ERows = 20
	maxE2ERows     = 50
	maxE2ESteps    = 40
	maxE2EAttempts = 5
)

// E2EReader reads test results: the stored runs, one run, one test with its attempts, and the history of one test.
type E2EReader interface {
	E2ERuns(ctx context.Context, f E2EFilter) (model.E2EFleet, error)
	E2ERun(ctx context.Context, repo string, id int64, attempt int) (model.E2ERunReport, error)
	E2ETest(ctx context.Context, repo string, id int64, attempt int, test string) (model.E2ETestDetail, error)
	E2EHistory(ctx context.Context, repo, test string) (model.E2EHistory, error)
	E2EReportReader
}

type e2eRunRow struct {
	Repo       string            `json:"repo"`
	RunID      int64             `json:"run_id"`
	RunAttempt int               `json:"run_attempt"`
	At         time.Time         `json:"at"`
	Framework  string            `json:"framework"`
	Source     string            `json:"source"`
	Limited    bool              `json:"limited"`
	DurationMS *int64            `json:"duration_ms"`
	Shards     *model.E2EShards  `json:"shards"`
	Totals     model.E2ETotals   `json:"totals"`
	Carried    int               `json:"carried,omitempty"`
	OS         []string          `json:"os,omitempty"`
	Untrusted  map[string]string `json:"untrusted"`
}

func e2eRunRows(runs []model.E2ERunSummary) []e2eRunRow {
	rows := make([]e2eRunRow, 0, len(runs))
	for _, r := range runs {
		rows = append(rows, e2eRunRow{
			Repo: r.Repo, RunID: r.RunID, RunAttempt: r.RunAttempt, At: r.At, Framework: r.Framework, Source: r.Source, Limited: r.Limited, DurationMS: r.DurationMS, Shards: r.Shards, Totals: r.Totals, Carried: r.Carried, OS: r.OS,
			Untrusted: map[string]string{
				"workflow": clipText(r.Workflow, clipLine), "branch": clipText(r.Branch, clipLine), "projects": clipText(strings.Join(r.Projects, ", "), clipLine),
				"tags": clipText(strings.Join(r.Tags, ", "), clipLine), "actor": clipText(r.Actor, clipLine),
			},
		})
	}
	return rows
}

type e2eTestRow struct {
	ID           string            `json:"id"`
	Outcome      model.E2EOutcome  `json:"outcome"`
	DurationMS   *int64            `json:"duration_ms"`
	Retries      *int              `json:"retries"`
	Failure      string            `json:"failure,omitempty"`
	Broken       bool              `json:"broken,omitempty"`
	FlakyReasons []string          `json:"flaky_reasons,omitempty"`
	FromAttempt  int               `json:"from_attempt,omitempty"`
	Ran          *model.E2ERan     `json:"ran,omitempty"`
	Quarantine   *quarantineRow    `json:"quarantine,omitempty"`
	Untrusted    map[string]string `json:"untrusted"`
}

type quarantineRow struct {
	At        time.Time         `json:"at"`
	Until     *time.Time        `json:"until"`
	Ended     bool              `json:"ended"`
	Untrusted map[string]string `json:"untrusted"`
}

func quarantineRowOf(q *model.QuarantineEntry) *quarantineRow {
	if q == nil {
		return nil
	}
	return &quarantineRow{At: q.At, Until: q.Until, Ended: q.Expired, Untrusted: map[string]string{"reason": clipText(q.Reason, clipMessage), "by": clipText(q.Actor, clipLine)}}
}

func e2eName(spec, project string, titles []string) map[string]string {
	return map[string]string{
		"spec": clipText(spec, clipLine), "project": clipText(project, clipLine), "title": clipText(strings.Join(titles, " › "), clipMessage),
	}
}

func e2eTestRowOf(t model.E2ETest) e2eTestRow {
	return e2eTestRow{
		ID: t.ID, Outcome: t.Outcome, DurationMS: t.DurationMS, Retries: t.Retries, Failure: t.Failure, Broken: t.Broken, FlakyReasons: t.FlakyReasons,
		FromAttempt: t.FromAttempt, Ran: t.Ran, Quarantine: quarantineRowOf(t.Quarantine), Untrusted: e2eName(t.Spec, t.Project, t.TitlePath),
	}
}

type e2eSpecRow struct {
	Shards      []int             `json:"shards,omitempty"`
	FromAttempt int               `json:"from_attempt,omitempty"`
	Untrusted   map[string]string `json:"untrusted"`
}

func neverStarted(specs []model.E2ESpec, limit int) (rows []e2eSpecRow, total int) {
	for _, s := range specs {
		if s.NotRunReason == "" {
			continue
		}
		if total++; total <= limit {
			rows = append(rows, e2eSpecRow{Shards: s.Shards, FromAttempt: s.FromAttempt, Untrusted: map[string]string{
				"spec": clipText(s.Path, clipLine), "project": clipText(s.Project, clipLine), "reason": clipText(s.NotRunReason, clipLine),
			}})
		}
	}
	return rows, total
}

type noteRow struct {
	Reason    string            `json:"reason"`
	Framework string            `json:"framework,omitempty"`
	Shard     int               `json:"shard,omitempty"`
	Count     int               `json:"count,omitempty"`
	Untrusted map[string]string `json:"untrusted,omitempty"`
}

func noteRows(in []model.CoverageNote) []noteRow {
	rows := make([]noteRow, 0, min(len(in), maxE2ERows))
	for _, n := range in {
		if len(rows) == maxE2ERows {
			break
		}
		row := noteRow{Reason: n.Reason, Framework: n.Framework, Shard: n.Shard, Count: n.Count}
		if n.Artifact != "" {
			row.Untrusted = map[string]string{"artifact": clipText(n.Artifact, clipLine)}
		}
		if len(n.Names) > 0 {
			row.Untrusted = map[string]string{"artifacts": clipText(strings.Join(n.Names, ", "), clipLine)}
		}
		rows = append(rows, row)
	}
	return rows
}

func listE2ERuns(ctx context.Context, b E2EReader, args json.RawMessage) (any, error) {
	var a E2EFilter
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := a.check(false); err != nil {
		return nil, err
	}
	rep, err := b.E2ERuns(ctx, a)
	if err != nil {
		return nil, err
	}
	rows := e2eRunRows(rep.Runs[:min(len(rep.Runs), a.Limit)])
	return map[string]any{
		"runs": rows, "total": rep.RunCount, "truncated": rep.RunCount > len(rows), "pass_rate": rep.PassRate, "flaky_rate": rep.FlakyRate, "p50_ms": rep.P50MS,
		"coverage": rep.Coverage, "notice": UntrustedNotice,
	}, nil
}

type e2eRunArgs struct {
	Repo      string `json:"repo"`
	RunID     int64  `json:"run_id"`
	Attempt   int    `json:"run_attempt"`
	Test      string `json:"test"`
	Framework string `json:"framework"`
	Outcome   string `json:"outcome"`
	Limit     int    `json:"limit"`
}

func (a e2eRunArgs) check() error {
	if err := checkRepo(a.Repo, true); err != nil {
		return err
	}
	if a.RunID <= 0 || a.Attempt < 0 {
		return badArgs("run_id must be a positive run id")
	}
	return nil
}

func checkTestID(id string) error {
	if len(id) != 32 || strings.Trim(id, "0123456789abcdef") != "" {
		return badArgs("test must be the 32 character id of a test")
	}
	return nil
}

func getE2ERun(ctx context.Context, b E2EReader, args json.RawMessage) (any, error) {
	var a e2eRunArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultE2ERows, maxE2ERows)
	if err != nil {
		return nil, err
	}
	rep, err := b.E2ERun(ctx, a.Repo, a.RunID, a.Attempt)
	if err != nil {
		return nil, err
	}
	runs := make([]map[string]any, 0, len(rep.Runs))
	for _, r := range rep.Runs {
		if a.Framework != "" && r.Framework != a.Framework {
			continue
		}
		tests, matched := []e2eTestRow{}, 0
		for _, t := range r.Tests {
			if a.Outcome == "" && (t.Outcome == model.E2EPassed || t.Outcome == model.E2ESkipped) && len(t.FlakyReasons) == 0 {
				continue
			}
			if a.Outcome != "" && string(t.Outcome) != a.Outcome {
				continue
			}
			if matched++; matched <= limit {
				tests = append(tests, e2eTestRowOf(t))
			}
		}
		row := map[string]any{
			"framework": r.Framework, "source": r.Source, "status": r.Status, "limited": r.Limited, "unavailable": r.Unavailable, "duration_ms": r.DurationMS,
			"totals": r.Totals, "shards": r.Shards, "failure_groups": len(r.FailureGroups), "tests": tests, "matched": matched, "truncated": matched > len(tests),
		}
		if specs, total := neverStarted(r.Specs, limit); total > 0 {
			row["never_started"], row["never_started_total"] = specs, total
		}
		if len(r.Carried) > 0 {
			row["carried"], row["ran"] = r.Carried, r.Ran
		}
		runs = append(runs, row)
	}
	out := map[string]any{
		"repo": rep.Repo, "run_id": rep.RunID, "run_attempt": rep.RunAttempt, "runs": runs, "coverage": noteRows(rep.Coverage), "notice": UntrustedNotice,
	}
	addE2ELive(ctx, b, rep, a, limit, out)
	return out, nil
}

type e2eAttemptRow struct {
	Retry       int               `json:"retry"`
	Status      string            `json:"status"`
	StartedAt   *time.Time        `json:"started_at"`
	DurationMS  *int64            `json:"duration_ms"`
	Shard       int               `json:"shard,omitempty"`
	Worker      *int              `json:"worker"`
	FromAttempt int               `json:"from_attempt,omitempty"`
	StepsTotal  int               `json:"steps_total"`
	Media       map[string]int    `json:"media"`
	Untrusted   map[string]string `json:"untrusted"`
}

func e2eAttemptRowOf(at model.E2EAttempt) e2eAttemptRow {
	row := e2eAttemptRow{
		Retry: at.Retry, Status: at.Status, StartedAt: at.StartedAt, DurationMS: at.DurationMS, Shard: at.Shard, Worker: at.Worker, FromAttempt: at.FromAttempt, StepsTotal: len(at.Steps) + at.StepsCut,
		Media: map[string]int{}, Untrusted: map[string]string{},
	}
	for _, m := range at.Media {
		row.Media[m.Kind]++
	}
	if at.Machine != "" {
		row.Untrusted["machine"] = clipText(at.Machine, clipLine)
	}
	if len(at.Errors) > 0 {
		e := at.Errors[0]
		row.Untrusted["error"], row.Untrusted["stack"], row.Untrusted["file"] = clipText(e.Message, clipMessage), clipText(e.Stack, clipMessage), clipText(e.File, clipLine)
	}
	from := 0
	for i, s := range at.Steps {
		if s.Failed {
			from = max(0, i+1-maxE2ESteps)
			break
		}
	}
	var steps strings.Builder
	for i, s := range at.Steps[from:] {
		if i == maxE2ESteps {
			break
		}
		if s.Failed {
			steps.WriteString("FAILED ")
		}
		steps.WriteString(strings.Repeat("  ", min(s.Depth, 8)) + clipText(s.Title, 120) + "\n")
	}
	row.Untrusted["steps"] = steps.String()
	return row
}

func getE2ETest(ctx context.Context, b E2EReader, args json.RawMessage) (any, error) {
	var a e2eRunArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	if err := checkTestID(a.Test); err != nil {
		return nil, err
	}
	d, err := b.E2ETest(ctx, a.Repo, a.RunID, a.Attempt, a.Test)
	if err != nil {
		return nil, err
	}
	attempts := make([]e2eAttemptRow, 0, maxE2EAttempts)
	for _, at := range d.Attempts[:min(len(d.Attempts), maxE2EAttempts)] {
		attempts = append(attempts, e2eAttemptRowOf(at))
	}
	return map[string]any{
		"framework": d.Framework, "source": d.Source, "unavailable": d.Unavailable, "test": e2eTestRowOf(d.Test), "attempts": attempts, "attempts_total": len(d.Attempts), "notice": UntrustedNotice,
	}, nil
}

type e2eResultRow struct {
	RunID      int64            `json:"run_id"`
	RunAttempt int              `json:"run_attempt"`
	SHA        string           `json:"sha"`
	At         time.Time        `json:"at"`
	Outcome    model.E2EOutcome `json:"outcome"`
	DurationMS *int64           `json:"duration_ms"`
	Retries    *int             `json:"retries"`
}

func e2eResultRowOf(r model.E2EResult) e2eResultRow {
	return e2eResultRow{RunID: r.RunID, RunAttempt: r.RunAttempt, SHA: r.SHA, At: r.At, Outcome: r.Outcome, DurationMS: r.DurationMS, Retries: r.Retries}
}

type e2eStatRow struct {
	Repo         string            `json:"repo"`
	Framework    string            `json:"framework"`
	ID           string            `json:"id"`
	Runs         int               `json:"runs"`
	Failed       int               `json:"failed"`
	Flaky        *int              `json:"flaky"`
	MixedCommits int               `json:"mixed_commits"`
	Severity     string            `json:"severity,omitempty"`
	Broken       bool              `json:"broken"`
	Quarantined  bool              `json:"quarantined"`
	P50MS        *int64            `json:"p50_ms"`
	P95MS        *int64            `json:"p95_ms"`
	LastRunID    int64             `json:"last_run_id"`
	LastAttempt  int               `json:"last_run_attempt"`
	LastOutcome  model.E2EOutcome  `json:"last_outcome"`
	Untrusted    map[string]string `json:"untrusted"`
}

func e2eStatRowOf(t model.E2ETestStat) e2eStatRow {
	return e2eStatRow{
		Repo: t.Repo, Framework: t.Framework, ID: t.ID, Runs: t.Runs, Failed: t.Failed, Flaky: t.Flaky, MixedCommits: t.MixedCommits, Severity: t.Severity, Broken: t.Broken,
		Quarantined: t.Quarantined, P50MS: t.P50MS, P95MS: t.P95MS, LastRunID: t.LastRunID, LastAttempt: t.LastAttempt, LastOutcome: t.LastOutcome,
		Untrusted: e2eName(t.Spec, t.Project, t.TitlePath),
	}
}

func getE2EHistory(ctx context.Context, b E2EReader, args json.RawMessage) (any, error) {
	var a e2eRunArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, true); err != nil {
		return nil, err
	}
	if err := checkTestID(a.Test); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultE2ERows, maxE2ERows)
	if err != nil {
		return nil, err
	}
	h, err := b.E2EHistory(ctx, a.Repo, a.Test)
	if err != nil {
		return nil, err
	}
	results := make([]e2eResultRow, 0, min(len(h.Results), limit))
	for _, r := range h.Results[:min(len(h.Results), limit)] {
		results = append(results, e2eResultRowOf(r))
	}
	projects := make([]e2eStatRow, 0, min(len(h.Projects), limit))
	for _, p := range h.Projects[:min(len(h.Projects), limit)] {
		projects = append(projects, e2eStatRowOf(p))
	}
	var first *e2eResultRow
	if h.FirstFailing != nil {
		row := e2eResultRowOf(*h.FirstFailing)
		first = &row
	}
	return map[string]any{
		"repo": h.Repo, "test": e2eStatRowOf(h.Test), "results": results, "first_failing": first, "projects": projects,
		"truncated": h.Truncated || len(h.Results) > len(results), "notice": UntrustedNotice,
	}, nil
}

func init() {
	run := func(extra map[string]any) map[string]any {
		extra["repo"] = prop("string", "Repository as owner/name.")
		extra["run_id"] = prop("integer", "GitHub Actions run id.")
		extra["run_attempt"] = prop("integer", "Run attempt. Default: the latest.")
		return extra
	}
	Register(Spec{
		Name:        "list_e2e_runs",
		Description: "List the runs that left test results, of any stack (Go, pytest, Jest, JUnit, Playwright, Cypress and others), newest first, one row per tool, with totals, missing shards, pass rate and flaky rate. A run attempt counts only what it ran: carried is how many tests kept an earlier result. Reads stored results only. A null number means the report cannot tell, not zero.",
		Schema:      objectSchema(nil, e2eFilterProps(nil)),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata, UIKind: "e2e_runs"},
	}, listE2ERuns)
	Register(Spec{
		Name:        "get_e2e_run",
		Description: "Get the tests of one run, of any stack, one entry per tool: totals, shards that left no report, files that no machine started with the reason, and the failed, flaky and not executed tests, each with whether the failure is new, known or unknown on the base branch, and its quarantine. Set outcome to list other tests. Why they failed is in get_e2e_causes. A rerun has the results of the whole suite: a row with from_attempt is from that earlier attempt of the run, carried counts these, and ran has the totals of this attempt alone. While the run goes, in_progress is true, runs has only the reports that arrived, and live has what each machine sent so far with the failed and flaky tests that no report has yet: never read them as final.",
		Schema: objectSchema([]string{"repo", "run_id"}, run(map[string]any{
			"framework": prop("string", "Only this tool, by the framework of a run, such as go, pytest or playwright."),
			"outcome":   map[string]any{"type": "string", "description": "Only tests with this outcome.", "enum": []string{"passed", "failed", "flaky", "skipped", "not_run"}},
			"limit":     prop("integer", "Maximum tests per tool, 1 to 50. Default 20."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata, UIKind: "e2e_run"},
	}, getE2ERun)
	Register(Spec{
		Name:        "get_e2e_test",
		Description: "Get one test of a run with every attempt: status, times, first error and, for a browser test, the steps up to the failure and how many screenshots, videos and traces exist. from_attempt names the earlier attempt of the run that one is from. Text from CI is under the untrusted key.",
		Schema:      objectSchema([]string{"repo", "run_id", "test"}, run(map[string]any{"test": prop("string", "Test id from get_e2e_run.")})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassDiagnostics, UIKind: "e2e_test"},
	}, getE2ETest)
	Register(Spec{
		Name:        "get_e2e_history",
		Description: "Get the past results of one test, newest first, the first run of its present failing streak, and the same test under each project or browser.",
		Schema: objectSchema([]string{"repo", "test"}, map[string]any{
			"repo":  prop("string", "Repository as owner/name."),
			"test":  prop("string", "Test id from get_e2e_run."),
			"limit": prop("integer", "Maximum results, 1 to 50. Default 20."),
		}),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata, UIKind: "e2e_history"},
	}, getE2EHistory)
}
