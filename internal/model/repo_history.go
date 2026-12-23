package model

import "time"

// The rules that decide RepoCard.Health, as HealthReason.Rule names them.
const (
	HealthRuleRed       = "red"
	HealthRuleFailed24h = "failed_24h"
	HealthRuleSuccess   = "success_rate"
	HealthRulePassing   = "passing"
)

// HealthReason is the rule that decided the health of a repository and the numbers behind it.
// Branch is empty when runs of every branch were judged, and More counts the other red workflows.
type HealthReason struct {
	Rule     string     `json:"rule"`
	Branch   string     `json:"branch,omitempty"`
	Workflow string     `json:"workflow,omitempty"`
	RunID    int64      `json:"run_id,omitempty"`
	Runs     int        `json:"runs"`
	Of       int        `json:"of,omitempty"`
	Since    *time.Time `json:"since,omitempty"`
	More     int        `json:"more,omitempty"`
}

// HistoryWindow says how the histories of an overview are cut: Slots equal parts of SlotS seconds from Since.
type HistoryWindow struct {
	Since time.Time `json:"since"`
	SlotS int       `json:"slot_s"`
	Slots int       `json:"slots"`
}

// MainWorkflow is the workflow that took the most run time and its median duration, over the runs of which TellsUsual holds; BeforeS and AfterS
// are the medians of the older and the newer half of its runs, null under three runs each.
type MainWorkflow struct {
	Workflow string   `json:"workflow"`
	Runs     int      `json:"runs"`
	P50S     float64  `json:"p50_s"`
	BeforeS  *float64 `json:"before_s,omitempty"`
	AfterS   *float64 `json:"after_s,omitempty"`
}

// RepoHistory is what a repository did in each slot, oldest first: Finished counts the runs that passed or failed, P50S is the
// median duration of its main workflow, null where that did not run; the runs before slot From are not held.
type RepoHistory struct {
	From     int          `json:"from,omitempty"`
	Finished []int        `json:"finished"`
	Failed   []int        `json:"failed"`
	P50S     []*float64   `json:"p50_s"`
	Main     MainWorkflow `json:"main"`
}
