package diag

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var (
	reJestFile   = regexp.MustCompile(`^\s*FAIL\s+(\S+)(?:\s+\(.*\))?\s*$`)
	reJestBullet = regexp.MustCompile(`^\s*● (.+?)\s*$`)
	reVitestFail = regexp.MustCompile(`^\s*FAIL\s+(\S+)\s+>\s+(.+?)\s*$`)
	reVitestSuit = regexp.MustCompile(`^\s*FAIL\s+(\S+)\s+\[ .* \]\s*$`)
	reJSAt       = regexp.MustCompile(`(?:at .*?\(|❯ |at )((?:[A-Za-z]:)?[^\s():]+\.[cm]?[jt]sx?):(\d+):(\d+)`)
	reJestFrame  = regexp.MustCompile(`^\s*>\s*(\d+) \|`)
	reJestEnd    = regexp.MustCompile(`^(Test Suites|Tests|Snapshots|Time):`)
)

func firstNonEmpty(lines []string) string {
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" {
			return t
		}
	}
	return ""
}

func jsLocation(block []string) (string, int) {
	for _, l := range block {
		if m := reJSAt.FindStringSubmatch(l); m != nil && !strings.Contains(m[1], "node_modules") {
			n, _ := strconv.Atoi(m[2])
			return m[1], n
		}
	}
	return "", 0
}

func parseJest(seg Segment) []model.Failure {
	lines := seg.Lines
	for _, l := range lines {
		if reVitestFail.MatchString(l) || reVitestSuit.MatchString(l) || (strings.Contains(l, "Failed Tests") && strings.Contains(l, "⎯")) {
			return parseVitest(seg)
		}
	}
	var out []model.Failure
	file := ""
	hasBullet := false
	var seenFiles []string
	for i, l := range lines {
		if m := reJestFile.FindStringSubmatch(l); m != nil && strings.ContainsAny(m[1], "./") {
			file = m[1]
			seenFiles = append(seenFiles, file)
			continue
		}
		m := reJestBullet.FindStringSubmatch(l)
		if m == nil || strings.HasPrefix(m[1], "Console") || strings.HasPrefix(m[1], "Validation Warning") || len(out) >= maxPerTool {
			continue
		}
		hasBullet = true
		end := i + 1
		for end < len(lines) && end < i+maxExcerpt+10 && !reJestBullet.MatchString(lines[end]) && !reJestEnd.MatchString(lines[end]) && !reJestFile.MatchString(lines[end]) {
			end++
		}
		block := lines[i+1 : end]
		f := model.Failure{
			Kind: model.FailTest, Tool: "jest", Test: m[1], Title: m[1] + " failed", File: file,
			Message: firstNonEmpty(block), Excerpt: window(lines, i, min(end, i+maxExcerpt+1)), LogLine: seg.First + i,
			Hint: "Run the failing test file alone with `npx jest " + file + "`; if it passes alone, look for shared mutable state, fake timers or test order.",
		}
		if strings.Contains(m[1], "Test suite failed to run") {
			f.Kind, f.Test, f.Title = model.FailBuild, "", "Jest test suite failed to run: "+file
			f.Hint = "The suite did not load: fix the import, transform or syntax error in the message before looking at assertions."
		}
		if loc, n := jsLocation(block); loc != "" {
			f.File, f.Line = loc, n
		} else {
			for _, b := range block {
				if fm := reJestFrame.FindStringSubmatch(b); fm != nil {
					f.Line, _ = strconv.Atoi(fm[1])
					break
				}
			}
		}
		out = append(out, f)
	}
	if !hasBullet {
		for _, file := range seenFiles {
			out = append(out, model.Failure{
				Kind: model.FailTest, Tool: "jest", Title: "Jest suite failed: " + file, File: file, Message: "suite failed without a test report",
				Excerpt: tail(lines, 15), Hint: "Run `npx jest " + file + "` locally; the failure happened outside a test body.",
			})
		}
	}
	return out
}

func parseVitest(seg Segment) []model.Failure {
	lines := seg.Lines
	var out []model.Failure
	blockEnd := func(i int) int {
		e := i + 1
		for e < len(lines) && e < i+maxExcerpt+10 && !strings.HasPrefix(strings.TrimSpace(lines[e]), "⎯⎯") && !reVitestFail.MatchString(lines[e]) && !reVitestSuit.MatchString(lines[e]) {
			e++
		}
		return e
	}
	for i, l := range lines {
		if len(out) >= maxPerTool {
			break
		}
		if m := reVitestFail.FindStringSubmatch(l); m != nil {
			e := blockEnd(i)
			block := lines[i+1 : e]
			f := model.Failure{
				Kind: model.FailTest, Tool: "vitest", Test: m[2], Title: m[2] + " failed", File: m[1],
				Message: firstNonEmpty(block), Excerpt: window(lines, i, min(e, i+maxExcerpt+1)), LogLine: seg.First + i,
				Hint: "Run `npx vitest run " + m[1] + "` locally; if it passes alone, look for shared state, fake timers or test order.",
			}
			if loc, n := jsLocation(block); loc != "" {
				f.File, f.Line = loc, n
			}
			out = append(out, f)
			continue
		}
		if m := reVitestSuit.FindStringSubmatch(l); m != nil {
			e := blockEnd(i)
			out = append(out, model.Failure{
				Kind: model.FailBuild, Tool: "vitest", Title: "Vitest suite failed to load: " + m[1], File: m[1],
				Message: firstNonEmpty(lines[i+1 : e]), Excerpt: window(lines, i, min(e, i+maxExcerpt+1)), LogLine: seg.First + i,
				Hint: "The suite did not load: fix the import, alias or syntax error in the message before looking at assertions.",
			})
		}
	}
	return out
}
