package model

import "time"

// E2ERunFailures is the short form of one stored run of one tool: its summary, the causes of its failures and the names of the tests they hit.
type E2ERunFailures struct {
	Run    E2ERunSummary     `json:"run"`
	Groups []E2EFailureGroup `json:"groups"`
	Tests  []E2ETestName     `json:"tests"`
}

// E2ETestName names one test of one project; its text is untrusted.
type E2ETestName struct {
	ID        string   `json:"id"`
	Spec      string   `json:"spec"`
	Project   string   `json:"project"`
	TitlePath []string `json:"title_path"`
}

// E2EErrorRun is the run attempt an error was last seen in.
type E2EErrorRun struct {
	RunID      int64  `json:"run_id"`
	RunAttempt int    `json:"run_attempt"`
	RunNumber  int    `json:"run_number,omitempty"`
	Workflow   string `json:"workflow"`
	Branch     string `json:"branch"`
	SHA        string `json:"sha"`
}

// E2EErrorStat is one cause of failures of one repository over a window: Count is failed attempts, DurationMS their time, nil when no report had it.
// Message is untrusted text, left out when the caller may not read errors; Tests and Runs count the different ones it hit.
type E2EErrorStat struct {
	Repo       string      `json:"repo"`
	ID         string      `json:"id"`
	Rule       int         `json:"rule"`
	Frameworks []string    `json:"frameworks"`
	Message    string      `json:"message,omitempty"`
	Count      int         `json:"count"`
	Tests      int         `json:"tests"`
	Runs       int         `json:"runs"`
	DurationMS *int64      `json:"duration_ms"`
	FirstAt    time.Time   `json:"first_at"`
	LastAt     time.Time   `json:"last_at"`
	Last       E2EErrorRun `json:"last_run"`
}

// E2EErrors is the answer of GET /api/e2e/errors, most frequent first. Failures counts every failed attempt with a cause in the window,
// and CanReadText is false when a repository in it hides the text of its errors from the caller.
type E2EErrors struct {
	Errors      []E2EErrorStat `json:"errors"`
	Total       int            `json:"total"`
	Failures    int            `json:"failures"`
	CanReadText bool           `json:"can_read_text"`
	Coverage    E2ECoverage    `json:"coverage"`
	Next        string         `json:"next,omitempty"`
}

// E2EErrorTest is one test an error hit: in how many runs, when, and the newest of them.
type E2EErrorTest struct {
	E2ETestName
	Framework string      `json:"framework"`
	Runs      int         `json:"runs"`
	FirstAt   time.Time   `json:"first_at"`
	LastAt    time.Time   `json:"last_at"`
	Last      E2EErrorRun `json:"last_run"`
}

// E2EErrorTests is the answer of GET /api/e2e/errors/tests; Error is nil when no run of the window had it.
type E2EErrorTests struct {
	Error    *E2EErrorStat  `json:"error"`
	Tests    []E2EErrorTest `json:"tests"`
	Total    int            `json:"total"`
	Coverage E2ECoverage    `json:"coverage"`
	Next     string         `json:"next,omitempty"`
}

// Failures returns the short form of one run of the record.
func (r E2ERecord) Failures(run E2ERun) E2ERunFailures {
	out := E2ERunFailures{Run: r.Summary(run), Groups: run.FailureGroups, Tests: []E2ETestName{}}
	hit := map[string]bool{}
	for _, g := range run.FailureGroups {
		for _, id := range g.Tests {
			hit[id] = true
		}
	}
	for _, t := range run.Tests {
		if hit[t.ID] {
			out.Tests = append(out.Tests, E2ETestName{ID: t.ID, Spec: t.Spec, Project: t.Project, TitlePath: t.TitlePath})
		}
	}
	return out
}
