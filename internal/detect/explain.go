package detect

import (
	"strconv"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// RuleText states, with the thresholds in force, the rule that makes a detector raise a finding; it is empty for detectors without one.
func RuleText(id string, cfg model.Config) string {
	switch id {
	case "PAR001":
		return "slowest job above " + num(cfg.ShardRatio) + "x the mean of its matrix group and at least " + f0(cfg.ShardMinGapS) + " s longer"
	case "PAR002":
		return "the jobs that ran back to back up to the last one to finish; shown for context, never as a fault"
	case "PAR004":
		return "one step above " + f0(cfg.DominantStepRatio*100) + "% of its job and at least " + f0(Param(cfg, "PAR004", "min_s", DominantStepMinS)) + " s"
	case "PAR005":
		return "the same build, install or setup step in at least 3 jobs and at least 120 s in total"
	case "PAR006":
		return "a job waited " + f0(cfg.QueueMinS) + " s or more for a runner"
	case "QUE001":
		return "the p95 queue wait of one runner label at or above " + f0(Param(cfg, "QUE001", "p95_s", queueP95DefaultS)) + " s over at least " + f0(Param(cfg, "QUE001", "min_jobs", queueMinJobs)) + " started jobs of the run"
	case "SET001":
		return "setup steps above " + f0(Param(cfg, "SET001", "share", 0.25)*100) + "% of a job of at least " + f0(Param(cfg, "SET001", "min_job_s", 60)) + " s"
	case "CAC001":
		return "a cache step of at least " + f0(Param(cfg, "CAC001", "step_min_s", CacheStepMinS)) + " s, and " + f0(Param(cfg, "CAC001", "total_min_s", CacheTotalMinS)) + " s in total for that step"
	case "RES001":
		return "average CPU below " + f0(Param(cfg, "RES001", "cpu_avg_pct", 25)) + "% on " + f0(Param(cfg, "RES001", "min_cores", 4)) + " or more cores over a job of at least " + f0(Param(cfg, "RES001", "min_job_s", 120)) + " s"
	case "RES002":
		return "CPU at 90% or more, or CPU pressure at 20, in 2 or more consecutive runner samples"
	case "RES003":
		return "memory at 90% or more, or memory pressure at 10, in 2 or more consecutive runner samples, or any out-of-memory kill"
	case "RES004":
		return "disk wait at 20% or more, or I/O pressure at 20, in 2 or more consecutive runner samples"
	case "REL003":
		return "job duration at or above " + f0(cfg.TimeoutRatio*100) + "% of its timeout, or ended as timed out"
	case "REG001":
		return "at least " + f0(cfg.RegressionPct) + "% and " + f0(cfg.RegressionMinS) + " s slower than usual, the median of " + itoa(regMinHistory) + " or more earlier runs; with " + itoa(regTestHistory) + " or more it must also pass a permutation test (adjusted p below " + num(regAlpha) + ")"
	case "CST001":
		if cfg.BudgetUSD > 0 {
			return "billed minutes at list price; severity rises above the budget of $" + f2(cfg.BudgetUSD)
		}
		return "billed minutes at list price; informational while no budget is set"
	case "VTC001":
		return "a hint vtc recorded in a run record of the job artifact; one finding per kind and subject, at most 10 per run"
	}
	return ""
}
