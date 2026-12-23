package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxFailures     = 20
	maxExcerpt      = 15
	maxInsightRows  = 100
	defaultInsights = 25
	defaultTrend    = 30
	maxTrend        = 100
	defaultLogLines = 50
	maxLogLines     = 200
	maxChecks       = 100
	maxRuns         = 100
	maxQueryChars   = 512
	clipLine        = 400
	clipMessage     = 600
	defaultWindow   = "7d"
)

// DiagnosisReader loads one run with the failures of its failed jobs in Diagnosis.
type DiagnosisReader interface {
	RunDiagnosis(ctx context.Context, url string) (model.RunView, error)
}

// InsightsReader aggregates findings over a window, for one repository or every readable one when repo is empty.
type InsightsReader interface {
	Insights(ctx context.Context, repo, since, until string) (model.FindingsReport, error)
}

// TrendReader returns the completed runs of a repository, optionally of one workflow, oldest first.
type TrendReader interface {
	Trend(ctx context.Context, repo, workflow string, limit int, since, until string) ([]model.TrendPoint, error)
}

// QueueReader reads waiting time and saturation over a window, for one repository or every readable one when repo is empty.
type QueueReader interface {
	Queue(ctx context.Context, repo, since, until string) (model.QueueReport, error)
}

// LogSearcher searches the job logs the server holds, with the semantics and limits of GET /api/logs.
type LogSearcher interface {
	SearchLogs(ctx context.Context, repo, query string, limit int, since, until string) (model.LogSearch, error)
}

// PRReader loads one pull request with its checks.
type PRReader interface {
	PullRequest(ctx context.Context, repo string, number int) (model.PRDetail, error)
}

var windowProps = map[string]any{
	"since": prop("string", "Start of the window: a span such as 24h or 7d, or an RFC3339 time."),
	"until": prop("string", "End of the window: a span such as 24h or 7d, or an RFC3339 time."),
}

func withWindow(props map[string]any) map[string]any {
	for k, v := range windowProps {
		props[k] = v
	}
	return props
}

