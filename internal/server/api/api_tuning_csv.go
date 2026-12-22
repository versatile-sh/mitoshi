package api

import (
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/tuning"
)

var suggestionCSV = []csvColumn[tuning.Suggestion]{
	{"id", func(s tuning.Suggestion) string { return s.ID }},
	{"kind", func(s tuning.Suggestion) string { return s.Kind }},
	{"repo", func(s tuning.Suggestion) string { return s.Repo }},
	{"workflow", func(s tuning.Suggestion) string { return s.Workflow }},
	{"job", func(s tuning.Suggestion) string { return s.Job }},
	{"subject", func(s tuning.Suggestion) string { return s.Subject }},
	{"title", func(s tuning.Suggestion) string { return s.Title }},
	{"wall_s", func(s tuning.Suggestion) string { return csvSeconds(s.Saving.WallS) }},
	{"runner_s", func(s tuning.Suggestion) string { return csvSeconds(s.Saving.RunnerS) }},
	{"cost_usd", func(s tuning.Suggestion) string { return UsdOf(s.Saving.CostMicros) }},
	{"month_wall_s", func(s tuning.Suggestion) string { return csvKnown(s.Saving.MonthWallS) }},
	{"month_runner_s", func(s tuning.Suggestion) string { return csvKnown(s.Saving.MonthRunnerS) }},
	{"month_cost_usd", func(s tuning.Suggestion) string { return csvMicros(s.Saving.MonthCostMicros) }},
	{"best_case", func(s tuning.Suggestion) string { return strconv.FormatBool(s.Saving.BestCase) }},
	{"confidence", func(s tuning.Suggestion) string { return s.Confidence }},
	{"method", func(s tuning.Suggestion) string { return s.Method }},
	{"caution", func(s tuning.Suggestion) string { return s.Caution }},
	{"yaml", func(s tuning.Suggestion) string { return s.YAML }},
}

var lossCSV = []csvColumn[tuning.Loss]{
	{"kind", func(l tuning.Loss) string { return l.Kind }},
	{"repo", func(l tuning.Loss) string { return l.Repo }},
	{"workflow", func(l tuning.Loss) string { return l.Workflow }},
	{"step", func(l tuning.Loss) string { return l.Step }},
	{"detector", func(l tuning.Loss) string { return l.Detector }},
	{"runs", func(l tuning.Loss) string { return strconv.Itoa(l.Runs) }},
	{"runs_read", func(l tuning.Loss) string { return strconv.Itoa(l.Of) }},
	{"runner_s", func(l tuning.Loss) string { return csvSeconds(l.RunnerS) }},
	{"cost_usd", func(l tuning.Loss) string { return UsdOf(l.CostMicros) }},
	{"share_pct", func(l tuning.Loss) string { return csvSeconds(l.Pct) }},
}

func usageCell[T int | float64](f func(tuning.Usage) T) func(tuning.Machine) string {
	return func(m tuning.Machine) string {
		if m.Usage == nil {
			return ""
		}
		v := f(*m.Usage)
		return csvKnown(&v)
	}
}

const gb = 1 << 30

