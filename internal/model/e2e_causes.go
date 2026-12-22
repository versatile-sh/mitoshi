package model

// E2ECause is one cause of the failed and flaky tests of one tool, with the whole text of one of its failures, which is untrusted.
// Tests has the first of the Total tests it broke; ID and Error are empty for the failed tests whose report has no message.
type E2ECause struct {
	ID        string         `json:"id,omitempty"`
	Framework string         `json:"framework"`
	Error     E2EError       `json:"error"`
	Total     int            `json:"total"`
	Tests     []E2ECauseTest `json:"tests"`
}

// E2ECauseTest is one test that a cause broke, with its states as in E2ETest.
type E2ECauseTest struct {
	E2ETestName
	Line        int        `json:"line,omitempty"`
	Outcome     E2EOutcome `json:"outcome"`
	Failure     string     `json:"failure,omitempty"`
	Broken      bool       `json:"broken,omitempty"`
	Quarantined bool       `json:"quarantined,omitempty"`
}

// E2ECauses is the answer of GET /api/run/e2e/causes: the first of the Total causes of a run, the ones that broke most tests first.
type E2ECauses struct {
	Causes []E2ECause `json:"causes"`
	Total  int        `json:"total"`
}
