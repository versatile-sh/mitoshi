package e2ereport

import (
	"slices"
	"strings"
)

const (
	space  = " \t\n\f\r"
	digits = "0123456789"
)

var (
	scripts = []string{"js", "ts", "jsx", "tsx", "cjs", "cts", "cjsx", "ctsx", "mjs", "mts", "mjsx", "mtsx"}
	sources = slices.Concat(scripts, []string{"py", "rb", "php", "ex", "exs", "bats", "rs", "go", "feature", "swift", "dart", "lua", "sh", "cs", "java", "kt"})
)

func isScript(p string) bool {
	at := strings.LastIndexByte(p, '.')
	return at >= 0 && slices.Contains(scripts, p[at+1:])
}

func looksLikeFile(p string) bool {
	at := strings.LastIndexByte(p, '.')
	return at >= 0 && slices.ContainsFunc(sources, func(e string) bool { return strings.EqualFold(e, p[at+1:]) })
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func cutDigits(s string) (number, rest string) {
	rest = strings.TrimLeft(s, digits)
	return s[:len(s)-len(rest)], rest
}

func cutPlace(s string) (before, number string, ok bool) {
	before = strings.TrimRight(s, digits)
	number = s[len(before):]
	before, ok = strings.CutSuffix(before, ":")
	return before, number, ok && before != "" && number != ""
}

func placeIn(s string) (file, line string, ok bool) {
	file, line, ok = cutPlace(s)
	if above, first, column := cutPlace(file); column {
		file, line = above, first
	}
	return file, line, ok && !strings.Contains(file, "\n")
}

func yamlField(l string) (key, value string, ok bool) {
	n := 0
	for n < len(l) && isWord(l[n]) {
		n++
	}
	if n == 0 || n == len(l) || l[n] != ':' {
		return "", "", false
	}
	return l[:n], strings.TrimLeft(l[n+1:], space), true
}

func innerField(l string) (key, value string, ok bool) {
	inner := strings.TrimLeft(l, space)
	if len(inner) == len(l) {
		return "", "", false
	}
	return yamlField(inner)
}

func goPlace(text string) (file, line, rest string, ok bool) {
	text = strings.TrimLeft(text, space)
	n := strings.IndexAny(text, space+":")
	if n < 0 || text[n] != ':' {
		return "", "", "", false
	}
	if file = text[:n]; file == ".go" || !strings.HasSuffix(file, ".go") {
		return "", "", "", false
	}
	line, rest = cutDigits(text[n+1:])
	if after, more := strings.CutPrefix(rest, ":"); more {
		if column, end := cutDigits(after); column != "" && strings.HasPrefix(end, ":") {
			rest = end
		}
	}
	rest, ok = strings.CutPrefix(rest, ":")
	return file, line, strings.TrimPrefix(rest, " "), ok && line != ""
}

func isGoFrame(text string) bool {
	if strings.HasPrefix(text, "=== ") || strings.HasPrefix(strings.TrimLeft(text, space), "--- ") {
		return true
	}
	for _, word := range [...]string{"PASS", "FAIL", "ok", "exit status"} {
		if rest, ok := strings.CutPrefix(text, word); ok {
			return rest == "" || !isWord(rest[0])
		}
	}
	return false
}
