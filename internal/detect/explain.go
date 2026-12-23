package detect

import (
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const twiceInARow = "in two measurements in a row"

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// RuleText states, with the thresholds in force, the rule that makes a detector raise a finding; it is empty for detectors without one.
func RuleText(id string, cfg model.Config) string {
	switch id {
	case "PAR001":
		return "the slowest job of a split takes more than " + longerThan(cfg.ShardRatio, "the average") + ", and at least " + dur(cfg.ShardMinGapS) + " more"
	case "PAR002":
		return "the jobs that ran one after the other up to the last one to finish; shown to explain, never as a fault"
	case "PAR004":
		return "one step takes more than " + f0(cfg.DominantStepRatio*100) + "% of its job, and at least " + dur(Param(cfg, "PAR004", "min_s", DominantStepMinS))
	case "PAR005":
		return "the same build or install step in at least " + itoa(repeatedJobs) + " jobs, and at least " + dur(repeatedS) + " in all"
	case "PAR006":
		return "a job waited " + dur(cfg.QueueMinS) + " or longer for a machine"
	case "QUE001":
		return "the slowest 5% of the jobs waited " + dur(Param(cfg, "QUE001", "p95_s", queueP95DefaultS)) + " or longer for one kind of machine, with at least " + f0(Param(cfg, "QUE001", "min_jobs", queueMinJobs)) + " such jobs in the run"
	case "SET001":
		return "setting up tools takes more than " + f0(Param(cfg, "SET001", "share", 0.25)*100) + "% of a job that runs at least " + dur(Param(cfg, "SET001", "min_job_s", 60))
	case "CAC001":
		return "a cache step of at least " + dur(Param(cfg, "CAC001", "step_min_s", CacheStepMinS)) + ", and " + dur(Param(cfg, "CAC001", "total_min_s", CacheTotalMinS)) + " in all for steps of that name"
	case "RES001":
		return "the processor is less than " + f0(Param(cfg, "RES001", "cpu_avg_pct", 25)) + "% busy over the whole job, on a machine with " + f0(Param(cfg, "RES001", "min_cores", 4)) + " or more cores, in a job of at least " + dur(Param(cfg, "RES001", "min_job_s", 120))
	case "RES002":
		return "the processor is at least 90% busy, or work waits for it 20% of the time, " + twiceInARow
	case "RES003":
		return "memory is at least 90% full, or work waits for it 10% of the time, " + twiceInARow + "; or the system stopped a process for lack of memory"
	case "RES004":
		return "the processor or the work waits for the disk 20% of the time, " + twiceInARow
	case "REL003":
		return "a job uses at least " + f0(cfg.TimeoutRatio*100) + "% of its time limit, or GitHub stopped it there"
	case "REG001":
		return "at least " + f0(cfg.RegressionPct) + "% and " + dur(cfg.RegressionMinS) + " longer than usual, the middle one of " + itoa(regMinHistory) + " or more earlier runs (median). With " + itoa(regTestHistory) + " or more it must also be more than chance (permutation test, adjusted p below " + num(regAlpha) + "). The time lost says how severe it is: " + severityText(cfg)
	case "CST001":
		if cfg.BudgetUSD > 0 {
			return "the minutes of a run at list price; more severe above the budget of " + dollars(cfg.BudgetUSD)
		}
		return "the minutes of a run at list price; only for information as long as no budget is set"
	case "VTC001":
		return "a hint that vtc wrote into its own record of the run; one per kind and place, at most " + itoa(maxVTCFindings) + " per run"
	}
	return ""
}

func severityText(cfg model.Config) string {
	var said []string
	for _, l := range regLimits(cfg) {
		said = append(said, l.severity+" from "+dur(l.lost)+", or from "+dur(l.atLeast)+" when it took "+f0(l.pct)+"% longer or more")
	}
	return strings.Join(said, "; ")
}
