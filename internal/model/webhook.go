package model

import "time"

// WebhookHealth is the webhook delivery health of one followed repository.
type WebhookHealth struct {
	Repo                string     `json:"repo"`
	Status              string     `json:"status"`
	Source              string     `json:"source"`
	LastDelivery        *time.Time `json:"last_delivery"`
	Accepted            uint64     `json:"accepted"`
	Rejected            uint64     `json:"rejected"`
	SignatureMismatches uint64     `json:"signature_mismatches"`
	LastMismatchAt      *time.Time `json:"last_mismatch_at"`
	PollIntervalS       *float64   `json:"poll_interval_s"`
	MissingEvents       []string   `json:"missing_events,omitempty"`
}
