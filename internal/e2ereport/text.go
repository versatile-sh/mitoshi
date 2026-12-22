package e2ereport

import (
	"crypto/sha256"
	"encoding/hex"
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
	maxTags    = 20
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
