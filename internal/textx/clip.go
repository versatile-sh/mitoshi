// Package textx holds small text helpers shared across packages.
package textx

import "unicode/utf8"

// Clip returns s cut to at most n bytes, never inside a UTF-8 sequence.
func Clip(s string, n int) string {
	if n < 0 {
		n = 0
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
