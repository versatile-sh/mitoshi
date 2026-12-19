package model

import "time"

// QueueGroup is the queue wait and execution time of the jobs that ran on one runner label; every duration is seconds.
type QueueGroup struct {
	Label    string  `json:"label"`
	Kind     string  `json:"kind"`
	Jobs     int     `json:"jobs"`
	WaitP50S float64 `json:"wait_p50_s"`
	WaitP95S float64 `json:"wait_p95_s"`
	WaitMaxS float64 `json:"wait_max_s"`
	ExecP50S float64 `json:"exec_p50_s"`
	ExecP95S float64 `json:"exec_p95_s"`
}

// QueueRepo is the queue wait of the started jobs of one repository.
type QueueRepo struct {
	Repo     string  `json:"repo"`
	Jobs     int     `json:"jobs"`
	WaitP50S float64 `json:"wait_p50_s"`
	WaitP95S float64 `json:"wait_p95_s"`
	WaitMaxS float64 `json:"wait_max_s"`
}

// SaturationSeries is the peak of concurrent running and waiting jobs of one runner label in each bucket of the window.
type SaturationSeries struct {
	Label       string `json:"label"`
	Kind        string `json:"kind"`
	PeakRunning int    `json:"peak_running"`
	PeakWaiting int    `json:"peak_waiting"`
	Running     []int  `json:"running"`
	Waiting     []int  `json:"waiting"`
}

// Saturation is concurrency over time per runner label; RunnersOnline is null because the runner inventory is not read.
type Saturation struct {
	Since         time.Time          `json:"since"`
	Until         time.Time          `json:"until"`
	BucketS       float64            `json:"bucket_s"`
	Series        []SaturationSeries `json:"series"`
	RunnersOnline *int               `json:"runners_online"`
}

// QueueSkips counts jobs left out of the percentiles: never started, or with timestamps that cannot be trusted.
type QueueSkips struct {
	Unstarted int `json:"unstarted"`
	Invalid   int `json:"invalid"`
}

// QueueReport is the answer of GET /api/queue.
type QueueReport struct {
	Labels     []QueueGroup  `json:"labels"`
	Repos      []QueueRepo   `json:"repos"`
	Saturation Saturation    `json:"saturation"`
	Skipped    QueueSkips    `json:"skipped"`
	Coverage   StatsCoverage `json:"coverage"`
}
