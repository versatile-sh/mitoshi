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

var savingScale = scale{"Smallest saving worth reporting", "What would win back less than this is left out. 0 keeps everything.", "s", 0, 600, 5}

var abouts = map[string]about{
	"PAR001": {CategorySharding, "Uneven split", "Finds a job that is split over several machines where one part runs much longer than the others, so the run waits for it.", true, map[string]scale{
		"ratio": {"Slowest part against the average", "How many times the average of its group the slowest job has to take.", "x", 1.05, 3, 0.05},
		"gap_s": {"Smallest gap to the average", "How much longer than the average of its group the slowest job has to take.", "s", 5, 300, 5},
	}},
	"PAR002": {CategoryDuration, "Jobs that decide the end", "Names the jobs that ran one after the other up to the end of the run. Making another job faster does not end the run sooner (longest path).", false, nil},
	"PAR004": {CategoryDuration, "One long step", "Finds a step that takes most of its job and is long enough to be worth splitting.", false, map[string]scale{
		"ratio": {"Share of the job that one step takes", "A step that takes more of its job than this stands out.", "share", 0.2, 0.95, 0.05},
		"min_s": {"Shortest step worth reporting", "A shorter step is left out, whatever its share of the job.", "s", 0, 900, 10},
	}},
	"PAR005": {CategorySharding, "Repeated work", "Finds the same build or install step in several jobs of one run: work that could run once.", true, nil},
	"PAR006": {CategoryDuration, "Waiting for a machine", "Finds runs whose jobs waited long before a machine took them.", true, map[string]scale{
		"min_s": {"Wait of a job for a machine", "A job that waits at least this long before it starts is counted.", "s", 5, 900, 5},
	}},
	"QUE001": {CategoryDuration, "Long waits", "Finds the kinds of machines that the slowest jobs of a run waited long for, the sign that there are too few of them.", false, map[string]scale{
		"p95_s":    {"Wait of the slowest 5% of the jobs", "95 of 100 jobs for this kind of machine started sooner than this.", "s", 10, 1800, 10},
		"min_jobs": {"Fewest jobs to judge by", "A kind of machine with fewer jobs in the run is left out.", "jobs", 1, 50, 1},
	}},
	"SET001": {CategoryDuration, "Getting ready", "Finds jobs that spend a large part of their time on setting up tools.", true, map[string]scale{
		"share":     {"Share of the job spent on getting ready", "A job whose setup steps take more of it than this stands out.", "share", 0.05, 0.9, 0.05},
		"min_job_s": {"Shortest job worth checking", "A shorter job is left out.", "s", 0, 900, 10},
	}},
	"CAC001": {CategoryCache, "Cache cost", "Finds steps that fetch or save a cache and take so long that they may cost more than they save.", false, map[string]scale{
		"step_min_s":  {"Shortest cache step worth counting", "A shorter one is left out.", "s", 0, 300, 5},
		"total_min_s": {"Least cache time of a group of jobs", "The counted steps of one name add up to at least this.", "s", 0, 900, 10},
	}},
	"RES001": {CategoryResources, "Idle machine", "Finds large machines that had little to do, so a smaller one would do the same for less.", false, map[string]scale{
		"min_job_s":   {"Shortest job worth checking", "A shorter job is left out.", "s", 0, 1800, 30},
		"cpu_avg_pct": {"How busy an idle machine is at most", "A machine whose processor stays below this over the whole job stands out.", "%", 1, 80, 1},
		"min_cores":   {"Smallest machine worth checking", "A machine with fewer processor cores is left out.", "cores", 1, 64, 1},
	}},
	"RES002": {CategoryResources, "Processor at its limit", "Finds steps that kept the processor full, where a bigger machine or a split would make them faster.", false, nil},
	"RES003": {CategoryResources, "Memory nearly full", "Finds steps that came close to using up the memory, where the system starts to stop processes.", false, nil},
	"RES004": {CategoryResources, "Waiting for the disk", "Finds steps that waited for the disk instead of working.", false, nil},
	"REL003": {CategoryDuration, "Close to the time limit", "Finds jobs that used most of their time limit, before GitHub starts to stop them.", false, map[string]scale{
		"ratio": {"Share of the time limit a job may use", "A job that uses more of its time limit than this stands out.", "share", 0.3, 0.99, 0.01},
	}},
	"REG001": {CategoryDuration, "Slower than usual", "Finds jobs and steps that took longer than usual, the middle one of their own earlier runs (median).", true, map[string]scale{
		"pct":          {"Slowdown against the usual time", "How much longer than usual a job or a step has to take.", "%", 1, 200, 1},
		"min_s":        {"Smallest slowdown worth reporting", "A smaller slowdown is left out, however large its share.", "s", 1, 600, 5},
		"history_runs": {"Earlier runs to compare with", "The last successful runs of the same workflow and branch. With fewer than 5 there is nothing to compare with.", "runs", 5, 50, 1},
		"high_s":       {"High: time lost", "Losing this much against the usual time is high, whatever its share.", "s", 60, 3600, 30},
		"high_pct":     {"High: slowdown", "This much longer than usual is high too, once it loses the time below.", "%", 50, 400, 10},
		"high_pct_s":   {"High: time lost with that slowdown", "With less than this lost, the slowdown alone does not make it high.", "s", 20, 600, 10},
		"medium_s":     {"Medium: time lost", "Losing this much against the usual time is medium, whatever its share.", "s", 30, 1800, 10},
		"medium_pct":   {"Medium: slowdown", "This much longer than usual is medium too, once it loses the time below.", "%", 20, 200, 5},
		"medium_pct_s": {"Medium: time lost with that slowdown", "With less than this lost, the slowdown alone leaves it low.", "s", 5, 300, 5},
	}},
	"CST001": {CategoryOps, "Cost", "Says what a run cost on the machines of GitHub, and warns when it is over a budget you set.", false, map[string]scale{
		"budget_usd": {"Budget of one run", "A run that costs more is reported with severity medium. 0 sets no budget.", "usd", 0, 50, 0.5},
	}},
	"FAIL001": {CategoryFailures, "Test failure", "Reports failed tests found in the logs of the jobs.", false, nil},
	"FAIL002": {CategoryFailures, "Lint failure", "Reports what a check of the code (a linter) found, read from the logs of the jobs.", false, nil},
	"FAIL003": {CategoryFailures, "Build failure", "Reports code that could not be built, read from the logs of the jobs.", false, nil},
	"FAIL004": {CategoryFailures, "Machine failure", "Reports machines that stopped or lost their connection, full disks and processes stopped for lack of memory.", false, nil},
	"FAIL005": {CategoryFailures, "Download or network failure", "Reports downloads that failed, package servers that answered with an error and requests they refused as too many.", false, nil},
	"FAIL006": {CategoryFailures, "Permission or secret failure", "Reports denied access, wrong credentials and missing secrets.", false, nil},
	"FAIL007": {CategoryFailures, "Flaky failure", "Reports failures that passed when the same commit ran again.", false, nil},
	"OPS001":  {CategoryOps, "Event delivery", "Finds events that GitHub could not deliver or that started no run, so runs may be missing on these pages.", false, nil},
	"OPS002":  {CategoryOps, "Machines available", "Finds jobs that no machine took for a long time.", false, nil},
	"VTC001":  {CategoryDuration, "Hint of vtc", "Shows what vtc found while it ran the tests, read from the files the run uploaded.", true, nil},
}

