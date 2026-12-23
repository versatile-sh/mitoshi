package model

import "net/http"

// ProblemTypeBase is the prefix of every problem type URI.
const ProblemTypeBase = "https://mitoshi.versatile.sh/problems/"

// Problem codes of the standard error envelope.
const (
	CodeNotFound            = "not_found"
	CodeForbidden           = "forbidden"
	CodeUnauthenticated     = "unauthenticated"
	CodeRateLimited         = "rate_limited"
	CodeUpstreamUnavailable = "upstream_unavailable"
	CodeBadRequest          = "bad_request"
	CodeTooManyValues       = "too_many_values"
	CodeNotLinked           = "not_linked"
	CodeConflict            = "conflict"
	CodeInternal            = "internal"
	CodeTimedOut            = "timed_out"
)

// Problem is the RFC 9457 problem+json body of every API error.
type Problem struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Status      int    `json:"status"`
	Detail      string `json:"detail"`
	Code        string `json:"code"`
	Instance    string `json:"instance"`
	RequestID   string `json:"request_id"`
	RetryAfterS int    `json:"retry_after_s,omitempty"`
	PausedUntil string `json:"paused_until,omitempty"`
}

// ProblemCodeFor maps an HTTP status to its problem code.
func ProblemCodeFor(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return CodeUnauthenticated
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusConflict:
		return CodeConflict
	case http.StatusTooManyRequests:
		return CodeRateLimited
	case http.StatusBadGateway, http.StatusServiceUnavailable:
		return CodeUpstreamUnavailable
	case http.StatusGatewayTimeout:
		return CodeTimedOut
	}
	if status >= 400 && status < 500 {
		return CodeBadRequest
	}
	return CodeInternal
}

// NewProblem builds the envelope for status and code; an empty code is derived from the status.
func NewProblem(status int, code, detail, instance, requestID string) Problem {
	if code == "" {
		code = ProblemCodeFor(status)
	}
	return Problem{
		Type: ProblemTypeBase + code, Title: http.StatusText(status), Status: status,
		Detail: detail, Code: code, Instance: instance, RequestID: requestID,
	}
}
