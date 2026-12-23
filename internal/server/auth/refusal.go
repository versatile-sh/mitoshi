package auth

import (
	"errors"
	"fmt"
	"strings"
)

// Stable words for why a sign-in did not happen; they reach the log, the audit trail and the sign-in page.
const (
	ReasonUnreachable = "provider_unreachable"
	ReasonIssuer      = "issuer_mismatch"
	ReasonClient      = "client_refused"
	ReasonCode        = "code_refused"
	ReasonToken       = "token_invalid"
	ReasonClock       = "token_expired"
	ReasonNonce       = "nonce_mismatch"
	ReasonNoAuthTime  = "auth_time_missing"
	ReasonTooOld      = "sign_in_too_old"
	ReasonLevel       = "level_too_low"
	ReasonDenied      = "provider_denied"
	ReasonState       = "sign_in_expired"
	ReasonGitHub      = "github_refused"
	ReasonBlocked     = "account_blocked"
	ReasonStore       = "session_not_stored"
	ReasonTaken       = "github_account_taken"
	ReasonOther       = "another_github_account"
	ReasonPinned      = "github_account_pinned"
	ReasonUnknown     = "unknown"
	reasonNoProvider  = "provider_removed"
	reasonNoAccess    = "no_access"
)

const (
	maxErrorWord = 64
	maxErrorText = 200
)

// Refusal is why a provider, or its answer, did not sign somebody in; Detail is for the operator and never holds a secret.
type Refusal struct {
	Code   string
	Detail string
}

// Error is the code and the detail.
func (r *Refusal) Error() string {
	if r.Detail == "" {
		return r.Code
	}
	return r.Code + ": " + r.Detail
}

// ReasonOf is the stable word of err, or unknown.
func ReasonOf(err error) string {
	var r *Refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return ReasonUnknown
}

type noAccess struct{ groups int }

func (e *noAccess) Error() string {
	return fmt.Sprintf("%s; the provider sent %d groups", errNoAccess, e.groups)
}

func (e *noAccess) Unwrap() error { return errNoAccess }

// ErrorWord keeps an error code of a provider only when it looks like one, so that the text of another side never reaches a log as it is.
func ErrorWord(s string) string {
	plain := func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
	}
	if s == "" || len(s) > maxErrorWord || strings.ContainsFunc(s, func(r rune) bool { return !plain(r) }) {
		return "without a known error"
	}
	return s
}

// ErrorText is the explanation of a provider made safe for a log: one line of printable characters, cut at a limit.
func ErrorText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= maxErrorText {
			break
		}
		if r < ' ' || r > '~' {
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func denial(kind, code, text string) error {
	switch code {
	case "":
		return &Refusal{Code: ReasonState}
	case "unmet_authentication_requirements":
		return &Refusal{Code: ReasonLevel, Detail: code}
	}
	detail := ErrorWord(code)
	if text = ErrorText(text); text != "" {
		detail += ": " + fmt.Sprintf("%q", text)
	}
	if kind != kindIDP {
		return &Refusal{Code: ReasonGitHub, Detail: "GitHub answered " + detail}
	}
	return &Refusal{Code: ReasonDenied, Detail: detail}
}