var fixed = map[string]string{
	"PAR002":  "Every run has such jobs, and this check only names them.",
	"RES002":  "Its limit is fixed: the processor at least 90% busy, or work that waits for it 20% of the time, in two measurements in a row.",
	"RES003":  "Its limit is fixed: memory at least 90% full, or work that waits for it 10% of the time, in two measurements in a row. A process stopped for lack of memory always counts.",
	"RES004":  "Its limit is fixed: a wait for the disk 20% of the time, in two measurements in a row.",
	"FAIL001": "Every failed test counts, except one in quarantine. One that passed when the same commit ran again is a flaky failure.",
	"FAIL002": "Everything such a check finds counts.",
	"FAIL003": "Every build error counts.",
	"FAIL004": "Every failure of this kind counts.",
	"FAIL005": "Every failure of this kind counts.",
	"FAIL006": "Every failure of this kind counts.",
	"FAIL007": "Every failure that passed when the same commit ran again counts, except of a test in quarantine.",
	"OPS001":  "Every event that could not be delivered counts, and so does one that started no run within 10 minutes.",
	"OPS002":  "Its limit is fixed: 10 minutes of waiting for a machine.",
}

func aboutOf(id string) about {
	if a, ok := abouts[id]; ok {
		return a
	}
	return about{category: CategoryOps, name: id, summary: "A check that was added in Go.", saves: true}
}

var extraDefaults = map[string]float64{
	"PAR004.min_s":        DominantStepMinS,
	"CAC001.step_min_s":   CacheStepMinS,
	"CAC001.total_min_s":  CacheTotalMinS,
	"RES001.min_job_s":    120,
	"RES001.cpu_avg_pct":  25,
	"RES001.min_cores":    4,
	"QUE001.p95_s":        queueP95DefaultS,
	"QUE001.min_jobs":     queueMinJobs,
	"SET001.min_job_s":    60,
	"SET001.share":        0.25,
	"REG001.high_s":       300,
	"REG001.high_pct":     100,
	"REG001.high_pct_s":   60,
	"REG001.medium_s":     120,
	"REG001.medium_pct":   50,
	"REG001.medium_pct_s": 20,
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
