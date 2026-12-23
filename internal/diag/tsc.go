package diag

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	reTSCPlain  = regexp.MustCompile(`^(\S.*?)\((\d+),(\d+)\): error (TS\d+): (.*)$`)
	reTSCPretty = regexp.MustCompile(`^(\S.*?):(\d+):(\d+) - error (TS\d+): (.*)$`)
	reTSCBare   = regexp.MustCompile(`^error (TS\d+): (.*)$`)
	reTSCCode   = regexp.MustCompile(`^\d+ `)
)

const maxTSCCode = 8

func codeBelow(lines []string) []string {
	if len(lines) < 2 || lines[0] != "" || !reTSCCode.MatchString(lines[1]) {
		return nil
	}
	n := 1
	for n < min(len(lines), maxTSCCode) && lines[n] != "" {
		n++
	}
	return lines[:n]
}

func parseTSC(seg Segment) []model.Failure {
	var out []model.Failure
	extra := 0
	for i, raw := range seg.Lines {
		l := unprefix(raw)
		m := reTSCPlain.FindStringSubmatch(l)
		if m == nil {
			m = reTSCPretty.FindStringSubmatch(l)
		}
		var f model.Failure
		switch {
		case m != nil:
			line, _ := strconv.Atoi(m[2])
			f = model.Failure{File: m[1], Line: line, Title: m[4] + ": " + shortMsg(m[5]), Message: m[5]}
		default:
			b := reTSCBare.FindStringSubmatch(l)
			if b == nil {
				continue
			}
			f = model.Failure{Title: b[1] + ": " + shortMsg(b[2]), Message: b[2]}
		}
		if len(out) >= maxPerTool {
			extra++
			continue
		}
		ex := []string{l}
		for _, c := range seg.Lines[i+1 : min(i+6, len(seg.Lines))] {
			if !strings.HasPrefix(c, "  ") {
				break
			}
			ex = append(ex, c)
		}
		ex = append(ex, codeBelow(seg.Lines[i+1:])...)
		f.Kind, f.Tool, f.Excerpt, f.LogLine = model.FailBuild, "tsc", ex, seg.First+i
		f.Hint = "Run `npx tsc --noEmit` locally; fix the first error, later ones are often consequences of it."
		out = append(out, f)
	}
	return overflow(out, "tsc", model.FailBuild, extra, "Run `npx tsc --noEmit` locally to see every error.")
}
