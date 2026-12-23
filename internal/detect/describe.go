package detect

import (
	"slices"
	"sort"
)

// The groups that the detectors are listed in.
const (
	CategoryDuration  = "duration"
	CategorySharding  = "sharding"
	CategoryCache     = "cache"
	CategoryResources = "resources"
	CategoryFailures  = "failures"
	CategoryOps       = "ops"
)

// ThresholdInfo describes one tunable of a detector: its default, the range the configuration accepts, and what it is in words.
// Low to High in steps of Step is the range that makes sense; Idle marks one that does nothing for this detector.
type ThresholdInfo struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Help    string  `json:"help"`
	Unit    string  `json:"unit"`
	Default float64 `json:"default"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
	Step    float64 `json:"step"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	MinOpen bool    `json:"min_open"`
	Integer bool    `json:"integer"`
	Idle    bool    `json:"idle,omitempty"`
}

// DetectorInfo describes one catalog detector and its tunables, with MinSavingKey first.
// Samples marks one that reads the samples of the runner, Describes one that says something about every run and not only about those that stand out, and Fixed says what one without a number to set goes by.
type DetectorInfo struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Category   string          `json:"category"`
	Summary    string          `json:"summary"`
	Samples    bool            `json:"samples,omitempty"`
	Describes  bool            `json:"describes,omitempty"`
	Fixed      string          `json:"fixed,omitempty"`
	Thresholds []ThresholdInfo `json:"thresholds"`
}

type scale struct {
	label, help, unit string
	low, high, step   float64
}

type about struct {
	category, name, summary string
	saves                   bool
	scales                  map[string]scale
}

var savingScale = scale{"Smallest saving worth reporting", "A finding that would win back less than this is left out. 0 keeps every one.", "s", 0, 600, 5}

