package model

// TestStatus is the outcome of one test case; failed and error both count as failures.
type TestStatus string

// The outcomes of a test case.
const (
	TestPassed  TestStatus = "passed"
	TestFailed  TestStatus = "failed"
	TestSkipped TestStatus = "skipped"
	TestError   TestStatus = "error"
)

// TestCase is one test of a JUnit report; Flaky is true when it failed and then passed inside the same report.
type TestCase struct {
	Suite     string     `json:"suite"`
	Name      string     `json:"name"`
	File      string     `json:"file,omitempty"`
	DurationS float64    `json:"duration_s"`
	Status    TestStatus `json:"status"`
	Flaky     bool       `json:"flaky,omitempty"`
}

// Failing reports whether the case counts as a failure.
func (c TestCase) Failing() bool { return c.Status == TestFailed || c.Status == TestError }

// RunTests is what the test reports of one run held: Artifacts is how many matching artifacts were read.
type RunTests struct {
	Cases     []TestCase `json:"cases"`
	Artifacts int        `json:"artifacts"`
}

// TestStat summarizes one test across the analysed runs; durations are seconds and exclude skipped cases.
type TestStat struct {
	Repo     string  `json:"repo"`
	Workflow string  `json:"workflow"`
	Suite    string  `json:"suite"`
	Name     string  `json:"name"`
	File     string  `json:"file,omitempty"`
	Runs     int     `json:"runs"`
	Failed   int     `json:"failed"`
	Skipped  int     `json:"skipped"`
	Flaky    int     `json:"flaky"`
	P50S     float64 `json:"p50_s"`
	P95S     float64 `json:"p95_s"`
}

// TestsCoverage says how many runs fed a tests report and how many of them carried no JUnit report.
type TestsCoverage struct {
	RunsConsidered     int      `json:"runs_considered"`
	RunsScanned        int      `json:"runs_scanned"`
	RunsWithReports    int      `json:"runs_with_reports"`
	RunsWithoutReports int      `json:"runs_without_reports"`
	RunsFailed         int      `json:"runs_failed"`
	Cases              int      `json:"cases"`
	Truncated          bool     `json:"truncated"`
	Globs              []string `json:"globs"`
}

// TestsReport is the answer of GET /api/tests: the slowest by p95, the most failing and the flakiest tests; Quarantined holds the quarantined tests that would otherwise rank as failing or flaky.
type TestsReport struct {
	Slowest     []TestStat    `json:"slowest"`
	Failing     []TestStat    `json:"failing"`
	Flaky       []TestStat    `json:"flaky"`
	Quarantined []TestStat    `json:"quarantined"`
	Coverage    TestsCoverage `json:"coverage"`
}
