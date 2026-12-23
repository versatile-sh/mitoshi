package model

// FailedJob is one failed job of a run and the first step that failed in it. Both names come from the workflow and are untrusted text.
type FailedJob struct {
	Name     string `json:"name"`
	Step     string `json:"step,omitempty"`
	TimedOut bool   `json:"timed_out,omitempty"`
}

// FailureCause is one reason that runs fail, named the same in every run it hits; Repo is empty when repositories share it, as a network error.
// Rule is the check of a linter that found it, when its line names one; Title, Rule, Test, File and Message come from CI output and are untrusted text.
type FailureCause struct {
	Kind    string `json:"kind"`
	Repo    string `json:"repo,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Rule    string `json:"rule,omitempty"`
	Title   string `json:"title"`
	Test    string `json:"test,omitempty"`
	File    string `json:"file,omitempty"`
	Message string `json:"message,omitempty"`
	Hint    string `json:"hint,omitempty"`
}

// CauseHit says that a cause failed a run: Cause is its place in FailuresReport.Causes, Jobs are the jobs it failed and Lines those of its file where this run found it.
// Flaky means that the same commit also passed.
type CauseHit struct {
	Cause int      `json:"cause"`
	Jobs  []string `json:"jobs"`
	Lines []int    `json:"lines,omitempty"`
	Flaky bool     `json:"flaky,omitempty"`
}

// FailedRun is one failed run: Read reports that its analysis is known, and Jobs stays empty while nobody read its jobs.
type FailedRun struct {
	RunRef
	Read bool        `json:"read"`
	Jobs []FailedJob `json:"jobs"`
	Hits []CauseHit  `json:"hits"`
}

// FailuresCoverage counts the failed runs of the window, the ones whose causes are known, the ones being read from GitHub and the ones still being opened from the store.
type FailuresCoverage struct {
	Failed    int  `json:"failed"`
	Read      int  `json:"read"`
	Reading   int  `json:"reading,omitempty"`
	Pending   int  `json:"pending,omitempty"`
	Truncated bool `json:"truncated"`
}

// FailuresReport is the answer of GET /api/failures, newest run first.
type FailuresReport struct {
	Causes   []FailureCause   `json:"causes"`
	Runs     []FailedRun      `json:"runs"`
	Coverage FailuresCoverage `json:"coverage"`
}

// RunsRead is the answer of POST /api/runs/read: how many finished runs it started to read and how many still wait.
type RunsRead struct {
	Started int `json:"started"`
	Left    int `json:"left"`
}