var abouts = map[string]about{
	"PAR001": {CategorySharding, "Shard imbalance", "Flags parallel shards where the slowest job runs far longer than the average of its group, so the run waits on one straggler.", true, map[string]scale{
		"ratio": {"Slowest shard against the average", "How many times the average of its group the slowest job has to take.", "x", 1.05, 3, 0.05},
		"gap_s": {"Smallest gap to the average", "How much longer than the average of its group the slowest job has to take.", "s", 5, 300, 5},
	}},
	"PAR002": {CategoryDuration, "Critical path", "Names the chain of jobs that sets the end of the run; speeding up a job off that chain saves nothing.", false, nil},
	"PAR004": {CategoryDuration, "Dominant step", "Flags a step that takes most of its job and is long enough to be worth splitting or caching.", false, map[string]scale{
		"ratio": {"Share of the job that one step takes", "A step that takes more of its job than this stands out.", "share", 0.2, 0.95, 0.05},
		"min_s": {"Shortest step worth reporting", "A shorter step is left out, whatever its share of the job.", "s", 0, 900, 10},
	}},
	"PAR005": {CategorySharding, "Duplicate work", "Finds the same step repeated across jobs of one run: work that could run once and be shared.", true, nil},
	"PAR006": {CategoryDuration, "Queue wait", "Flags runs whose jobs waited a long time for a runner before they started.", true, map[string]scale{
		"min_s": {"Wait of a job for a runner", "A job that waits at least this long before it starts is counted.", "s", 5, 900, 5},
	}},
	"QUE001": {CategoryDuration, "Queue wait p95", "Flags runner labels where the slowest jobs of a run waited long for a runner, the sign of a pool that is full.", false, map[string]scale{
		"p95_s":    {"Wait of the slowest jobs of a label", "95 of 100 jobs of the label started sooner than this.", "s", 10, 1800, 10},
		"min_jobs": {"Fewest jobs to judge a label by", "A label with fewer jobs in the run is left out.", "jobs", 1, 50, 1},
	}},
	"SET001": {CategoryDuration, "Setup overhead", "Flags jobs that spend a large share of their time on setup before the real work starts.", true, map[string]scale{
		"share":     {"Share of the job spent on setup", "A job whose setup steps take more of it than this stands out.", "share", 0.05, 0.9, 0.05},
		"min_job_s": {"Shortest job worth checking", "A shorter job is left out.", "s", 0, 900, 10},
	}},
	"CAC001": {CategoryCache, "Cache cost", "Flags cache restore or save steps that take long enough to cost more than they save.", false, map[string]scale{
		"step_min_s":  {"Shortest cache step worth counting", "A shorter restore or save is left out.", "s", 0, 300, 5},
		"total_min_s": {"Least cache time of a group of jobs", "The counted steps of one name add up to at least this.", "s", 0, 900, 10},
	}},
	"RES001": {CategoryResources, "Underused runner", "Flags large runners that stayed mostly idle, so a smaller one would do the same job for less.", false, map[string]scale{
		"min_job_s":   {"Shortest job worth checking", "A shorter job is left out.", "s", 0, 1800, 30},
		"cpu_avg_pct": {"Average CPU of an underused runner", "A runner that stays below this over the whole job stands out.", "%", 1, 80, 1},
		"min_cores":   {"Smallest runner worth checking", "A runner with fewer cores is left out.", "cores", 1, 64, 1},
	}},
	"RES002": {CategoryResources, "CPU saturation", "Flags jobs whose CPU stayed pinned, where a bigger runner or more parallelism would shorten them.", false, nil},
	"RES003": {CategoryResources, "Memory pressure", "Flags jobs that came close to running out of memory, which risks swapping and killed processes.", false, nil},
	"RES004": {CategoryResources, "I/O bound", "Flags jobs that waited on disk or network more than they computed.", false, nil},
	"REL003": {CategoryDuration, "Timeout proximity", "Flags jobs that used most of their timeout, before they start timing out for real.", false, map[string]scale{
		"ratio": {"Share of the timeout a job may use", "A job that uses more of its timeout than this stands out.", "share", 0.3, 0.99, 0.01},
	}},
	"REG001": {CategoryDuration, "Regression", "Flags jobs and steps that got slower than their own recent history.", true, map[string]scale{
		"pct":          {"Slowdown against the usual time", "How much slower than the median of the earlier runs a job or a step has to be.", "%", 1, 200, 1},
		"min_s":        {"Smallest slowdown worth reporting", "A smaller slowdown is left out, however large its share.", "s", 1, 600, 5},
		"history_runs": {"Earlier runs to compare with", "The last successful runs of the same workflow and branch. With fewer than 5 there is nothing to compare with.", "runs", 5, 50, 1},
	}},
	"CST001": {CategoryOps, "Cost budget", "Says what a run cost on hosted runners, and warns when it passes a budget you set.", false, map[string]scale{
		"budget_usd": {"Budget of one run", "A run that costs more is reported with severity medium. 0 sets no budget.", "usd", 0, 50, 0.5},
	}},
	"FAIL001": {CategoryFailures, "Test failure", "Reports failed tests found in the job logs.", false, nil},
	"FAIL002": {CategoryFailures, "Lint failure", "Reports lint errors found in the job logs.", false, nil},
	"FAIL003": {CategoryFailures, "Build failure", "Reports compile and build errors found in the job logs.", false, nil},
	"FAIL004": {CategoryFailures, "Infrastructure failure", "Reports runner shutdowns, lost communication, full disks and out-of-memory kills.", false, nil},
	"FAIL005": {CategoryFailures, "Dependency or network failure", "Reports failed downloads, registry errors and rate limits.", false, nil},
	"FAIL006": {CategoryFailures, "Permission or secret failure", "Reports denied access, bad credentials and missing secrets.", false, nil},
	"FAIL007": {CategoryFailures, "Flaky failure", "Reports failures that passed on a re-run of the same commit.", false, nil},
	"OPS001":  {CategoryOps, "Webhook delivery", "Flags webhook deliveries that failed or never arrived, which leaves runs missing from the dashboard.", false, nil},
	"OPS002":  {CategoryOps, "Runner availability", "Flags runs queued for too long or a runner that went offline.", false, nil},
	"VTC001":  {CategoryDuration, "vtc hint", "Reports the bottlenecks vtc found in its own run, read from the run records of the sampler artifact.", true, nil},
}

