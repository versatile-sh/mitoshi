package redact

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	// Mask replaces every redacted span.
	Mask = "[redacted]"
	// MaxExtraPatterns is the most operator patterns a Redactor accepts.
	MaxExtraPatterns = 32
	// MaxPatternLen is the longest operator pattern, in bytes.
	MaxPatternLen = 256
)

var (
	secretPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`),
		regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
		regexp.MustCompile(`xox[abprs]-[A-Za-z0-9-]{10,}`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`),
		regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{16,}`),
		regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`),
	}
	assignment = regexp.MustCompile(`(?i)\b((?:[a-z0-9_.-]*)(?:token|secret|password|passwd|api[_-]?key|access[_-]?key))(\s*[:=]\s*)(?:"[^"\n]+"|'[^'\n]+'|[^\s"',;]+)`)
	urlAuth    = regexp.MustCompile(`(?i)(https?://[^/\s:@]+:)[^/\s@]+@`)
	email      = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+`)
)

// Options configures a Redactor; the zero value is the built-in credential redaction.
type Options struct {
	ExtraPatterns []string
	MaskEmail     bool
}

// Redactor masks credentials, operator patterns and optionally email addresses; it is safe for concurrent use.
type Redactor struct {
	extra     []*regexp.Regexp
	maskEmail bool
}

// New compiles opt; a pattern that is empty, too long, too many, invalid RE2 or able to match nothing is an error.
func New(opt Options) (*Redactor, error) {
	if len(opt.ExtraPatterns) > MaxExtraPatterns {
		return nil, fmt.Errorf("redact: at most %d extra patterns", MaxExtraPatterns)
	}
	r := &Redactor{maskEmail: opt.MaskEmail}
	for i, p := range opt.ExtraPatterns {
		if strings.TrimSpace(p) == "" {
			return nil, fmt.Errorf("redact: extra pattern %d is empty", i)
		}
		if len(p) > MaxPatternLen {
			return nil, fmt.Errorf("redact: extra pattern %d is longer than %d bytes", i, MaxPatternLen)
		}
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("redact: extra pattern %d: %v", i, err)
		}
		if re.MatchString("") {
			return nil, fmt.Errorf("redact: extra pattern %d matches the empty string", i)
		}
		r.extra = append(r.extra, re)
	}
	return r, nil
}

// Redact masks s; a nil Redactor applies the built-in credential patterns only.
func (r *Redactor) Redact(s string) string {
	s = Redact(s)
	if r == nil {
		return s
	}
	for _, re := range r.extra {
		s = re.ReplaceAllString(s, Mask)
	}
	if r.maskEmail {
		s = email.ReplaceAllString(s, Mask)
	}
	return s
}

// Redact replaces anything that looks like a credential in s with [redacted].
func Redact(s string) string {
	for _, re := range secretPatterns {
		s = re.ReplaceAllString(s, Mask)
	}
	s = assignment.ReplaceAllStringFunc(s, func(m string) string {
		sub := assignment.FindStringSubmatch(m)
		if strings.HasPrefix(strings.TrimSpace(m[len(sub[1])+len(sub[2]):]), "${{") {
			return m
		}
		return sub[1] + sub[2] + Mask
	})
	return urlAuth.ReplaceAllString(s, "${1}"+Mask+"@")
}
