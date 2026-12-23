package model

// ReadState says how much of what a report is made from was read: the repositories it covers, those read, those still being read and those that could not be, and why in a plain sentence.
// Skipped are the ones past the most a report reads, and RetryAfterS is in how many seconds those that could not be read are tried again, left out where another try would end the same.
type ReadState struct {
	Repositories int    `json:"repositories"`
	Read         int    `json:"read"`
	Pending      int    `json:"pending"`
	Unavailable  int    `json:"unavailable"`
	Skipped      int    `json:"skipped"`
	Reason       string `json:"reason,omitempty"`
	RetryAfterS  int    `json:"retry_after_s,omitempty"`
}
