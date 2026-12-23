package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ' ' || r == ' ' || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return ' '
		}
		return r
	}, s)
}

func cols(s string) int { return ansi.StringWidth(s) }

func fit(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if cols(s) > n {
		s = ansi.Truncate(s, n, "…")
	}
	return s + strings.Repeat(" ", max(0, n-cols(s)))
}

func fitRight(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if cols(s) > n {
		s = ansi.Truncate(s, n, "…")
	}
	return strings.Repeat(" ", max(0, n-cols(s))) + s
}

func clip(s string, n int) string {
	if cols(s) > n {
		return ansi.Truncate(s, n, "…")
	}
	return s
}

func fmtDur(sec float64) string {
	if sec <= 0 {
		return "0s"
	}
	d := int(sec + 0.5)
	h, m, s := d/3600, d%3600/60, d%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%02dm", h, m)
	case m > 0:
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func ago(now, then time.Time) string {
	if now.IsZero() || then.IsZero() || now.Before(then) {
		return ""
	}
	return fmtDur(now.Sub(then).Seconds())
}

func counted(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func bar(frac float64, n int) string {
	if n <= 0 {
		return ""
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	f := int(frac*float64(n) + 0.5)
	return strings.Repeat("█", f) + strings.Repeat("░", n-f)
}

func rule(t theme, title string, w int, focus bool) string {
	label := " " + title + " "
	head := "──" + label
	if focus {
		head = t.accent("──" + label)
	} else {
		head = t.dim(head)
	}
	rest := w - cols("──"+label)
	if rest < 0 {
		rest = 0
	}
	return head + t.dim(strings.Repeat("─", rest))
}

func window(cursor, n, h int) (int, int) {
	if h <= 0 || n <= 0 {
		return 0, 0
	}
	if n <= h {
		return 0, n
	}
	start := cursor - h/2
	if start < 0 {
		start = 0
	}
	if start > n-h {
		start = n - h
	}
	return start, start + h
}

func frame(lines []string, w, h int) string {
	if h <= 0 {
		return ""
	}
	out := make([]string, 0, h)
	for _, l := range lines {
		if len(out) == h {
			break
		}
		out = append(out, clip(l, w))
	}
	for len(out) < h {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}
