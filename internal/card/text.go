package card

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	ellipsis  = "…"
	longest   = 300
	longWord  = 16
	afterThis = "/-_.:,@="
)

func clean(s string) string {
	var out strings.Builder
	n, gap := 0, false
	for _, r := range norm.NFC.String(short(s, 2*longest)) {
		if n == longest {
			break
		}
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			gap = n > 0
			continue
		}
		if unicode.IsMark(r) || !strong().has(r) {
			continue
		}
		if gap {
			out.WriteByte(' ')
			n, gap = n+1, false
		}
		out.WriteRune(r)
		n++
	}
	return out.String()
}

func readable(whole, cleaned string) bool {
	count := func(s string) (n int) {
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				n++
			}
		}
		return n
	}
	left := count(cleaned)
	return left > 0 && 2*left >= count(short(whole, longest))
}

func short(s string, most int) string {
	n := 0
	for i := range s {
		if n == most {
			return s[:i]
		}
		n++
	}
	return s
}

func trimmed(s string) string { return strings.TrimRight(s, " ,.;:-/(=&|") }

func (f face) cut(s string, size, room float64) string {
	if f.width(s, size) <= room {
		return s
	}
	rs := []rune(s)
	lo, hi := 0, len(rs)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if f.width(trimmed(string(rs[:mid]))+ellipsis, size) <= room {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ""
	}
	return trimmed(string(rs[:lo])) + ellipsis
}

func breaks(s string) (at []int) {
	word := 0
	for i, r := range s {
		if r == ' ' {
			at = append(at, i)
			word = i + 1
			continue
		}
		end := strings.IndexByte(s[i:], ' ')
		if end < 0 {
			end = len(s) - i
		}
		if strings.ContainsRune(afterThis, r) && i+end-word > longWord && i > word && end > 1 {
			at = append(at, i+1)
		}
	}
	return at
}

func (f face) wrap(s string, size, room float64) (lines []string, whole bool) {
	if f.width(s, size) <= room {
		return []string{s}, true
	}
	best, even, fullest := math.Inf(1), -1, -1
	for _, i := range breaks(s) {
		a, b := f.width(strings.TrimSpace(s[:i]), size), f.width(strings.TrimSpace(s[i:]), size)
		if a <= room {
			fullest = i
		}
		if a <= room && b <= room && math.Max(a, b) < best {
			best, even = math.Max(a, b), i
		}
	}
	switch {
	case even >= 0:
		return []string{strings.TrimSpace(s[:even]), strings.TrimSpace(s[even:])}, true
	case fullest < 0:
		return []string{f.cut(s, size, room)}, false
	}
	return []string{strings.TrimSpace(s[:fullest]), f.cut(strings.TrimSpace(s[fullest:]), size, room)}, false
}

func (f face) fit(s string, room float64, sizes ...float64) (size float64, lines []string) {
	for _, size = range sizes {
		whole := false
		if lines, whole = f.wrap(s, size, room); whole {
			break
		}
	}
	return size, lines
}

func clock(seconds float64) string {
	v := int(math.Round(within(seconds, 0, eternity)))
	switch {
	case v < 60:
		return fmt.Sprintf("%ds", v)
	case v < 3600:
		return fmt.Sprintf("%dm %02ds", v/60, v%60)
	}
	return fmt.Sprintf("%dh %02dm", v/3600, v/60%60)
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}