var machineCSV = []csvColumn[tuning.Machine]{
	{"repo", func(m tuning.Machine) string { return m.Repo }},
	{"workflow", func(m tuning.Machine) string { return m.Workflow }},
	{"job", func(m tuning.Machine) string { return m.Job }},
	{"runner", func(m tuning.Machine) string { return m.Class }},
	{"runs", func(m tuning.Machine) string { return strconv.Itoa(m.Runs) }},
	{"machines", func(m tuning.Machine) string { return strconv.Itoa(m.Legs) }},
	{"samples", usageCell(func(u tuning.Usage) int { return u.Samples })},
	{"cores", usageCell(func(u tuning.Usage) int { return u.Cores })},
	{"cpu_avg_pct", usageCell(func(u tuning.Usage) float64 { return u.CPUAvgPct })},
	{"cpu_p95_pct", usageCell(func(u tuning.Usage) float64 { return u.CPUP95Pct })},
	{"memory_gb", usageCell(func(u tuning.Usage) float64 { return roundTo(float64(u.MemTotal)/gb, 1) })},
	{"memory_peak_gb", usageCell(func(u tuning.Usage) float64 { return roundTo(float64(u.MemPeak)/gb, 1) })},
	{"verdict", func(m tuning.Machine) string { return m.Sizing.Verdict }},
	{"fits", func(m tuning.Machine) string { return m.Sizing.Class }},
	{"needs_cores", func(m tuning.Machine) string { return csvNumber(m.Sizing.NeedCores) }},
	{"needs_memory_gb", func(m tuning.Machine) string { return csvNumber(m.Sizing.NeedMemGB) }},
	{"duration_s", func(m tuning.Machine) string { return csvSeconds(m.Sizing.DurationS) }},
	{"after_s", func(m tuning.Machine) string { return csvSeconds(m.Sizing.AfterS) }},
	{"cost_usd", func(m tuning.Machine) string { return UsdOf(m.Sizing.CostMicros) }},
	{"after_cost_usd", func(m tuning.Machine) string { return UsdOf(m.Sizing.AfterCost) }},
	{"month_saving_usd", func(m tuning.Machine) string { return csvMicros(m.MonthCostMicros) }},
}

var usageCSV = []csvColumn[tuning.RepoUsage]{
	{"repo", func(u tuning.RepoUsage) string { return u.Repo }},
	{"caches", func(u tuning.RepoUsage) string { return strconv.Itoa(u.Count) }},
	{"size_bytes", func(u tuning.RepoUsage) string { return csvID(u.SizeBytes) }},
	{"limit_bytes", func(u tuning.RepoUsage) string { return csvID(u.LimitBytes) }},
	{"used_pct", func(u tuning.RepoUsage) string { return csvKnown(&u.UsedPct) }},
}

func cacheRows(r *tuning.CacheReport) []tuning.CacheFamily {
	if r == nil {
		return nil
	}
	return r.Families
}

var cacheCSV = []csvColumn[tuning.CacheFamily]{
	{"key", func(f tuning.CacheFamily) string { return f.Name }},
	{"caches", func(f tuning.CacheFamily) string { return strconv.Itoa(f.Entries) }},
	{"branches", func(f tuning.CacheFamily) string { return strconv.Itoa(f.Refs) }},
	{"size_bytes", func(f tuning.CacheFamily) string { return csvID(f.SizeBytes) }},
	{"never_restored", func(f tuning.CacheFamily) string { return strconv.Itoa(f.NeverUsed) }},
	{"never_restored_bytes", func(f tuning.CacheFamily) string { return csvID(f.NeverUsedBytes) }},
	{"last_used_at", func(f tuning.CacheFamily) string { return csvTime(f.LastUsedAt) }},
}

func artifactRows(r *tuning.ArtifactReport) []tuning.ArtifactFamily {
	if r == nil {
		return nil
	}
	return r.Families
}

var artifactCSV = []csvColumn[tuning.ArtifactFamily]{
	{"name", func(f tuning.ArtifactFamily) string { return f.Name }},
	{"artifacts", func(f tuning.ArtifactFamily) string { return strconv.Itoa(f.Entries) }},
	{"size_bytes", func(f tuning.ArtifactFamily) string { return csvID(f.SizeBytes) }},
	{"largest_bytes", func(f tuning.ArtifactFamily) string { return csvID(f.LargestBytes) }},
	{"retention_days", func(f tuning.ArtifactFamily) string { return csvKnown(&f.RetentionDays) }},
	{"per_day_bytes", func(f tuning.ArtifactFamily) string { return csvID(f.PerDayBytes) }},
	{"kept_bytes", func(f tuning.ArtifactFamily) string { return csvID(f.KeptBytes) }},
}
