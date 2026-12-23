package diag

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const playwrightTest = `(?:\[([^\]]+)\] › )?(\S.*?):(\d+):\d+ › (.+?)(?: ─+)?\s*$`

var (
	rePlaywrightHead  = regexp.MustCompile(`^(?:##\[error\])?\s{2,}\d+\) ` + playwrightTest)
	rePlaywrightEnded = regexp.MustCompile(`^    ` + playwrightTest)
	rePlaywrightCount = regexp.MustCompile(`^(?:##\[notice\])?  \d+ (failed|flaky|interrupted|skipped|did not run|passed)\b`)
	rePlaywrightStop  = regexp.MustCompile(`^\s+(?:attachment #\d+:|Error Context:|Retry #\d+ )`)
	rePlaywrightSide  = regexp.MustCompile(`^(Expected|Received|Locator)(?: \w+)?:\s+(\S.*)$`)
	rePlaywrightNone  = regexp.MustCompile(`^(?:Received: +<|Error: )element\(s\) not found>?$`)
	rePlaywrightCall  = regexp.MustCompile(`^(?:Timed out \d+ms waiting for )?expect\(`)
)

type playwrightCase struct {
	project, file, name string
	line                int
}

type playwrightEnd struct {
	test playwrightCase
	word string
}

func playwrightCaseIn(re *regexp.Regexp, l string) (playwrightCase, bool) {
	m := re.FindStringSubmatch(l)
	if m == nil {
		return playwrightCase{}, false
	}
	line, _ := strconv.Atoi(m[3])
	return playwrightCase{project: m[1], file: strings.ReplaceAll(m[2], `\`, "/"), name: m[4], line: line}, true
}

func (c playwrightCase) stepOf(test playwrightCase) bool {
	return c.project == test.project && c.file == test.file && c.line == test.line &&
		(c.name == test.name || strings.HasPrefix(c.name, test.name+" › "))
}

func playwrightEnds(lines []string) []playwrightEnd {
	var out []playwrightEnd
	word := ""
	for _, l := range lines {
		if m := rePlaywrightCount.FindStringSubmatch(l); m != nil {
			word = m[1]
			continue
		}
		c, ok := playwrightCaseIn(rePlaywrightEnded, l)
		if !ok {
			word = ""
		} else if word != "" {
			out = append(out, playwrightEnd{c, word})
		}
	}
	return out
}

func parsePlaywright(seg Segment) []model.Failure {
	lines := seg.Lines
	ends := playwrightEnds(lines)
	seen := map[playwrightCase]bool{}
	var out []model.Failure
	for i, l := range lines {
		c, ok := playwrightCaseIn(rePlaywrightHead, l)
		if !ok {
			continue
		}
		word := "failed"
		if at := slices.IndexFunc(ends, func(e playwrightEnd) bool { return c.stepOf(e.test) }); at >= 0 {
			c, word = ends[at].test, ends[at].word
		}
		if word != "failed" || seen[c] || len(out) >= maxPerTool {
			continue
		}
		seen[c] = true
		stop := i + 1
		for stop < len(lines) && stop < i+maxExcerpt+10 && !rePlaywrightStop.MatchString(lines[stop]) &&
			!rePlaywrightHead.MatchString(lines[stop]) && !rePlaywrightCount.MatchString(lines[stop]) {
			stop++
		}
		where := ""
		if c.project != "" {
			where = " in " + c.project
		}
		out = append(out, model.Failure{
			Kind: model.FailTest, Tool: "playwright", Test: c.name, Title: c.name + " failed" + where, File: c.file, Line: c.line,
			Message: playwrightReason(lines[i+1 : stop]), Excerpt: window(lines, i, min(stop, i+maxExcerpt)), LogLine: seg.First + i,
			Hint: fmt.Sprintf("Run this test alone with `npx playwright test %s:%d`; if it passes alone, look for data or a login that another test leaves behind.", c.file, c.line),
		})
	}
	return out
}

func playwrightReason(block []string) string {
	said, sides, absent, awaited := []string(nil), map[string]string{}, false, ""
	for i, l := range block {
		t := strings.TrimSpace(l)
		if t == "Call log:" && i+1 < len(block) {
			_, awaited, _ = strings.Cut(block[i+1], "- waiting for ")
		}
		if t == "Call log:" || reJestFrame.MatchString(l) {
			break
		}
		m := rePlaywrightSide.FindStringSubmatch(t)
		switch {
		case rePlaywrightNone.MatchString(t):
			absent = true
		case m != nil:
			sides[m[1]] = m[2]
		case t != "":
			said = append(said, t)
		}
	}
	if at := slices.IndexFunc(said, func(t string) bool { return strings.HasPrefix(t, "Error: ") }); at >= 0 {
		said = said[at:]
		said[0] = strings.TrimPrefix(said[0], "Error: ")
	}
	if len(said) == 0 {
		return "the log does not say why the test failed"
	}
	first, reason := said[0], "expected "+sides["Expected"]
	switch {
	case sides["Expected"] == "" || sides["Received"] == "" && !absent:
		if strings.HasSuffix(first, " failed") && len(said) > 1 {
			return first + ": " + said[1]
		}
		if timeout, ok := strings.CutSuffix(first, " exceeded."); ok && awaited != "" {
			return timeout + " exceeded waiting for " + awaited
		}
		return first
	case absent && sides["Locator"] != "":
		reason += ", found no element for " + sides["Locator"]
	case absent:
		reason += ", found no element"
	default:
		reason += ", received " + sides["Received"]
		if sides["Locator"] != "" && !strings.HasPrefix(sides["Expected"], `"`) {
			reason += " in " + sides["Locator"]
		}
	}
	if rePlaywrightCall.MatchString(first) {
		return reason
	}
	return first + ": " + reason
}
