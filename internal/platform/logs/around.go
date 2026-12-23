package logs

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxTwins = 50

var folds = []string{"##[endgroup]", "##[start-action", "##[end-action"}

func isSaid(r rune) bool {
	if unicode.IsSpace(r) || strings.ContainsRune("|+=_*#-", r) {
		return false
	}
	return (r < '\u2010' || r > '\u2015') && (r < '\u2500' || r > '\u259f')
}

func saysNothing(text string) bool {
	return strings.IndexFunc(text, isSaid) < 0 || slices.ContainsFunc(folds, func(f string) bool { return strings.HasPrefix(text, f) })
}

// Place names a line of a job log by its number, or by the time it was written when the number is 0.
// Several lines can share a time; it is compared to the microsecond, as the index keeps it.
type Place struct {
	N int
	T time.Time
}

func (p Place) has(n int, t time.Time) bool {
	if p.N > 0 {
		return n == p.N
	}
	return !t.IsZero() && t.Truncate(time.Microsecond).Equal(p.T.Truncate(time.Microsecond))
}

// Around returns the lines at a place of a job log with up to span lines before and after them, or false when the log has none there.
// Blank lines, lines that only draw a rule or a frame, and the marks around a folded block are not among the lines before and after.
func Around(jl model.JobLog, at Place, span int) (model.LogAround, bool) {
	var out model.LogAround
	var before []model.NumberedLine
	n, after := jl.SkippedLines, 0
	for raw := range strings.SplitSeq(strings.TrimPrefix(jl.Text, "\ufeff"), "\n") {
		n++
		t, text := cutTime(strings.TrimRight(diag.StripANSI(raw), "\r"))
		line := model.NumberedLine{N: n, Text: clip(text)}
		switch {
		case at.has(n, t) && len(out.Lines) < len(before)+maxTwins:
			if out.From == 0 {
				out.From, out.Lines = n, before
			}
			out.To, after = n, 0
			out.Lines = append(out.Lines, line)
		case saysNothing(text):
		case out.From == 0:
			before = append(before[max(0, len(before)-span+1):], line)
		case after == span:
			return out, true
		default:
			out.Lines = append(out.Lines, line)
			after++
		}
	}
	return out, out.From > 0
}
