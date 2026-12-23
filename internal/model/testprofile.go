package model

import "time"

// TestProfileRow is one test ranked in a profile; times are seconds over the analysed runs.
// RegressionPct is the latest time over the median of the earlier runs minus one, zero when there are too few runs.
type TestProfileRow struct {
	Repo          string  `json:"repo"`
	Pkg           string  `json:"pkg"`
	Name          string  `json:"name"`
	Runs          int     `json:"runs"`
	Failed        int     `json:"failed"`
	P50S          float64 `json:"p50_s"`
	P95S          float64 `json:"p95_s"`
	MeanS         float64 `json:"mean_s"`
	TotalS        float64 `json:"total_s"`
	CV            float64 `json:"cv"`
	LatestS       float64 `json:"latest_s"`
	RegressionPct float64 `json:"regression_pct"`
}

// PackageShare is how much of the measured test time one package took.
type PackageShare struct {
	Repo   string  `json:"repo,omitempty"`
	Pkg    string  `json:"pkg"`
	TotalS float64 `json:"total_s"`
	Share  float64 `json:"share"`
	Tests  int     `json:"tests"`
}

// TestProfile is the answer of GET /api/tests/profile, built from the stored per-test results of the latest runs.
type TestProfile struct {
	Runs        int              `json:"runs"`
	Tests       int              `json:"tests"`
	TotalS      float64          `json:"total_s"`
	Slowest     []TestProfileRow `json:"slowest"`
	Variable    []TestProfileRow `json:"variable"`
	Regressions []TestProfileRow `json:"regressions"`
	Failing     []TestProfileRow `json:"failing"`
	Packages    []PackageShare   `json:"packages"`
}

// RunName is what a run is called, the workflow and its number, with the commit it ran on; it is empty for a run that is not stored.
type RunName struct {
	RunNumber int    `json:"run_number,omitempty"`
	Workflow  string `json:"workflow,omitempty"`
	Branch    string `json:"branch,omitempty"`
	SHA       string `json:"sha,omitempty"`
}

// TestHistoryPoint is one run of a test in its history, oldest first.
type TestHistoryPoint struct {
	RunID   int64 `json:"run_id"`
	Attempt int   `json:"attempt"`
	RunName
	DurationS float64   `json:"duration_s"`
	Outcome   string    `json:"outcome"`
	At        time.Time `json:"at"`
}
