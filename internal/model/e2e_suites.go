package model

import "time"

// E2ESuiteStat ranks what one stack did in one repository over the window; rates are shares of its runs and FlakyRate is nil when no run could tell.
// Tests is the size of its newest whole run, nil when every run misses a part of its report.
type E2ESuiteStat struct {
	Repo        string     `json:"repo"`
	Framework   string     `json:"framework"`
	Runs        int        `json:"runs"`
	Failed      int        `json:"failed"`
	Flaky       *int       `json:"flaky"`
	FailureRate float64    `json:"failure_rate"`
	FlakyRate   *float64   `json:"flaky_rate"`
	P50MS       *int64     `json:"p50_ms"`
	P95MS       *int64     `json:"p95_ms"`
	Tests       *int       `json:"tests"`
	LastOutcome E2EOutcome `json:"last_outcome"`
	LastAt      time.Time  `json:"last_at"`
	LastRunID   int64      `json:"last_run_id"`
	LastAttempt int        `json:"last_run_attempt"`
}

// E2ESuites is the answer of GET /api/e2e/suites.
type E2ESuites struct {
	Suites   []E2ESuiteStat `json:"suites"`
	Total    int            `json:"total"`
	Coverage E2ECoverage    `json:"coverage"`
	Next     string         `json:"next,omitempty"`
}
