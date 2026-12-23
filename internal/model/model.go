// Package model holds the CI-neutral types every other package of mitoshi shares.
// It has no dependencies beyond the standard library and never talks to a provider.
package model

import "time"

// Status is the lifecycle state of a run, job or step, normalized across providers.
type Status string

// Status values shared by runs, jobs and steps.
const (
	StatusQueued     Status = "queued"
	StatusWaiting    Status = "waiting"
	StatusInProgress Status = "in_progress"
	StatusCompleted  Status = "completed"
	StatusPending    Status = "pending"
)

// Stage orders the states by how far the work is: 0 while it waits, 1 while it runs, 2 once it is over.
func (s Status) Stage() int {
	switch s {
	case StatusCompleted:
		return 2
	case StatusInProgress:
		return 1
	}
	return 0
}

// Conclusion is the final outcome of a completed run, job or step; empty while it runs.
type Conclusion string

// Conclusion values shared by runs, jobs and steps.
const (
	ConclusionSuccess   Conclusion = "success"
	ConclusionFailure   Conclusion = "failure"
	ConclusionCancelled Conclusion = "cancelled"
	ConclusionSkipped   Conclusion = "skipped"
	ConclusionTimedOut  Conclusion = "timed_out"
	ConclusionNeutral   Conclusion = "neutral"

	// ConclusionActionRequired is what a run says while it waits for a person to approve it.
	ConclusionActionRequired Conclusion = "action_required"
)

// Failed reports whether the work ended red on its own: it failed or ran into its time limit.
func (c Conclusion) Failed() bool { return c == ConclusionFailure || c == ConclusionTimedOut }

// RunRef identifies one attempt of one run at one provider.
type RunRef struct {
	Provider string `json:"provider"`
	Repo     string `json:"repo"`
	ID       int64  `json:"id"`
	Attempt  int    `json:"attempt"`
}

// Run is one attempt of a workflow run with its jobs, as last observed.
type Run struct {
	RunRef
	Number       int        `json:"number,omitempty"`
	Workflow     string     `json:"workflow"`
	WorkflowPath string     `json:"workflow_path,omitempty"`
	Event        string     `json:"event,omitempty"`
	Branch       string     `json:"branch,omitempty"`
	SHA          string     `json:"sha,omitempty"`
	Title        string     `json:"title,omitempty"`
	Actor        string     `json:"actor,omitempty"`
	URL          string     `json:"url,omitempty"`
	Status       Status     `json:"status"`
	Conclusion   Conclusion `json:"conclusion,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	UpdatedAt    time.Time  `json:"updated_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	Jobs         []Job      `json:"jobs,omitempty"`
	ObservedAt   time.Time  `json:"observed_at"`
	// Earlier is the attempts before this one, oldest first, when a sum over runs asked for them.
	Earlier []Run `json:"-"`
}

// Over reports whether the attempt cannot change any more: it is completed, and not only waiting for an approval.
func (r Run) Over() bool {
	return r.Status == StatusCompleted && r.Conclusion != ConclusionActionRequired
}

// Job is one job of a run; Group and Index describe its place in a matrix or shard set.
type Job struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	Group          string     `json:"group,omitempty"`
	Index          int        `json:"index,omitempty"`
	Status         Status     `json:"status"`
	Conclusion     Conclusion `json:"conclusion,omitempty"`
	Labels         []string   `json:"labels,omitempty"`
	RunnerName     string     `json:"runner_name,omitempty"`
	RunnerGroup    string     `json:"runner_group,omitempty"`
	OS             string     `json:"os,omitempty"`
	Needs          []string   `json:"needs,omitempty"`
	TimeoutMinutes int        `json:"timeout_minutes,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	Steps          []Step     `json:"steps,omitempty"`
	URL            string     `json:"url,omitempty"`
	// Kept marks a job that an earlier attempt ran and this one only lists again: it took no time and no machine here.
	Kept bool `json:"kept,omitempty"`
}

// Step is one step of a job.
type Step struct {
	Number      int        `json:"number"`
	Name        string     `json:"name"`
	Status      Status     `json:"status"`
	Conclusion  Conclusion `json:"conclusion,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// Sample is one reading of the runner taken by the sampler; a negative value means not available.
