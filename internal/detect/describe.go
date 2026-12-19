package detect

import "sort"

// ThresholdInfo describes one tunable of a detector: its default and the range the configuration accepts.
type ThresholdInfo struct {
	Key     string  `json:"key"`
	Default float64 `json:"default"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	MinOpen bool    `json:"min_open"`
	Integer bool    `json:"integer"`
}

// DetectorInfo describes one catalog detector and its tunables, with MinSavingKey first.
type DetectorInfo struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Thresholds []ThresholdInfo `json:"thresholds"`
}

var detectorNames = map[string]string{
	"PAR001":  "Shard imbalance",
	"PAR002":  "Critical path",
	"PAR004":  "Dominant step",
	"PAR005":  "Duplicate work",
	"PAR006":  "Queue wait",
	"QUE001":  "Queue wait p95",
	"SET001":  "Setup overhead",
	"CAC001":  "Cache cost",
	"RES001":  "Underused runner",
	"RES002":  "CPU saturation",
	"RES003":  "Memory pressure",
	"RES004":  "I/O bound",
	"REL003":  "Timeout proximity",
	"REG001":  "Regression",
	"CST001":  "Run cost",
	"FAIL001": "Failing tests",
	"FAIL002": "Lint failures",
	"FAIL003": "Build failures",
	"FAIL004": "Infrastructure failures",
	"FAIL005": "Dependency failures",
	"FAIL006": "Permission failures",
	"FAIL007": "Flaky failures",
	"OPS001":  "Webhook delivery",
	"OPS002":  "Queued or offline runners",
	"VTC001":  "vtc hints",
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

// Describe lists every catalog detector with its tunables, defaults and ranges, sorted by ID.
func Describe() []DetectorInfo {
	cat := Catalog()
	out := make([]DetectorInfo, 0, len(cat))
	for _, d := range cat {
		id := d.ID()
		name := detectorNames[id]
		if name == "" {
			name = id
		}
		info := DetectorInfo{ID: id, Name: name, Thresholds: []ThresholdInfo{{Key: MinSavingKey, Min: 0, Max: 1e9}}}
		for _, t := range tunables[id] {
			info.Thresholds = append(info.Thresholds, ThresholdInfo{
				Key: t.key, Default: defaultOf(id, t), Min: t.lo, Max: t.hi, MinOpen: t.loOpen, Integer: t.integer,
			})
		}
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
