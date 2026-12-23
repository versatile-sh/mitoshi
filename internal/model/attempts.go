package model

import "time"

// RunAttempt is one attempt of a run as the attempt picker lists it.
type RunAttempt struct {
	Attempt    int        `json:"attempt"`
	Status     Status     `json:"status"`
	Conclusion Conclusion `json:"conclusion,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	Actor      string     `json:"actor,omitempty"`
}

// RunAttempts is the answer of GET /api/run/attempts, newest attempt first.
type RunAttempts struct {
	Attempts []RunAttempt `json:"attempts"`
	Freshness
}

// AttemptOf projects a run onto its picker entry.
func AttemptOf(r Run) RunAttempt {
	return RunAttempt{Attempt: r.Attempt, Status: r.Status, Conclusion: r.Conclusion, CreatedAt: r.CreatedAt, StartedAt: r.StartedAt, Actor: r.Actor}
}
