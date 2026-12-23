package model

import "time"

// Progress levels of a running step, from most to least reliable.
const (
	ProgressMeasured      = "measured"
	ProgressEstimated     = "estimated"
	ProgressIndeterminate = "indeterminate"
	ProgressDone          = "done"
)

// StepProgress is how far a step has gone and how that number was obtained.
type StepProgress struct {
	Level string  `json:"level"`
	Pct   float64 `json:"pct"`
	Basis string  `json:"basis"`
	ETAS  float64 `json:"eta_s"`
}

// Footprint summarizes the runner samples that fall inside one step or job.
type Footprint struct {
	Samples    int     `json:"samples"`
	CPUAvg     float64 `json:"cpu_avg"`
	CPUP95     float64 `json:"cpu_p95"`
	MemPeak    uint64  `json:"mem_peak"`
	MemPeakPct float64 `json:"mem_peak_pct"`
	IOWaitAvg  float64 `json:"iowait_avg"`
	PSICPUMax  float64 `json:"psi_cpu_max"`
	PSIMemMax  float64 `json:"psi_mem_max"`
	PSIIOMax   float64 `json:"psi_io_max"`
	ReadBytes  float64 `json:"read_bytes"`
	WriteBytes float64 `json:"write_bytes"`
	Saturation string  `json:"saturation,omitempty"`
}

// Trend compares a duration with the same step or job in earlier comparable runs.
// P50S, P90S and DeltaS are seconds; DeltaPct is percent (15 means 15% slower).
type Trend struct {
	N        int     `json:"n"`
	P50S     float64 `json:"p50_s"`
	P90S     float64 `json:"p90_s"`
	DeltaS   float64 `json:"delta_s"`
	DeltaPct float64 `json:"delta_pct"`
	Verdict  string  `json:"verdict"`
}

// Trend verdicts.
const (
	TrendBetter  = "better"
	TrendWorse   = "worse"
	TrendSame    = "same"
	TrendUnknown = "unknown"
)

// ProcProfile is one normalized process group of a step (CmdShort names its heaviest member); the last row may be "other".
// CPUS is CPU-seconds, CPUSharePct a percent of the step, RSSPeak, IORead and IOWrite are bytes.
type ProcProfile struct {
	Name        string  `json:"name"`
	CmdShort    string  `json:"cmd_short"`
	CPUS        float64 `json:"cpu_s"`
	CPUSharePct float64 `json:"cpu_share_pct"`
	RSSPeak     uint64  `json:"rss_peak"`
	IORead      uint64  `json:"io_read"`
	IOWrite     uint64  `json:"io_write"`
}

// StepTask is one package, test or plan target that ran during a step, slowest first; Kind is package, test or target.
type StepTask struct {
	Name      string  `json:"name"`
	Kind      string  `json:"kind"`
	DurationS float64 `json:"duration_s"`
	Status    string  `json:"status"`
}

// StepProfile says where a step spent its time: the top 8 process groups plus other, and the tasks the progress adapters reported.
type StepProfile struct {
	Procs []ProcProfile `json:"procs"`
	Tasks []StepTask    `json:"tasks"`
}

// StepView is one step with its derived numbers; PctOfJob is 0-100 and Findings holds the ids of its findings.
// With runner samples CPUAvg and MemAvgPct are percents, MemPeak, DiskRead and DiskWrite bytes, Saturation memory, cpu or io.
type StepView struct {
	Step
	DurationS  float64       `json:"duration_s"`
	PctOfJob   float64       `json:"pct_of_job"`
	Kind       string        `json:"kind"`
	Progress   *StepProgress `json:"progress,omitempty"`
	Trend      *Trend        `json:"trend,omitempty"`
	Footprint  *Footprint    `json:"footprint,omitempty"`
	Profile    *StepProfile  `json:"profile,omitempty"`
	CPUAvg     float64       `json:"cpu_avg,omitempty"`
	MemAvgPct  float64       `json:"mem_avg_pct,omitempty"`
	MemPeak    uint64        `json:"mem_peak,omitempty"`
	DiskRead   float64       `json:"disk_read,omitempty"`
	DiskWrite  float64       `json:"disk_write,omitempty"`
	Saturation string        `json:"saturation,omitempty"`
	Findings   []string      `json:"findings"`
}

// JobView is one job with its derived numbers.
type JobView struct {
	Job
	QueueS    float64       `json:"queue_s"`
	DurationS float64       `json:"duration_s"`
	OffsetS   float64       `json:"offset_s"`
	Critical  bool          `json:"critical"`
	Progress  *StepProgress `json:"progress,omitempty"`
	Trend     *Trend        `json:"trend,omitempty"`
	Footprint *Footprint    `json:"footprint,omitempty"`
	BilledMin int           `json:"billed_min"`
	StepViews []StepView    `json:"step_views"`
}

