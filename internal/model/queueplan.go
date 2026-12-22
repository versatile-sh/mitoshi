package model

import "time"

// QueuePlan is the answer of GET /api/queue/plan. ReplayedSince is the time from which every listed run was read, so that the replay misses none of the demand after it.
type QueuePlan struct {
	Heat          QueueHeat       `json:"heat"`
	Capacity      []QueueCapacity `json:"capacity"`
	ReplayedSince time.Time       `json:"replayed_since"`
	Runners       QueueRunners    `json:"runners"`
	Coverage      StatsCoverage   `json:"coverage"`
	Reads         ReadState       `json:"reads"`
}

// QueueHeat is the wait for a runner by weekday, Monday first, and hour, shifted from UTC by OffsetMin minutes. A cell without a job is null.
type QueueHeat struct {
	OffsetMin int          `json:"offset_min"`
	Jobs      [][]int      `json:"jobs"`
	P50S      [][]*float64 `json:"p50_s"`
	P95S      [][]*float64 `json:"p95_s"`
}

// QueuePoint is the wait the replayed jobs would have had with that many runners.
type QueuePoint struct {
	Runners  int     `json:"runners"`
	WaitP50S float64 `json:"wait_p50_s"`
	WaitP95S float64 `json:"wait_p95_s"`
}

// QueueCapacity is what more or fewer runners of one label would have done to the wait of its jobs, replayed in the order they came. StartS is the wait that remains with a runner free.
// Now is how many runners it has: those online, or for a hosted label the most seen running while a job waited; null when neither is known. ReplayP95S is the replayed wait at Now.
type QueueCapacity struct {
	Label       string       `json:"label"`
	Kind        string       `json:"kind"`
	Jobs        int          `json:"jobs"`
	Now         *int         `json:"now"`
	NowSource   string       `json:"now_source,omitempty"`
	StartS      float64      `json:"start_s"`
	MeasuredS   float64      `json:"measured_p95_s"`
	ReplayP95S  *float64     `json:"replay_p95_s"`
	BusiestJobs int          `json:"busiest_jobs"`
	Curve       []QueuePoint `json:"curve"`
	AtLeast     bool         `json:"at_least"`
}

// Sources of QueueCapacity.Now.
const (
	CapacityOnline = "online"
	CapacitySeen   = "seen"
)
