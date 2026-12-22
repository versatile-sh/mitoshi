package auth

// Outcomes of a CheckStep.
const (
	CheckOK      = "ok"
	CheckWarn    = "warn"
	CheckFail    = "fail"
	CheckSkipped = "skipped"
)

// CheckStep is one thing that was looked at before people sign in: what was found, and what to change when it is not right.
type CheckStep struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Found  string `json:"found"`
	Fix    string `json:"fix,omitempty"`
}
