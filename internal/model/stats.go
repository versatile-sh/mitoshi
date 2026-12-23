package model

// JobStat summarizes one job of a workflow across the analysed runs; matrix and shard expansions count as runs of the same job.
// Runs counts executed jobs (skipped ones are left out), Failed counts failure and timed_out; the times are seconds, P50S and P95S of the jobs that passed or failed.
type JobStat struct {
	Repo      string  `json:"repo"`
	Workflow  string  `json:"workflow"`
	Job       string  `json:"job"`
	Runs      int     `json:"runs"`
	Failed    int     `json:"failed"`
	Cancelled int     `json:"cancelled"`
	P50S      float64 `json:"p50_s"`
	P95S      float64 `json:"p95_s"`
	QueueP50S float64 `json:"queue_p50_s"`
	BilledMin int     `json:"billed_min"`
}

// RunnerStat summarizes the started jobs of one runner class and OS; CostUSD is null when nothing could be priced.
type RunnerStat struct {
	Runner    string   `json:"runner"`
	OS        string   `json:"os"`
	Jobs      int      `json:"jobs"`
	RunnerS   float64  `json:"runner_s"`
	BilledMin int      `json:"billed_min"`
	CostUSD   *float64 `json:"cost_usd"`
	QueueP50S float64  `json:"queue_p50_s"`
}

// StatsCoverage says how many runs fed a stats report: considered by the scan, analysed, failed to load, and still loading in the background (Pending).
type StatsCoverage struct {
	RunsConsidered int  `json:"runs_considered"`
	RunsAnalysed   int  `json:"runs_analysed"`
	RunsFailed     int  `json:"runs_failed"`
	Truncated      bool `json:"truncated"`
	Pending        int  `json:"pending,omitempty"`
}

// StatsReport is the answer of GET /api/stats: jobs slowest first and runners by machine time.
type StatsReport struct {
	Jobs     []JobStat     `json:"jobs"`
	Runners  []RunnerStat  `json:"runners"`
	Coverage StatsCoverage `json:"coverage"`
}
