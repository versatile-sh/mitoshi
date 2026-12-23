package e2ereport

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

// FingerprintRule is the version of the rule behind a failure group. Rule 3 groups like rule 2, so the ids are the same, and it keeps the text of a failure.
const FingerprintRule = 3

const (
	maxGroup     = 512
	maxOtherText = 256
	maxOthers    = 500
)

var (
	ownTimeout = regexp.MustCompile(`^(?:Error: )?(?:Test|"[^"]+" hook|Fixture "[^"]+"|Worker teardown) timeout of \S+ exceeded`)
	named      = regexp.MustCompile(`^[A-Z]?\w*(?:Error|Exception): `)
	placed     = regexp.MustCompile(`^\S+:\d+:\d+ `)
	expected   = regexp.MustCompile(`^Expected(?: \w+)*:`)
	idle       = regexp.MustCompile(`^waiting for (?:fonts|element|scheduled)\b`)
	vague      = regexp.MustCompile(`expect\((?:received|response)\)|expected <value> |waiting on the predicate`)
	picture    = regexp.MustCompile(`(?i)screenshot|snapshot`)
	mixedWord  = regexp.MustCompile(`[A-Za-z0-9_-]{16,}`)
	plainWord  = regexp.MustCompile(`[a-z0-9]{20,}|[A-Z0-9]{20,}`)
	number     = regexp.MustCompile(`(?i)\b(?:status(?:[ _-]?code)?|http(?:/[\d.]+)?|code|error|failed)\W{1,4}[1-5]\d\d\b|\d{3,}`)
)

var volatile = []struct {
	re *regexp.Regexp
	by string
}{
	{regexp.MustCompile(`((?:net::|NS_)ERR(?:OR)?_(?:CONNECTION|NAME|ADDRESS|INTERNET|NETWORK|NET|EMPTY|PROXY|TUNNEL|UNKNOWN_HOST)\w*) at \S+`), "$1"},
	{regexp.MustCompile(`(https?)://[^/\s"')]+`), "$1://<host>"},
	{regexp.MustCompile(`\?[^\s"')]*=[^\s"')]*`), "?<query>"},
	{regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`), "<id>"},
	{regexp.MustCompile(`\b\d{4}-\d\d-\d\d[T ]\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:?\d\d)?`), "<time>"},
	{regexp.MustCompile(`(?i)\b\d+(\.\d+)?\s?(ms|s|seconds?|milliseconds?)\b`), "<duration>"},
	{regexp.MustCompile(`(?i)\b(0x)?[0-9a-f]*\d[0-9a-f]*[a-f][0-9a-f]{6,}\b|\b(0x)?[0-9a-f]*[a-f][0-9a-f]*\d[0-9a-f]{6,}\b`), "<id>"},
	{regexp.MustCompile(`resolved to \d+ elements`), "resolved to <n> elements"},
	{regexp.MustCompile(`,? but (?:got|the \w+ was) .*`), ""},
	{regexp.MustCompile(`\bexpected (?:-?\d[\d.,]*|'(?:[^'<][^']*)?'|"[^"]*"|\[[^\]]*\]|\{[^}]*\}|true|false|null|undefined) (not )?to\b`), "expected <value> ${1}to"},
}

func turns(word string) (n int, digit, lower, upper bool) {
	last := byte(0)
	for i := range len(word) {
		kind := byte(0)
		switch b := word[i]; {
		case b >= '0' && b <= '9':
			kind, digit = 'd', true
		case b >= 'a' && b <= 'z':
			kind, lower = 'l', true
		case b >= 'A' && b <= 'Z':
			kind, upper = 'u', true
		}
		if kind != 0 && last != 0 && kind != last {
			n++
		}
		last = kind
	}
	return n, digit, lower, upper
}

func steady(s string) string {
	for _, v := range volatile {
		s = v.re.ReplaceAllString(s, v.by)
	}
	s = mixedWord.ReplaceAllStringFunc(s, func(w string) string {
		if n, digit, lower, upper := turns(w); digit && lower && upper && 3*n > len(w) {
			return "<id>"
		}
		return w
	})
	s = plainWord.ReplaceAllStringFunc(s, func(w string) string {
		if n, _, _, _ := turns(w); 5*n >= len(w) {
			return "<id>"
		}
		return w
	})
	return number.ReplaceAllStringFunc(s, func(w string) string {
		if w[0] >= '0' && w[0] <= '9' {
			return "<n>"
		}
		return w
	})
}

func squeeze(l string) string { return strings.Join(strings.Fields(l), " ") }

func firstLine(s string) string {
	for l := range strings.Lines(s) {
		if l = squeeze(l); l != "" {
			return l
		}
	}
	return ""
}

func headline(e model.E2EError) (first, details string) {
	first = firstLine(e.Message)
	if first == "" {
		return "", ""
	}
	vague := placed.MatchString(first) || ownTimeout.MatchString(first)
	rest := e.Stack
	for l := range strings.Lines(e.Stack) {
		rest = rest[len(l):]
		if l = squeeze(l); named.MatchString(l) && (vague || strings.HasSuffix(l, ": "+first)) {
			rest, _, _ = strings.Cut(rest, "Retry #")
			return l, rest
		}
	}
	return first, e.Message
}

func subject(first, text string) (lines []string, named bool) {
	waited, timeout := "", strings.Contains(first, "imeout")
	for l := range strings.Lines(text) {
		l = strings.TrimPrefix(squeeze(l), "- ")
		switch {
		case strings.HasPrefix(l, "Locator:"), strings.HasPrefix(l, "Snapshot:"):
			named = true
		case expected.MatchString(l):
		case waited == "" && timeout && (strings.HasPrefix(l, "waiting for ") && !idle.MatchString(l) || strings.HasPrefix(l, "navigating to ")):
			waited = l
			continue
		default:
			continue
		}
		if !slices.Contains(lines, l) {
			lines = append(lines, l)
		}
	}
	if !named && waited != "" {
		return append(lines, waited), true
	}
	return lines, named
}

func told(errs []model.E2EError, media []model.E2EMedia) (text, file string, named bool) {
	if len(errs) == 0 {
		return "", "", false
	}
	e := errs[max(0, slices.IndexFunc(errs, func(e model.E2EError) bool {
		first, _ := headline(e)
		return !ownTimeout.MatchString(first)
	}))]
	first, details := headline(e)
	if first == "" {
		return "", "", false
	}
	lines, named := subject(first, details)
	if i := slices.IndexFunc(media, func(m model.E2EMedia) bool { return m.Role == model.E2ERoleDiff }); i >= 0 && picture.MatchString(e.Message) &&
		!slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Snapshot:") }) {
		lines, named = append(lines, "Snapshot: "+media[i].Group), true
	}
	return strings.Join(append([]string{first}, lines...), "\n"), e.File, named
}

func causeOf(errs []model.E2EError, media []model.E2EMedia) string {
	text, file, named := told(errs, media)
	cause := steady(textx.Clip(text, 4*maxGroup))
	if !named && file != "" && vague.MatchString(cause) {
		cause = textx.Clip(cause, maxGroup/2) + "\nin " + path.Base(file)
	}
	return textx.Clip(cause, maxGroup)
}

func textOf(a model.E2EAttempt) string {
	text, _, _ := told(a.Errors, a.Media)
	return textx.Clip(once(text), maxGroup)
}

func fingerprint(cause string) string {
	if cause == "" {
		return ""
	}
	return hash(16, "2", cause)
}