func init() {
	Register(Spec{
		Name:        "get_diagnosis",
		Description: "Get the failures of the failed jobs of one run: kind, location, log excerpt, flaky mark and hint. Text from CI is under the untrusted key of each failure.",
		Schema:      urlSchema("url", "GitHub Actions run URL."),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassDiagnostics, UIKind: "diagnosis"},
	}, getDiagnosis)
	Register(Spec{
		Name:        "get_insights",
		Description: "Get the findings aggregated over a time window, grouped by detector, workflow and target, with savings per week and trend. Optional repository; default window 7d.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo":  prop("string", "Repository as owner/name. Default: every repository you can read."),
			"limit": prop("integer", "Maximum groups to return, 1 to 100. Default 25."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassFindings, UIKind: "insight"},
	}, getInsights)
	Register(Spec{
		Name:        "get_trend",
		Description: "Get the duration series of a repository's completed runs, oldest first, optionally of one workflow or of one job.",
		Schema: objectSchema([]string{"repo"}, withWindow(map[string]any{
			"repo":     prop("string", "Repository as owner/name."),
			"workflow": prop("string", "Only runs of this workflow file name or id."),
			"job":      prop("string", "Series of this job's duration instead of the run's."),
			"limit":    prop("integer", "Maximum runs, 1 to 100. Default 30."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata, UIKind: "trend_series"},
	}, getTrend)
	Register(Spec{
		Name:        "get_queue",
		Description: "Get how long jobs waited for a runner and how long they ran, per runner label and per repository: the usual time (p50) and what the slowest 5% reach (p95), plus concurrent running and waiting jobs from saturation.since on, when no run of the window is missing any more. Optional repository; default window 7d. Runner labels come from workflow files and are under the untrusted key.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo": prop("string", "Repository as owner/name. Default: every repository you can read."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getQueue)
	Register(Spec{
		Name:        "search_logs",
		Description: "Search the job logs the server holds. Query terms are words, quoted phrases, -negation and field:value for repo, workflow, job, step, level and run. Lines are capped and come under the untrusted key.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"query": map[string]any{"type": "string", "description": "Search query, up to 512 characters.", "maxLength": maxQueryChars},
			"repo":  prop("string", "Only this repository, as owner/name."),
			"limit": prop("integer", "Maximum lines, 1 to 200. Default 50."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassLogExcerpts, UIKind: "log_hits"},
	}, searchLogs)
	Register(Spec{
		Name:        "get_pr",
		Description: "Get one pull request with its checks and the runs behind them.",
		Schema: objectSchema([]string{"repo", "number"}, map[string]any{
			"repo":   prop("string", "Repository as owner/name."),
			"number": prop("integer", "Pull request number."),
		}),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata, UIKind: "pr_checks"},
	}, getPR)
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func clipAll(in []string, lines, width int) []string {
	out := make([]string, 0, min(len(in), lines))
	for _, l := range in {
		if len(out) == lines {
			break
		}
		out = append(out, clipText(l, width))
	}
	return out
}

func checkRepo(repo string, required bool) error {
	if repo == "" && !required {
		return nil
	}
	if !validRepo(repo) {
		return badArgs("repo must look like owner/name")
	}
	return nil
}

func checkLimit(n, def, max int) (int, error) {
	switch {
	case n == 0:
		return def, nil
	case n < 0 || n > max:
		return 0, badArgs("limit must be between 1 and %d", max)
	}
	return n, nil
}

type failureRow struct {
	ID           string         `json:"id"`
	JobID        int64          `json:"job_id"`
	JobURL       string         `json:"job_url,omitempty"`
	StepNumber   int            `json:"step_number,omitempty"`
	Kind         string         `json:"kind"`
	Line         int            `json:"line,omitempty"`
	LogLine      int            `json:"log_line,omitempty"`
	FirstSeenRun int64          `json:"first_seen_run,omitempty"`
	Flaky        bool           `json:"flaky,omitempty"`
	Quarantined  bool           `json:"quarantined,omitempty"`
	Count        int            `json:"count,omitempty"`
	Untrusted    map[string]any `json:"untrusted"`
}

func getDiagnosis(ctx context.Context, b DiagnosisReader, args json.RawMessage) (any, error) {
	var a struct {
		URL string `json:"url"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := requireURL("url", a.URL); err != nil {
		return nil, err
	}
	v, err := b.RunDiagnosis(ctx, a.URL)
	if err != nil {
		return nil, err
	}
	d := model.Diagnosis{}
	if v.Diagnosis != nil {
		d = *v.Diagnosis
	}
	jobs := make(map[int64]model.JobView, len(v.Jobs))
	for _, j := range v.Jobs {
		jobs[j.ID] = j
	}
	rows := make([]failureRow, 0, min(len(d.Failures), maxFailures))
	for _, f := range d.Failures {
		if len(rows) == maxFailures {
			break
		}
		job := jobs[f.JobID]
		rows = append(rows, failureRow{
			ID: f.ID, JobID: f.JobID, JobURL: job.URL, StepNumber: f.StepNumber, Kind: f.Kind, Line: f.Line, LogLine: f.LogLine,
			FirstSeenRun: f.FirstSeenRun, Flaky: f.Flaky, Quarantined: f.Quarantined, Count: f.Count,
			Untrusted: map[string]any{
				"job": clipText(job.Name, clipLine), "step": clipText(stepName(job, f.StepNumber), clipLine),
				"title": clipText(f.Title, clipLine), "tool": clipText(f.Tool, clipLine), "test": clipText(f.Test, clipLine), "file": clipText(f.File, clipLine),
				"message": clipText(f.Message, clipMessage), "hint": clipText(f.Hint, clipMessage), "excerpt": clipAll(f.Excerpt, maxExcerpt, clipLine),
				"upstream": clipAll(f.Upstream, maxExcerpt, clipLine),
			},
		})
	}
	out := map[string]any{
		"run":            diagnosedRun{RunRef: v.Run.RunRef, Status: v.Run.Status, Conclusion: v.Run.Conclusion, URL: v.Run.URL},
		"failures":       rows,
		"failures_total": len(d.Failures),
		"truncated":      len(d.Failures) > len(rows),
		"annotations":    len(d.Annotations),
		"notice":         UntrustedNotice,
	}
	if v.Late || d.Partial {
		out["incomplete"] = "The log of a failed job is not ready yet or was not read in time, so a failure may be missing here. Ask again in half a minute."
	}
	return out, nil
}

type diagnosedRun struct {
	model.RunRef
	Status     model.Status     `json:"status,omitempty"`
	Conclusion model.Conclusion `json:"conclusion,omitempty"`
	URL        string           `json:"url,omitempty"`
}

func stepName(j model.JobView, number int) string {
	for _, s := range j.StepViews {
		if s.Number == number {
			return s.Name
		}
	}
	return ""
}

type groupRow struct {
	Detector   string            `json:"detector"`
	Repo       string            `json:"repo"`
	Severity   string            `json:"severity"`
	Confidence string            `json:"confidence"`
	Count      int               `json:"count"`
	Runs       int               `json:"runs"`
	SavingS    float64           `json:"saving_s"`
	SavingUSD  float64           `json:"saving_usd"`
	PerWeekS   *float64          `json:"per_week_s"`
	PerWeekUSD *float64          `json:"per_week_usd"`
	BasisDays  float64           `json:"basis_days"`
	FirstSeen  time.Time         `json:"first_seen"`
	LastSeen   time.Time         `json:"last_seen"`
	Trend      string            `json:"trend"`
	Worst      model.FindingRun  `json:"worst"`
	Untrusted  map[string]string `json:"untrusted"`
}

func getInsights(ctx context.Context, b InsightsReader, args json.RawMessage) (any, error) {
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
	limit, err := checkLimit(a.Limit, defaultInsights, maxInsightRows)
	if err != nil {
		return nil, err
	}
	if a.Since == "" {
		a.Since = defaultWindow
	}
	rep, err := b.Insights(ctx, a.Repo, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	rows := make([]groupRow, 0, min(len(rep.Groups), limit))
	for _, g := range rep.Groups {
		if len(rows) == limit {
			break
		}
		rows = append(rows, groupRow{
			Detector: g.Detector, Repo: g.Repo, Severity: g.Severity, Confidence: g.Confidence, Count: g.Count, Runs: g.Runs,
			SavingS: g.SavingS, SavingUSD: g.SavingUSD, PerWeekS: g.PerWeekS, PerWeekUSD: g.PerWeekUSD, BasisDays: g.BasisDays,
			FirstSeen: g.FirstSeen, LastSeen: g.LastSeen, Trend: g.Trend, Worst: g.Worst,
			Untrusted: map[string]string{"target": clipText(g.Target, clipLine), "workflow": clipText(g.Workflow, clipLine), "title": clipText(g.Title, clipLine)},
		})
	}
	return map[string]any{
		"groups":    rows,
		"total":     len(rep.Groups),
		"truncated": len(rep.Groups) > len(rows),
		"totals":    rep.Totals,
		"coverage":  rep.Coverage,
		"analysed":  rep.Coverage.RunsAnalysed,
		"notice":    UntrustedNotice,
	}, nil
}

type queueLabelRow struct {
	Kind      string            `json:"kind"`
	Jobs      int               `json:"jobs"`
	WaitP50S  float64           `json:"wait_p50_s"`
	WaitP95S  float64           `json:"wait_p95_s"`
	WaitMaxS  float64           `json:"wait_max_s"`
	ExecP50S  float64           `json:"exec_p50_s"`
	ExecP95S  float64           `json:"exec_p95_s"`
	Untrusted map[string]string `json:"untrusted"`
}

type queueSeriesRow struct {
	Kind        string            `json:"kind"`
	PeakRunning int               `json:"peak_running"`
	PeakWaiting int               `json:"peak_waiting"`
	Online      *int              `json:"runners_online"`
	Busy        *int              `json:"runners_busy"`
	Untrusted   map[string]string `json:"untrusted"`
}

func getQueue(ctx context.Context, b QueueReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo  string `json:"repo"`
		Since string `json:"since"`
		Until string `json:"until"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, false); err != nil {
		return nil, err
	}
	if a.Since == "" {
		a.Since = defaultWindow
	}
	rep, err := b.Queue(ctx, a.Repo, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	labels := make([]queueLabelRow, 0, min(len(rep.Labels), maxInsightRows))
	for _, g := range rep.Labels {
		if len(labels) == maxInsightRows {
			break
		}
		labels = append(labels, queueLabelRow{
			Kind: g.Kind, Jobs: g.Jobs, WaitP50S: g.WaitP50S, WaitP95S: g.WaitP95S, WaitMaxS: g.WaitMaxS, ExecP50S: g.ExecP50S, ExecP95S: g.ExecP95S,
			Untrusted: map[string]string{"label": clipText(g.Label, clipLine)},
		})
	}
	repos := rep.Repos[:min(len(rep.Repos), maxInsightRows)]
	series := make([]queueSeriesRow, 0, len(rep.Saturation.Series))
	for _, s := range rep.Saturation.Series {
		series = append(series, queueSeriesRow{Kind: s.Kind, PeakRunning: s.PeakRunning, PeakWaiting: s.PeakWaiting, Online: s.RunnersOnline, Busy: s.RunnersBusy, Untrusted: map[string]string{"label": clipText(s.Label, clipLine)}})
	}
	return map[string]any{
		"labels":       labels,
		"repos":        repos,
		"saturation":   map[string]any{"since": rep.Saturation.Since, "until": rep.Saturation.Until, "bucket_s": rep.Saturation.BucketS, "series": series, "runners_online": rep.Saturation.RunnersOnline},
		"skipped":      rep.Skipped,
		"runners":      rep.Runners,
		"reads":        rep.Reads,
		"coverage":     rep.Coverage,
		"labels_total": len(rep.Labels),
		"repos_total":  len(rep.Repos),
		"truncated":    len(rep.Labels) > len(labels) || len(rep.Repos) > len(repos),
		"notice":       UntrustedNotice,
	}, nil
}

type trendRow struct {
	RunID      int64            `json:"run_id"`
	CreatedAt  time.Time        `json:"created_at"`
	Conclusion model.Conclusion `json:"conclusion"`
	DurationS  float64          `json:"duration_s"`
}

func getTrend(ctx context.Context, b TrendReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo     string `json:"repo"`
		Workflow string `json:"workflow"`
		Job      string `json:"job"`
		Limit    int    `json:"limit"`
		Since    string `json:"since"`
		Until    string `json:"until"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, true); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultTrend, maxTrend)
	if err != nil {
		return nil, err
	}
	points, err := b.Trend(ctx, a.Repo, a.Workflow, limit, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	rows := make([]trendRow, 0, len(points))
	values := make([]float64, 0, len(points))
	for _, p := range points {
		s := p.DurationS
		if a.Job != "" {
			js, ok := p.Jobs[a.Job]
			if !ok {
				continue
			}
			s = js
		}
		rows = append(rows, trendRow{RunID: p.RunID, CreatedAt: p.CreatedAt, Conclusion: p.Conclusion, DurationS: s})
		values = append(values, s)
	}
	label := a.Repo + " run duration (s)"
	if a.Job != "" {
		label = a.Repo + " job duration (s)"
	}
	return map[string]any{
		"repo":      a.Repo,
		"label":     label,
		"values":    values,
		"points":    rows,
		"fetched":   len(points),
		"returned":  len(rows),
		"untrusted": map[string]string{"workflow": clipText(a.Workflow, clipLine), "job": clipText(a.Job, clipLine)},
		"notice":    UntrustedNotice,
	}, nil
}

type logRow struct {
	T         time.Time         `json:"t"`
	Repo      string            `json:"repo"`
	RunID     int64             `json:"run_id"`
	Attempt   int               `json:"attempt"`
	JobID     int64             `json:"job_id"`
	Level     string            `json:"level"`
	Untrusted map[string]string `json:"untrusted"`
}

func searchLogs(ctx context.Context, b LogSearcher, args json.RawMessage) (any, error) {
	var a struct {
		Query string `json:"query"`
		Repo  string `json:"repo"`
		Limit int    `json:"limit"`
		Since string `json:"since"`
		Until string `json:"until"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, false); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(a.Query) > maxQueryChars {
		return nil, badArgs("query is too long")
	}
	limit, err := checkLimit(a.Limit, defaultLogLines, maxLogLines)
	if err != nil {
		return nil, err
	}
	res, err := b.SearchLogs(ctx, a.Repo, strings.TrimSpace(a.Query), limit, a.Since, a.Until)
	if err != nil {
		return nil, err
	}
	rows := make([]logRow, 0, min(len(res.Lines), limit))
	for _, l := range res.Lines {
		if len(rows) == limit {
			break
		}
		rows = append(rows, logRow{
			T: l.T, Repo: l.Repo, RunID: l.RunID, Attempt: l.Attempt, JobID: l.JobID, Level: l.Level,
			Untrusted: map[string]string{
				"workflow": clipText(l.Workflow, clipLine), "job": clipText(l.Job, clipLine), "step": clipText(l.Step, clipLine), "text": clipText(l.Text, clipLine),
			},
		})
	}
	return map[string]any{
		"lines":    rows,
		"total":    res.Total,
		"returned": len(rows),
		"coverage": res.Coverage,
		"notice":   UntrustedNotice,
	}, nil
}

type checkRow struct {
	ID               int64             `json:"id"`
	Status           model.Status      `json:"status"`
	Conclusion       model.Conclusion  `json:"conclusion,omitempty"`
	DurationS        float64           `json:"duration_s"`
	RunID            int64             `json:"run_id,omitempty"`
	JobID            int64             `json:"job_id,omitempty"`
	Required         bool              `json:"required"`
	AnnotationsCount int               `json:"annotations_count"`
	Untrusted        map[string]string `json:"untrusted"`
}

func getPR(ctx context.Context, b PRReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo   string `json:"repo"`
		Number int    `json:"number"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, true); err != nil {
		return nil, err
	}
	if a.Number <= 0 {
		return nil, badArgs("number must be a positive integer")
	}
	d, err := b.PullRequest(ctx, a.Repo, a.Number)
	if err != nil {
		return nil, err
	}
	checks := make([]checkRow, 0, min(len(d.Checks), maxChecks))
	for _, c := range d.Checks {
		if len(checks) == maxChecks {
			break
		}
		checks = append(checks, checkRow{
			ID: c.ID, Status: c.Status, Conclusion: c.Conclusion, DurationS: c.DurationS, RunID: c.RunID, JobID: c.JobID,
			Required: c.Required, AnnotationsCount: c.AnnotationsCount,
			Untrusted: map[string]string{"name": clipText(c.Name, clipLine), "app": clipText(c.App, clipLine)},
		})
	}
	runs := make([]map[string]any, 0, min(len(d.Runs), maxRuns))
	for _, r := range d.Runs {
		if len(runs) == maxRuns {
			break
		}
		runs = append(runs, map[string]any{"run_id": r.ID, "attempt": r.Attempt, "status": r.Status, "conclusion": r.Conclusion})
	}
	pr := d.PR
	return map[string]any{
		"pr": map[string]any{
			"repo": pr.Repo, "number": pr.Number, "state": pr.State, "draft": pr.Draft, "url": pr.URL,
			"updated_at": pr.UpdatedAt, "head_sha": pr.HeadSHA, "checks": pr.Checks,
		},
		"checks":         checks,
		"checks_total":   len(d.Checks),
		"truncated":      len(d.Checks) > len(checks),
		"runs":           runs,
		"runs_total":     len(d.Runs),
		"runs_truncated": len(d.Runs) > len(runs),
		"untrusted": map[string]string{
			"title": clipText(pr.Title, clipLine), "author": clipText(pr.Author, clipLine), "branch": clipText(pr.Branch, clipLine), "base": clipText(pr.Base, clipLine),
		},
		"notice": UntrustedNotice,
	}, nil
}
