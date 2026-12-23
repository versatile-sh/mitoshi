package model

import "time"

// Freshness is how old an answer is: At is when the provider last confirmed its oldest piece, nil when no piece can change, and Reading counts the pieces that are being checked behind the answer.
type Freshness struct {
	At      *time.Time `json:"at,omitempty"`
	Reading int        `json:"reading,omitempty"`
}
