package model

import "time"

// FlakyTest ranks one test that failed and passed on the same commit.
// Flips counts the commits that flipped out of SHAs commits observed, FlipRate is their ratio and LastFlip the time of the newest flip.
type FlakyTest struct {
	Repo        string           `json:"repo"`
	Workflow    string           `json:"workflow"`
	Suite       string           `json:"suite"`
	Project     string           `json:"project,omitempty"`
	Name        string           `json:"name"`
	File        string           `json:"file,omitempty"`
	Runs        int              `json:"runs"`
	SHAs        int              `json:"shas"`
	Flips       int              `json:"flips"`
	FlipRate    float64          `json:"flip_rate"`
	LastSeen    time.Time        `json:"last_seen"`
	LastFlip    time.Time        `json:"last_flip"`
	Quarantined bool             `json:"quarantined"`
	Quarantine  *QuarantineEntry `json:"quarantine,omitempty"`
}

// FlakyReport is the answer of GET /api/flaky: the flakiest tests, then the quarantined ones with their latest numbers.
type FlakyReport struct {
	Tests       []FlakyTest   `json:"tests"`
	Quarantined []FlakyTest   `json:"quarantined"`
	Coverage    TestsCoverage `json:"coverage"`
}

// FlakyObservation is one run's outcome of one test; Flip marks a run whose commit both failed and passed.
// Retried is true when the report of the run itself shows the test failing and then passing.
type FlakyObservation struct {
	RunID     int64      `json:"run_id"`
	Attempt   int        `json:"attempt"`
	RunNumber int        `json:"run_number,omitempty"`
	Project   string     `json:"project,omitempty"`
	SHA       string     `json:"sha,omitempty"`
	Workflow  string     `json:"workflow"`
	Branch    string     `json:"branch,omitempty"`
	At        time.Time  `json:"at"`
	Status    TestStatus `json:"status"`
	Flip      bool       `json:"flip"`
	Retried   bool       `json:"retried,omitempty"`
}

// FlakyHistory is the answer of GET /api/flaky/history: every observation of one test, newest first.
type FlakyHistory struct {
	Repo         string             `json:"repo"`
	Suite        string             `json:"suite"`
	Project      string             `json:"project,omitempty"`
	Name         string             `json:"name"`
	Observations []FlakyObservation `json:"observations"`
	Quarantine   *QuarantineEntry   `json:"quarantine,omitempty"`
	Coverage     TestsCoverage      `json:"coverage"`
}
