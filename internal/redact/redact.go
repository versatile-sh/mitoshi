package redact

import (
	"fmt"
	"regexp"
	"slices"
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
	secretPatterns = []pattern{
		{contains("ghp_", "gho_", "ghu_", "ghs_", "ghr_"), regexp.MustCompile(`(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}`)},
		{contains("github_pat_"), regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`)},
		{contains("AKIA", "ASIA"), regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
		{contains("xox"), regexp.MustCompile(`xox[abprs]-[A-Za-z0-9-]{10,}`)},
		{contains("eyJ"), regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)},
		{containsBearer, regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{16,}`)},
		{contains("-----BEGIN "), regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`)},
	}
	assignment = pattern{contains(":", "="), regexp.MustCompile(`(?i)\b((?:[a-z0-9_.-]*)(?:token|secret|password|passwd|api[_-]?key|access[_-]?key))(\s*[:=]\s*)(?:"[^"\n]+"|'[^'\n]+'|[^\s"',;]+)`)}
	urlAuth    = pattern{contains("@"), regexp.MustCompile(`(?i)(https?://[^/\s:@]+:)[^/\s@]+@`)}
	email      = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+`)
)

type pattern struct {
	mayMatch func(string) bool
	re       *regexp.Regexp
}

func contains(words ...string) func(string) bool {
	return func(s string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(s, w) })
	}
}

func containsBearer(s string) bool {
	const word = "bearer"
	for i := 0; i+len(word) <= len(s); i++ {
		if (s[i] == 'b' || s[i] == 'B') && strings.EqualFold(s[i:i+len(word)], word) {
			return true
		}
	}
	return false
}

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
	for _, p := range secretPatterns {
		if p.mayMatch(s) {
			s = p.re.ReplaceAllString(s, Mask)
		}
	}
	if assignment.mayMatch(s) {
		s = assignment.re.ReplaceAllStringFunc(s, maskValue)
	}
	if urlAuth.mayMatch(s) {
		s = urlAuth.re.ReplaceAllString(s, "${1}"+Mask+"@")
	}
	return s
}

func maskValue(m string) string {
	sub := assignment.re.FindStringSubmatch(m)
	if strings.HasPrefix(strings.TrimSpace(m[len(sub[1])+len(sub[2]):]), "${{") {
		return m
	}
	return sub[1] + sub[2] + Mask
}
