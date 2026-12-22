package model

import (
	"context"
	"time"
)

// TestStatus is the outcome of one test case; failed and error both count as failures.
type TestStatus string

// The outcomes of a test case.
const (
	TestPassed  TestStatus = "passed"
	TestFailed  TestStatus = "failed"
	TestSkipped TestStatus = "skipped"
	TestError   TestStatus = "error"
)

// SourceVTC marks a test case read from a vtc run record instead of a JUnit report.
const SourceVTC = "vtc"

// TestCase is one test of a JUnit report or a vtc run record; Flaky is true when it failed and then passed inside the same report, or vtc labelled it flaky.
// Cached and Retries come from vtc records only and Message from the test reader of an extension; Project is the browser project and part of the identity.
type TestCase struct {
	Suite     string     `json:"suite"`
	Project   string     `json:"project,omitempty"`
	Name      string     `json:"name"`
	File      string     `json:"file,omitempty"`
	DurationS float64    `json:"duration_s"`
	Status    TestStatus `json:"status"`
	Flaky     bool       `json:"flaky,omitempty"`
	Cached    bool       `json:"cached,omitempty"`
	Retries   int        `json:"retries,omitempty"`
	Source    string     `json:"source,omitempty"`
	Message   string     `json:"message,omitempty"`

	Artifact   string     `json:"-"`
	ArtifactID int64      `json:"-"`
	ArtifactAt *time.Time `json:"-"`
}

// Failing reports whether the case counts as a failure.
func (c TestCase) Failing() bool { return c.Status == TestFailed || c.Status == TestError }

// RunTests is what the test reports of one run held: Artifacts is how many matching artifacts were read, VTC the run records among them,
// ByJob the cases of each sampler artifact under the job that uploaded it, unmerged; Skipped is every matching artifact or report left out.
type RunTests struct {
	Cases     []TestCase           `json:"cases"`
	Artifacts int                  `json:"artifacts"`
	VTC       []VTCRun             `json:"vtc,omitempty"`
	ByJob     map[int64][]TestCase `json:"by_job,omitempty"`
	Skipped   []CoverageNote       `json:"skipped,omitempty"`
}

// VTCUnit is one package or top-level test of a vtc record under the key vtc reads in its timing file; Cached units carry no measured time.
type VTCUnit struct {
	Key     string `json:"key"`
	Package bool   `json:"package,omitempty"`
	MS      int64  `json:"ms"`
	Pass    bool   `json:"pass"`
	Cached  bool   `json:"cached,omitempty"`
}

// VTCHint is one bottleneck vtc found in its own run.
type VTCHint struct {
	Kind     string `json:"kind"`
	Subject  string `json:"subject"`
	ImpactMS int64  `json:"impact_ms"`
	Detail   string `json:"detail"`
}

// VTCRun is what Mitoshi keeps of one vtc run record (schema vtc.run/1): the run or shard, its footprint, cache counters, hints and timed units.
// ShardIndex and ShardOf are zero for a record that is not a shard.
type VTCRun struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Gate         string    `json:"gate,omitempty"`
	Task         string    `json:"task,omitempty"`
	Branch       string    `json:"branch,omitempty"`
	Commit       string    `json:"commit,omitempty"`
	ShardIndex   int       `json:"shard_index,omitempty"`
	ShardOf      int       `json:"shard_of,omitempty"`
	Status       string    `json:"status"`
	Start        time.Time `json:"start"`
	WallMS       int64     `json:"wall_ms"`
	CPUMS        int64     `json:"cpu_ms"`
	PeakRSSKiB   int64     `json:"peak_rss_kib"`
	CacheUnits   int       `json:"cache_units"`
	CacheHits    int       `json:"cache_hits"`
	CacheSavedMS int64     `json:"cache_saved_ms"`
	Hints        []VTCHint `json:"hints,omitempty"`
	Units        []VTCUnit `json:"units,omitempty"`
}

// TestStat summarizes one test across the analysed runs; durations are seconds and exclude skipped cases.
type TestStat struct {
	Repo     string  `json:"repo"`
	Workflow string  `json:"workflow"`
	Suite    string  `json:"suite"`
	Project  string  `json:"project,omitempty"`
	Name     string  `json:"name"`
	File     string  `json:"file,omitempty"`
	Runs     int     `json:"runs"`
	Failed   int     `json:"failed"`
	Skipped  int     `json:"skipped"`
	Flaky    int     `json:"flaky"`
	P50S     float64 `json:"p50_s"`
	P95S     float64 `json:"p95_s"`
	Cached   int     `json:"cached,omitempty"`
	Retries  int     `json:"retries,omitempty"`
	VTC      bool    `json:"vtc,omitempty"`
}

// TestsCoverage says how many runs fed a tests report and how many of them carried no report; RunsUnread had one that could not be read, and Skipped says why.
type TestsCoverage struct {
	RunsConsidered     int      `json:"runs_considered"`
	RunsScanned        int      `json:"runs_scanned"`
	RunsWithReports    int      `json:"runs_with_reports"`
	RunsWithoutReports int      `json:"runs_without_reports"`
	RunsFailed         int      `json:"runs_failed"`
	Cases              int      `json:"cases"`
	Truncated          bool     `json:"truncated"`
	Pending            int      `json:"pending,omitempty"`
	Globs              []string `json:"globs"`

	RunsUnread int            `json:"runs_unread,omitempty"`
	Skipped    []CoverageNote `json:"skipped,omitempty"`
}

// TestsReport is the answer of GET /api/tests: the slowest by p95, the most failing and the flakiest tests; Quarantined holds the quarantined tests that would otherwise rank as failing or flaky.
type TestsReport struct {
	Slowest     []TestStat    `json:"slowest"`
	Failing     []TestStat    `json:"failing"`
	Flaky       []TestStat    `json:"flaky"`
	Quarantined []TestStat    `json:"quarantined"`
	Coverage    TestsCoverage `json:"coverage"`
	VTC         VTCSummary    `json:"vtc"`
}

// VTCShardSet is the shard records of one run: Balance is the slowest shard over the mean wall time.
type VTCShardSet struct {
	Repo    string  `json:"repo"`
	RunID   int64   `json:"run_id"`
	Task    string  `json:"task,omitempty"`
	Shards  int     `json:"shards"`
	MaxMS   int64   `json:"max_ms"`
	MeanMS  int64   `json:"mean_ms"`
	Balance float64 `json:"balance"`
}

// VTCSummary totals the vtc run records of the scanned runs: cache hit rate, time saved, footprint, the shard sets and the hints.
type VTCSummary struct {
	Records    int           `json:"records"`
	Runs       int           `json:"runs"`
	CacheUnits int           `json:"cache_units"`
	CacheHits  int           `json:"cache_hits"`
	HitRate    float64       `json:"hit_rate"`
	SavedMS    int64         `json:"saved_ms"`
	CPUMS      int64         `json:"cpu_ms"`
	PeakRSSKiB int64         `json:"peak_rss_kib"`
	Shards     []VTCShardSet `json:"shards"`
}

type everyJobKey struct{}

// WithEveryJobTests marks ctx so a test source reads the sampler artifact of every job of a run, past the cap a run scan keeps.
func WithEveryJobTests(ctx context.Context) context.Context {
	return context.WithValue(ctx, everyJobKey{}, true)
}

// EveryJobTests reports whether ctx asks for the sampler artifact of every job.
func EveryJobTests(ctx context.Context) bool {
	v, _ := ctx.Value(everyJobKey{}).(bool)
	return v
}
