package provider

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/httpretry"
)

// ErrorKind classifies a provider failure so callers never parse messages.
type ErrorKind string

// The normalized error kinds.
const (
	ErrRateLimited    ErrorKind = "rate_limited"
	ErrOverloaded     ErrorKind = "overloaded"
	ErrUnauthorized   ErrorKind = "unauthorized"
	ErrInvalidRequest ErrorKind = "invalid_request"
	ErrServer         ErrorKind = "server_error"
	ErrNetwork        ErrorKind = "network"
	ErrProtocol       ErrorKind = "protocol"
)

const errorBodyCap = 4096

// Error is a normalized provider failure; its message is truncated and redacted and never holds a key or the request body.
type Error struct {
	Provider   string
	Kind       ErrorKind
	Status     int
	Message    string
	RetryAfter time.Duration
}

// Error implements error.
func (e *Error) Error() string {
	s := fmt.Sprintf("provider %s: %s", e.Provider, e.Kind)
	if e.Status != 0 {
		s += " (" + strconv.Itoa(e.Status) + ")"
	}
	if e.Message != "" {
		s += ": " + e.Message
	}
	if e.RetryAfter > 0 {
		s += ", retry after " + e.RetryAfter.String()
	}
	return s
}

// Retryable reports whether the same request may succeed later.
func (e *Error) Retryable() bool {
	switch e.Kind {
	case ErrRateLimited, ErrOverloaded, ErrServer, ErrNetwork:
		return true
	}
	return false
}

// IsKind reports whether err is a provider Error of kind k.
func IsKind(err error, k ErrorKind) bool {
	var pe *Error
	return errors.As(err, &pe) && pe.Kind == k
}

// KindForStatus maps an HTTP status to an ErrorKind.
func KindForStatus(status int) ErrorKind {
	switch {
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	case status == 529 || status == http.StatusServiceUnavailable:
		return ErrOverloaded
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return ErrUnauthorized
	case status >= 500:
		return ErrServer
	case status >= 400:
		return ErrInvalidRequest
	}
	return ErrProtocol
}

// Scrubber removes credentials and caps length before text reaches an error or a log.
type Scrubber func(string) string

// NewScrubber masks every non-empty secret literally, then applies redact, then truncates to max runes.
func NewScrubber(redact func(string) string, max int, secrets ...string) Scrubber {
	return func(s string) string {
		for _, sec := range secrets {
			if sec != "" {
				s = strings.ReplaceAll(s, sec, "[redacted]")
			}
		}
		if redact != nil {
			s = redact(s)
		}
		s = strings.Join(strings.Fields(s), " ")
		if r := []rune(s); len(r) > max {
			s = string(r[:max]) + "..."
		}
		return s
	}
}

// ReadErrorBody reads at most 4 KiB of an error response.
func ReadErrorBody(resp *http.Response) string {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodyCap))
	return string(b)
}

// ErrorMessageCap is the longest message an Error carries.
const ErrorMessageCap = 240

// ParseRetryAfter reads a Retry-After header given in seconds or as an HTTP-date, capped at one hour.
func ParseRetryAfter(h http.Header) time.Duration { return httpretry.After(h, time.Now()) }

// StreamReadError classifies a failure while reading a response stream: an oversized event is a protocol failure that must not be retried, anything else is a network failure.
func StreamReadError(providerID string, err error, scrub func(string) string) *Error {
	kind := ErrNetwork
	if errors.Is(err, bufio.ErrTooLong) {
		kind = ErrProtocol
	}
	return &Error{Provider: providerID, Kind: kind, Message: scrub(err.Error())}
}
