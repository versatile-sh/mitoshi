package model

import (
	"errors"
	"time"
)

// Failure kinds assigned by the diagnosis.
const (
	FailTest       = "test"
	FailLint       = "lint"
	FailBuild      = "build"
	FailTimeout    = "timeout"
	FailCancelled  = "cancelled"
	FailInfra      = "infra"
	FailDependency = "dependency"
	FailPermission = "permission"
	FailGate       = "gate"
	FailUnknown    = "unknown"
)

// Delivery issue kinds.
const (
	DeliveryWebhookFailed  = "webhook_failed"
	DeliveryWebhookMissing = "webhook_missing"
	DeliveryRunnerOffline  = "runner_offline"
	DeliveryQueuedTooLong  = "queued_too_long"
	DeliveryRateLimited    = "rate_limited"
)

// Failure is one diagnosed reason a job failed; JobIDs lists the jobs an identical failure collapsed from and Upstream the failures that came before it: those a gate reports, those of an earlier step and those of the jobs its job waited for.
// Rule is the check of a linter that found it, when its line names one; Title, Rule, Test, File, Message and Excerpt come from CI output and are untrusted text.
type Failure struct {
	ID           string   `json:"id"`
	JobID        int64    `json:"job_id"`
	StepNumber   int      `json:"step_number,omitempty"`
	Kind         string   `json:"kind"`
	Tool         string   `json:"tool,omitempty"`
	Rule         string   `json:"rule,omitempty"`
	Title        string   `json:"title"`
	Test         string   `json:"test,omitempty"`
	File         string   `json:"file,omitempty"`
	Line         int      `json:"line,omitempty"`
	Message      string   `json:"message"`
	Excerpt      []string `json:"excerpt"`
	LogLine      int      `json:"log_line,omitempty"`
	FirstSeenRun int64    `json:"first_seen_run,omitempty"`
	Flaky        bool     `json:"flaky,omitempty"`
	Quarantined  bool     `json:"quarantined,omitempty"`
	Hint         string   `json:"hint"`
	JobIDs       []int64  `json:"job_ids,omitempty"`
	Count        int      `json:"count,omitempty"`
	Upstream     []string `json:"upstream,omitempty"`
}

// Annotation is one check-run annotation of a job.
type Annotation struct {
	JobID     int64  `json:"job_id"`
	Level     string `json:"level"`
	Path      string `json:"path,omitempty"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	Title     string `json:"title,omitempty"`
	Message   string `json:"message"`
	URL       string `json:"url,omitempty"`
}

// DeliveryIssue is a problem between GitHub and this tool: a failed webhook delivery or a gap inferred from timing.
type DeliveryIssue struct {
	Kind       string    `json:"kind"`
	Detail     string    `json:"detail"`
	At         time.Time `json:"at"`
	DeliveryID string    `json:"delivery_id,omitempty"`
	Inferred   bool      `json:"inferred,omitempty"`
}

// Diagnosis is the answer of GET /api/run/diagnosis; every slice is non-nil when encoded.
// Partial is true when the log or the annotations of a failed job could not be read, for callers that keep the diagnosis.
type Diagnosis struct {
	Failures    []Failure       `json:"failures"`
	Annotations []Annotation    `json:"annotations"`
	Delivery    []DeliveryIssue `json:"delivery"`
	Partial     bool            `json:"-"`
	Freshness
}

// CheckSuite is the part of a GitHub check suite the delivery heuristics read.
type CheckSuite struct {
	ID        int64     `json:"id"`
	App       string    `json:"app"`
	Status    string    `json:"status"`
	RunCount  int       `json:"run_count"`
	CreatedAt time.Time `json:"created_at"`
}

// JobLog is the plain text of one job log, possibly cut to its tail; SkippedLines counts the lines dropped from the head.
type JobLog struct {
	Text         string `json:"-"`
	SkippedLines int    `json:"skipped_lines,omitempty"`
	Truncated    bool   `json:"truncated,omitempty"`
}

// Errors of a log read.
var (
	ErrLogNotReady = errors.New("job log not ready")
	ErrLogGone     = errors.New("job log not found or expired")
)
