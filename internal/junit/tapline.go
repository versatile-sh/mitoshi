package junit

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

const space = " \t\n\f\r"

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

func isWord(c byte) bool { return isLetter(c) || c >= '0' && c <= '9' || c == '_' }

func leadingRun(s, of string) string { return s[:len(s)-len(strings.TrimLeft(s, of))] }

func cutFold(s, word string) (rest string, ok bool) {
	n := 0
	for range len(word) {
		_, size := utf8.DecodeRuneInString(s[n:])
		n += size
	}
	return s[n:], strings.EqualFold(s[:n], word)
}

func tapSubtest(line string) (indent int, name string, ok bool) {
	rest := strings.TrimLeft(line, space)
	name, ok = strings.CutPrefix(rest, "# Subtest:")
	name = strings.TrimLeft(name, space)
	return len(line) - len(rest), name, ok && !strings.Contains(name, "\n")
}

func tapPlan(line string) (tests int) {
	rest, ok := strings.CutPrefix(line, "1..")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(leadingRun(rest, "0123456789"))
	if err != nil {
		return 0
	}
	return n
}

func tapDuration(line string) (ms string) {
	rest, ok := strings.CutPrefix(line, "duration_ms:")
	if !ok {
		return ""
	}
	return leadingRun(strings.TrimLeft(rest, space), "0123456789.eE+-")
}

func tapTime(desc string) (before, took, unit string, ok bool) {
	at := strings.LastIndexByte(desc, '#')
	if at < 0 {
		return "", "", "", false
	}
	before = strings.TrimRight(desc[:at], space)
	rest, ok := strings.CutPrefix(strings.TrimLeft(desc[at+1:], space), "time=")
	took = leadingRun(rest, "0123456789.")
	unit = rest[len(took):]
	return before, took, unit, ok && len(before) < at && took != "" && (unit == "" || unit == "s" || unit == "ms")
}

func tapDirective(desc string) (before string, todo, ok bool) {
	for rest := desc; ; {
		_, after, found := strings.Cut(rest, "#")
		if !found {
			return "", false, false
		}
		at := len(desc) - len(after) - 1
		before = strings.TrimRight(desc[:at], space)
		if todo, ok = directive(strings.TrimLeft(after, space)); ok && len(before) < at {
			return before, todo, true
		}
		rest = after
	}
}

func directive(text string) (todo, ok bool) {
	rest, skip := cutFold(text, "skip")
	if !skip {
		if rest, todo = cutFold(text, "todo"); !todo || rest != "" && isWord(rest[0]) {
			return false, false
		}
	}
	return todo, !strings.Contains(rest, "\n")
}

func withoutColour(s string) string {
	at := strings.Index(s, "\x1b[")
	if at < 0 {
		return s
	}
	var out strings.Builder
	for ; at >= 0; at = strings.Index(s, "\x1b[") {
		end := at + 2 + len(leadingRun(s[at+2:], "0123456789;"))
		if end < len(s) && isLetter(s[end]) {
			out.WriteString(s[:at])
			end++
		} else {
			out.WriteString(s[:end])
		}
		s = s[end:]
	}
	out.WriteString(s)
	return out.String()
}
