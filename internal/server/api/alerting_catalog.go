package api

type paramInfo struct {
	Key     string
	def     float64
	unit    string
	meaning string
}

type detectorInfo struct {
	Category string
	Title    string
	Summary  string
	Params   []paramInfo
}

const catDuration = "duration"

// CatSharding is the alerting category of sharding detectors.
const CatSharding = "sharding"

const catCache = "cache"

const catResources = "resources"

const catFailures = "failures"

const catOps = "ops"

// DetectorCatalog describes every detector the alerting view can list, keyed by detector id.
var DetectorCatalog = map[string]detectorInfo{
	"PAR001": {CatSharding, "Shard imbalance", "Flags parallel shards where the slowest job runs far longer than the group mean, so the run waits on one straggler.", []paramInfo{
		{"ratio", 1.25, "x", "Slowest job over the group mean that counts as imbalanced."},
		{"gap_s", 30, "s", "Smallest gap between the slowest job and the mean worth reporting."},
	}},
	"PAR002": {catDuration, "Critical path", "Names the chain of jobs that sets the end of the run; speeding up a job off that chain saves nothing.", nil},
	"PAR004": {catDuration, "Dominant step", "Flags a step that takes most of its job and is long enough to be worth splitting or caching.", []paramInfo{
		{"ratio", 0.5, "share", "Share of the job a single step takes."},
		{"min_s", 120, "s", "Shortest step worth reporting."},
	}},
	"PAR005": {CatSharding, "Duplicate work", "Finds the same step repeated across jobs of one run: work that could run once and be shared.", nil},
	"PAR006": {catDuration, "Queue wait", "Flags runs whose jobs waited a long time for a runner before they started.", []paramInfo{
		{"min_s", 60, "s", "Total queue wait before it is reported."},
	}},
	"QUE001": {catDuration, "Queue wait p95", "Flags runner labels where the slowest jobs of a run waited long for a runner, the sign of a saturated pool.", []paramInfo{
		{"p95_s", 120, "s", "p95 queue wait of one runner label in a run that counts as saturated."},
		{"min_jobs", 3, "jobs", "Fewest started jobs of a label in a run before its p95 is judged."},
	}},
	"SET001": {catDuration, "Setup overhead", "Flags jobs that spend a large share of their time on setup before the real work starts.", []paramInfo{
		{"share", 0.25, "share", "Share of the job spent on setup steps."},
		{"min_job_s", 60, "s", "Shortest job worth checking."},
	}},
	"CAC001": {catCache, "Cache cost", "Flags cache restore or save steps that take long enough to cost more than they save.", []paramInfo{
		{"step_min_s", 30, "s", "Shortest single cache step worth reporting."},
		{"total_min_s", 60, "s", "Shortest total cache time of a job worth reporting."},
	}},
	"RES001": {catResources, "Idle runner", "Flags large runners that stayed mostly idle, so a smaller one would do the same job for less.", []paramInfo{
		{"min_job_s", 120, "s", "Shortest job worth checking."},
		{"cpu_avg_pct", 25, "%", "Average CPU below which the runner counts as idle."},
		{"min_cores", 4, "cores", "Smallest runner worth checking."},
	}},
	"RES002": {catResources, "CPU saturation", "Flags jobs whose CPU stayed pinned, where a bigger runner or more parallelism would shorten them.", nil},
	"RES003": {catResources, "Memory pressure", "Flags jobs that came close to running out of memory, which risks swapping and killed processes.", nil},
	"RES004": {catResources, "I/O bound", "Flags jobs that waited on disk or network more than they computed.", nil},
	"REL003": {catDuration, "Timeout proximity", "Flags jobs that used most of their timeout, before they start timing out for real.", []paramInfo{
		{"ratio", 0.85, "share", "Share of the timeout a job has used."},
	}},
	"REG001": {catDuration, "Regression", "Flags steps that got slower than their own recent history by a set percentage.", []paramInfo{
		{"pct", 15, "%", "How much slower than the baseline counts as a regression."},
		{"min_s", 20, "s", "Smallest slowdown worth reporting."},
		{"history_runs", 10, "runs", "Earlier runs of the same workflow that form the baseline."},
	}},
	"CST001": {catOps, "Cost budget", "Flags runs whose billed runner cost passes a budget you set; off until a budget is set.", []paramInfo{
		{"budget_usd", 0, "usd", "Runner cost of one run above which a finding is raised. 0 turns it off."},
	}},
	"FAIL001": {catFailures, "Test failure", "Reports failed tests found in the job logs.", nil},
	"FAIL002": {catFailures, "Lint failure", "Reports lint errors found in the job logs.", nil},
	"FAIL003": {catFailures, "Build failure", "Reports compile and build errors found in the job logs.", nil},
	"FAIL004": {catFailures, "Infrastructure failure", "Reports runner shutdowns, lost communication, full disks and out-of-memory kills.", nil},
	"FAIL005": {catFailures, "Dependency or network failure", "Reports failed downloads, registry errors and rate limits.", nil},
	"FAIL006": {catFailures, "Permission or secret failure", "Reports denied access, bad credentials and missing secrets.", nil},
	"FAIL007": {catFailures, "Flaky failure", "Reports failures that passed on a re-run of the same commit.", nil},
	"OPS001":  {catOps, "Webhook delivery", "Flags webhook deliveries that failed or never arrived, which leaves runs missing from the dashboard.", nil},
	"OPS002":  {catOps, "Runner availability", "Flags runs queued for too long or a runner that went offline.", nil},
	"VTC001":  {catDuration, "vtc hint", "Reports the bottlenecks vtc found in its own run, read from the run records of the sampler artifact.", nil},
}

func infoOf(id string) detectorInfo {
	if info, ok := DetectorCatalog[id]; ok {
		return info
	}
	return detectorInfo{Category: catOps, Title: id, Summary: "A detector added through the Go extension point."}
}