var fixed = map[string]string{
	"PAR002":  "Every run has such a chain, and this detector only names it.",
	"RES002":  "Its limit is two samples in a row with the CPU at 90% or more, or with work that waits for the CPU 20% of the time.",
	"RES003":  "Its limit is two samples in a row with the memory at 90% or more, or with work that waits for memory 10% of the time. A process killed for lack of memory always counts.",
	"RES004":  "Its limit is two samples in a row in which the step waits for disk or network 20% of the time.",
	"FAIL001": "Every failed test counts, except one in quarantine. One that passed on a re-run is a flaky failure.",
	"FAIL002": "Every lint error it finds counts.",
	"FAIL003": "Every build error it finds counts.",
	"FAIL004": "Every failure of this kind counts.",
	"FAIL005": "Every failure of this kind counts.",
	"FAIL006": "Every failure of this kind counts.",
	"FAIL007": "Every failure that passed on a re-run counts, except of a test in quarantine.",
	"OPS001":  "Every delivery that failed counts, and so does an event that started no run within 10 minutes.",
	"OPS002":  "Its limit is 10 minutes of waiting for a runner.",
}

func aboutOf(id string) about {
	if a, ok := abouts[id]; ok {
		return a
	}
	return about{category: CategoryOps, name: id, summary: "A detector added through the Go extension point.", saves: true}
}

var extraDefaults = map[string]float64{
	"PAR004.min_s":       DominantStepMinS,
	"CAC001.step_min_s":  CacheStepMinS,
	"CAC001.total_min_s": CacheTotalMinS,
	"RES001.min_job_s":   120,
	"RES001.cpu_avg_pct": 25,
	"RES001.min_cores":   4,
	"QUE001.p95_s":       queueP95DefaultS,
	"QUE001.min_jobs":    queueMinJobs,
	"SET001.min_job_s":   60,
	"SET001.share":       0.25,
}

func defaultOf(id string, t tunable) float64 {
	if v, ok := extraDefaults[id+"."+t.key]; ok {
		return v
	}
	return configValue(id, t)
}

func configValue(id string, t tunable) float64 {
	d := DefaultConfig()
	switch id + "." + t.key {
	case "PAR001.ratio":
		return d.ShardRatio
	case "PAR001.gap_s":
		return d.ShardMinGapS
	case "PAR004.ratio":
		return d.DominantStepRatio
	case "PAR006.min_s":
		return d.QueueMinS
	case "REL003.ratio":
		return d.TimeoutRatio
	case "REG001.pct":
		return d.RegressionPct
	case "REG001.min_s":
		return d.RegressionMinS
	case "REG001.history_runs":
		return float64(d.HistoryRuns)
	case "CST001.budget_usd":
		return d.BudgetUSD
	}
	return 0
}

func (s scale) info(key string) ThresholdInfo {
	return ThresholdInfo{Key: key, Label: s.label, Help: s.help, Unit: s.unit, Low: s.low, High: s.high, Step: s.step}
}

// DescribeOne describes the detector called id; one that is not in the catalog has only MinSavingKey.
func DescribeOne(id string) DetectorInfo {
	a := aboutOf(id)
	floor := savingScale.info(MinSavingKey)
	floor.Max, floor.Idle = 1e9, !a.saves
	out := DetectorInfo{ID: id, Name: a.name, Category: a.category, Summary: a.summary, Describes: id == "PAR002" || id == "CST001", Fixed: fixed[id], Thresholds: []ThresholdInfo{floor}}
	for _, t := range tunables[id] {
		s, ok := a.scales[t.key]
		if !ok {
			s = scale{label: t.key, low: t.lo, high: t.hi, step: 1}
		}
		info := s.info(t.key)
		info.Default, info.Min, info.Max, info.MinOpen, info.Integer = defaultOf(id, t), t.lo, t.hi, t.loOpen, t.integer
		out.Thresholds = append(out.Thresholds, info)
	}
	return out
}

// Describe lists every catalog detector with its tunables, defaults and ranges, sorted by ID.
func Describe() []DetectorInfo {
	cat := Catalog()
	out := make([]DetectorInfo, 0, len(cat))
	for _, d := range cat {
		info := DescribeOne(d.ID())
		info.Samples = slices.Contains(d.Needs(), "samples")
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
