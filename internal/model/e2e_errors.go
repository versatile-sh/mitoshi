package model

// E2ERunFailures is one stored run of one tool without its tests: its summary and the causes of its failures.
type E2ERunFailures struct {
	Run    E2ERunSummary     `json:"run"`
	Groups []E2EFailureGroup `json:"groups"`
}