// CPU fields are percent of the whole machine (0-100), memory in bytes, rates in bytes per second, PSI in percent.
// Step is the name of the workflow step the action marked as running, empty when no marker was set.
type Sample struct {
	JobID        int64         `json:"job_id"`
	Seq          int64         `json:"seq"`
	T            time.Time     `json:"t"`
	Cores        int           `json:"cores"`
	CPUModel     string        `json:"cpu_model,omitempty"`
	CPUPct       float64       `json:"cpu_pct"`
	CPUUser      float64       `json:"cpu_user"`
	CPUSystem    float64       `json:"cpu_system"`
	CPUIOWait    float64       `json:"cpu_iowait"`
	CPUSteal     float64       `json:"cpu_steal"`
	Load1        float64       `json:"load1"`
	MemTotal     uint64        `json:"mem_total"`
	MemUsed      uint64        `json:"mem_used"`
	MemAvailable uint64        `json:"mem_available"`
	SwapUsed     uint64        `json:"swap_used"`
	DiskReadBps  float64       `json:"disk_read_bps"`
	DiskWriteBps float64       `json:"disk_write_bps"`
	DiskFree     uint64        `json:"disk_free"`
	NetRxBps     float64       `json:"net_rx_bps"`
	NetTxBps     float64       `json:"net_tx_bps"`
	PSICPU       float64       `json:"psi_cpu"`
	PSIMemory    float64       `json:"psi_memory"`
	PSIIO        float64       `json:"psi_io"`
	OOMKills     int           `json:"oom_kills"`
	Top          []Proc        `json:"top,omitempty"`
	Progress     *TestProgress `json:"progress,omitempty"`
	Overhead     *Overhead     `json:"overhead,omitempty"`
	Step         string        `json:"step,omitempty"`
}

// Overhead is what the sampler process itself has used so far: CPUS is cumulative CPU seconds and RSSPeak is peak resident bytes.
type Overhead struct {
	CPUS    float64 `json:"cpu_s"`
	RSSPeak uint64  `json:"rss_peak"`
}

// Proc is one of the heaviest processes at sample time; Name is the executable name only, never its arguments.
// CPUPct is percent of one core (may exceed 100), RSS is bytes and the I/O rates are bytes per second (0 when unknown).
type Proc struct {
	Name       string  `json:"name"`
	CPUPct     float64 `json:"cpu_pct"`
	RSS        uint64  `json:"rss"`
	IOReadBps  float64 `json:"io_read_bps,omitempty"`
	IOWriteBps float64 `json:"io_write_bps,omitempty"`
	PID        int     `json:"-"`
}

// TestProgress is what a test runner adapter reports about the step under way; when CountsSpecs(Runner) the numbers are spec files.
// Carried is how many of Done ran in an earlier attempt; Suite comes only with the newest sample of a relay that has no per-test batches.
type TestProgress struct {
	Runner  string      `json:"runner"`
	Done    int         `json:"done"`
	Total   int         `json:"total"`
	Failed  int         `json:"failed"`
	Carried int         `json:"carried,omitempty"`
	Current string      `json:"current,omitempty"`
	Tasks   []Task      `json:"tasks,omitempty"`
	Suite   *SuiteState `json:"suite,omitempty"`
}

// Task kinds a test runner adapter reports.
const (
	TaskPackage = "package"
	TaskTest    = "test"
	TaskTarget  = "target"
)

// Task is one package, test or plan target that finished since the previous sample; DurationS is its elapsed seconds.
type Task struct {
	Name      string  `json:"name"`
	Kind      string  `json:"kind"`
	DurationS float64 `json:"duration_s"`
	Status    string  `json:"status"`
}

// Metric is one number with its unit: s, ms, ratio, pct, bytes, bps, count, usd or cores.
type Metric struct {
	V float64 `json:"v"`
	U string  `json:"u"`
}

