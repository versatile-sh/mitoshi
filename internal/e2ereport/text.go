package e2ereport

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/redact"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxTitle   = 512
	maxTitles  = 20
	maxMessage = 8 << 10
	maxStack   = 32 << 10
	maxSnippet = 4 << 10
	maxGroup   = 512
	maxTags    = 20

	// FingerprintRule is the version of the normalisation behind a failure group id; a change of the rule changes the version.
	FingerprintRule = 1
)

// TestID identifies a test across runs by tool, project, spec path and title path; the line number is left out so edits keep the history.
func TestID(framework, project, spec string, titles []string) string {
	return hash(32, append([]string{framework, project, spec}, titles...)...)
}

type digest [16]byte

func digestOf(parts ...string) digest {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return digest(sum[:16])
}

func hash(n int, parts ...string) string {
	d := digestOf(parts...)
	return hex.EncodeToString(d[:n/2])
}

func clean(s string, limit int, multiline bool) string {
	if s == "" {
		return ""
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' && multiline, r == '\t':
			return r
		case r == '\n':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, diag.StripANSI(textx.Clip(s, limit*2)))
	return strings.Clone(textx.Clip(redact.Redact(s), limit))
}

func line(s string) string {
	s = clean(s, maxTitle, false)
	if t := strings.TrimSpace(s); len(t) < len(s) {
		return strings.Clone(t)
	}
	return s
}

func slashed(p string) string { return line(strings.TrimPrefix(strings.ReplaceAll(p, `\`, "/"), "./")) }

func titlesOf(in []string) []string {
	out := make([]string, 0, len(in))
	for _, t := range in {
		if t = line(t); t != "" && len(out) < maxTitles {
			out = append(out, t)
		}
	}
	return out
}

func tagsOf(in []string) []string {
	var out []string
	for _, t := range in {
		if t = line(strings.TrimPrefix(t, "@")); t != "" && !slices.Contains(out, t) && len(out) < maxTags {
			out = append(out, t)
		}
	}
	return out
}

func newError(message, stack, snippet, file string, at int) model.E2EError {
	return model.E2EError{
		Message: clean(message, maxMessage, true), Stack: clean(stack, maxStack, true), Snippet: clean(snippet, maxSnippet, true),
		File: slashed(file), Line: max(at, 0),
	}
}

var volatile = []struct {
	re *regexp.Regexp
	by string
}{
	{regexp.MustCompile(`(https?)://[^/\s"')]+`), "$1://<host>"},
	{regexp.MustCompile(`\?[^\s"')]*=[^\s"')]*`), "?<query>"},
	{regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`), "<id>"},
	{regexp.MustCompile(`\b\d{4}-\d\d-\d\d[T ]\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:?\d\d)?`), "<time>"},
	{regexp.MustCompile(`(?i)\b\d+(\.\d+)?\s?(ms|s|seconds?|milliseconds?)\b`), "<duration>"},
	{regexp.MustCompile(`(?i)\b(0x)?[0-9a-f]*\d[0-9a-f]*[a-f][0-9a-f]{6,}\b|\b(0x)?[0-9a-f]*[a-f][0-9a-f]*\d[0-9a-f]{6,}\b`), "<id>"},
	{regexp.MustCompile(`\d{3,}`), "<n>"},
}

func normalise(message string) string {
	var kept []string
	for i, l := range strings.Split(message, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case l == "":
			continue
		case i == 0 || len(kept) == 0:
		case strings.HasPrefix(l, "Locator:"), strings.HasPrefix(l, "Expected"):
		default:
			continue
		}
		kept = append(kept, strings.Join(strings.Fields(l), " "))
	}
	s := textx.Clip(strings.Join(kept, "\n"), 4*maxGroup)
	for _, v := range volatile {
		s = v.re.ReplaceAllString(s, v.by)
	}
	return textx.Clip(s, maxGroup)
}

func fingerprint(errs []model.E2EError) string {
	if len(errs) == 0 {
		return ""
	}
	n := normalise(errs[0].Message)
	if n == "" {
		return ""
	}
	return hash(16, "1", n)
}