// ShardSet is a group of sibling jobs that should finish together.
type ShardSet struct {
	Group     string    `json:"group"`
	JobIDs    []int64   `json:"job_ids"`
	DurationS []float64 `json:"duration_s"`
	MeanS     float64   `json:"mean_s"`
	MaxS      float64   `json:"max_s"`
	Ratio     float64   `json:"ratio"`
	CV        float64   `json:"cv"`
	IdealS    float64   `json:"ideal_s"`
	Balanced  bool      `json:"balanced"`
}

// RunView is everything the interface shows for one run, recomputed on every change. Reading is 1 while GitHub is asked behind the answer whether the view is still right.
// Diagnosis, for in-process callers such as the prompt builders, is nil when unavailable; Late says that a part was left out because its time was over, which a view made with WithPatience has.
type RunView struct {
	Run       Run        `json:"run"`
	Jobs      []JobView  `json:"jobs"`
	Shards    []ShardSet `json:"shards"`
	Analysis  Analysis   `json:"analysis"`
	Trend     *Trend     `json:"trend,omitempty"`
	ElapsedS  float64    `json:"elapsed_s"`
	ETAS      float64    `json:"eta_s"`
	HasSample bool       `json:"has_samples"`
	Rev       int64      `json:"rev"`
	At        time.Time  `json:"at"`
	Reading   int        `json:"reading,omitempty"`
	Diagnosis *Diagnosis `json:"-"`
	Late      bool       `json:"-"`
}

// RunSummary is one row of the runs list. QueueS is the wait until its first job started, MaxQueueS the longest one of its jobs waited for a runner, nil while nobody read them.
// StartedAt is when a later attempt began; the first one begins with CreatedAt.
type RunSummary struct {
	RunRef
	Number      int        `json:"number,omitempty"`
	Workflow    string     `json:"workflow"`
	Branch      string     `json:"branch,omitempty"`
	SHA         string     `json:"sha,omitempty"`
	Event       string     `json:"event,omitempty"`
	RefClass    string     `json:"ref_class,omitempty"`
	Title       string     `json:"title,omitempty"`
	Actor       string     `json:"actor,omitempty"`
	URL         string     `json:"url,omitempty"`
	Status      Status     `json:"status"`
	Conclusion  Conclusion `json:"conclusion,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	StartedAt   time.Time  `json:"started_at,omitzero"`
	DurationS   float64    `json:"duration_s"`
	QueueS      float64    `json:"queue_s,omitempty"`
	MaxQueueS   *float64   `json:"max_queue_s,omitempty"`
	JobsDone    int        `json:"jobs_done"`
	JobsTotal   int        `json:"jobs_total"`
	Findings    int        `json:"findings"`
	TopSeverity string     `json:"top_severity,omitempty"`
	Trend       *Trend     `json:"trend,omitempty"`
	CostUSD     *float64   `json:"cost_usd"`
}

// Event is one line of the live NDJSON stream and one message of the SSE stream.
type Event struct {
	Seq  int64     `json:"seq"`
	Rev  int64     `json:"rev"`
	T    time.Time `json:"t"`
	Type string    `json:"type"`
	Run  *RunRef   `json:"run,omitempty"`
	Data any       `json:"data"`
}

// Event types of the live stream.
const (
	EventAnswer        = "answer"
	EventFollows       = "follows"
	EventRuns          = "runs"
	EventRunView       = "run.view"
	EventStepProgress  = "step.progress"
	EventSampleBatch   = "sample.batch"
	EventInsightRaised = "insight.raised"
	EventInsightClear  = "insight.cleared"
	EventFindingFinal  = "finding.final"
	EventRunCompleted  = "run.completed"
)

// RepoSync is how fresh the stored runs of one repository are: SyncedAt is the last listing of this process, nil while Syncing; Stored counts the rows served now; Stale is budget while background polling is paused because Mitoshi spent its own share, or rate_limit when GitHub itself refused, with PausedUntil the resume time. Problem names why the last listing failed, as github.ProblemOf does; AllowURL is the page of GitHub on which a person lets the token into an organization with single sign-on, and Words what GitHub itself said to a refusal without a name of its own, both on a local server only. Reading is 1 while GitHub is asked for newer runs behind the answers. NextS, in the answer to a refresh of one run, is in how many seconds its page should ask again.
type RepoSync struct {
	Repo     string     `json:"repo"`
	SyncedAt *time.Time `json:"synced_at"`
	Syncing  bool       `json:"syncing"`
	Stored   int        `json:"stored"`

	Stale       string     `json:"stale,omitempty"`
	PausedUntil *time.Time `json:"paused_until,omitempty"`
	Problem     string     `json:"problem,omitempty"`
	AllowURL    string     `json:"allow_url,omitempty"`
	Words       string     `json:"words,omitempty"`
	Reading     int        `json:"reading,omitempty"`
	NextS       float64    `json:"next_s,omitempty"`
}