// Baseline is the reference a finding or a step is compared against.
type Baseline struct {
	Metric    string  `json:"metric"`
	Statistic string  `json:"statistic"`
	Value     float64 `json:"value"`
	Unit      string  `json:"unit"`
	N         int     `json:"n"`
	Cohort    string  `json:"cohort,omitempty"`
}

// Savings estimates what fixing a finding would recover; nil fields mean unknown.
type Savings struct {
	Seconds *float64 `json:"seconds"`
	USD     *float64 `json:"usd"`
	Method  string   `json:"method,omitempty"`
}

// Action is the fix a finding suggests; it is never executed by the tool.
type Action struct {
	Kind   string         `json:"kind"`
	Text   string         `json:"text"`
	Params map[string]any `json:"params,omitempty"`
}

// Severity of a finding, from most to least urgent.
const (
	SeverityCritical = "critical"
	SeverityHigh     = "high"
	SeverityMedium   = "medium"
	SeverityLow      = "low"
	SeverityInfo     = "info"
)

// Finding is one deterministic result of a detector; ID is stable across runs for the same detector and target.
type Finding struct {
	ID          string            `json:"id"`
	Detector    string            `json:"detector"`
	Target      string            `json:"target"`
	JobID       int64             `json:"job_id,omitempty"`
	Step        int               `json:"step,omitempty"`
	Title       string            `json:"title"`
	Happened    string            `json:"happened,omitempty"`
	Severity    string            `json:"severity"`
	Confidence  string            `json:"confidence"`
	Provisional bool              `json:"provisional"`
	Vs          string            `json:"vs"`
	Rule        string            `json:"rule,omitempty"`
	Evidence    map[string]Metric `json:"evidence"`
	Baseline    *Baseline         `json:"baseline,omitempty"`
	Savings     Savings           `json:"savings"`
	Action      Action            `json:"action"`
	Links       []string          `json:"links,omitempty"`
	Untrusted   map[string]string `json:"untrusted,omitempty"`
	Source      string            `json:"source,omitempty"`
}

// Coverage says which data sources fed an analysis and which detectors were skipped and why.
type Coverage struct {
	Sources []string  `json:"sources"`
	Skipped []Skipped `json:"skipped"`
}

// PartialError reports a usable but incomplete result; Reason says what is missing, and Late that only the time for it was over.
type PartialError struct {
	Reason string
	Late   bool
}

// Error implements error.
func (e *PartialError) Error() string { return e.Reason }

// Skipped names a detector that could not run and the missing input.
type Skipped struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Totals sums one attempt of a run: duration, machine time, billed minutes and cost; EarlierUSD is what the attempts before it cost, when they were read.
type Totals struct {
	WallS        float64            `json:"wall_s"`
	RunnerS      float64            `json:"runner_s"`
	QueueS       float64            `json:"queue_s"`
	BilledMin    map[string]int     `json:"billed_min"`
	CostUSD      *float64           `json:"cost_usd"`
	EarlierUSD   *float64           `json:"earlier_usd,omitempty"`
	SavedS       *float64           `json:"saved_s"`
	SavedUSD     *float64           `json:"saved_usd"`
	CriticalPath []int64            `json:"critical_path"`
	Extra        map[string]float64 `json:"extra,omitempty"`
}

// SchemaVersion is the version of the Analysis and Event JSON contracts.
const SchemaVersion = "mitoshi/1"

// Analysis is the AI-ready snapshot of one run. Config is the digest of the configuration that made it, empty for the defaults.
type Analysis struct {
	Schema   string    `json:"schema"`
	Run      RunRef    `json:"run"`
	URL      string    `json:"url,omitempty"`
	Status   Status    `json:"status"`
	Totals   Totals    `json:"totals"`
	Coverage Coverage  `json:"coverage"`
	Findings []Finding `json:"findings"`
	Engine   string    `json:"engine"`
	Config   string    `json:"config,omitempty"`
	At       time.Time `json:"at"`
}
