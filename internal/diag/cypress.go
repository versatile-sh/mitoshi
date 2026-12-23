package diag

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	reMochaCount  = regexp.MustCompile(`^\s{2}\d+ failing$`)
	reMochaHead   = regexp.MustCompile(`^\s{2}\d+\) (\S.*)$`)
	reMochaAt     = regexp.MustCompile(`^\s+at .*?\(?(?:webpack://[^/\s]*/)?(?:\./)?([^\s():]+\.[cm]?[jt]sx?):(\d+):\d+\)?$`)
	reCypressSpec = regexp.MustCompile(`^\s+Running:\s+(\S+)\s+\(\d+ of \d+\)$`)
	reCypressLoad = regexp.MustCompile(`^\s*> (\S+\.[cm]?[jt]sx?)$`)
	reErrorName   = regexp.MustCompile(`^\s*\w*Error: `)
)

func parseMocha(seg Segment) []model.Failure {
	lines := seg.Lines
	tool, spec, counted := "mocha", "", false
	if slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "cypress") }) {
		tool = "cypress"
	}
	var out []model.Failure
	for i, l := range lines {
		if len(out) >= maxPerTool {
			break
		}
		if m := reCypressSpec.FindStringSubmatch(l); m != nil {
			spec, counted = m[1], false
		}
		counted = counted || reMochaCount.MatchString(l)
		if strings.HasPrefix(l, "Oops...we found an error preparing this test file") {
			out = append(out, cypressLoad(lines, i, seg.First))
		}
		if m := reMochaHead.FindStringSubmatch(l); m != nil && counted {
			out = append(out, mochaFailure(lines, i, m[1], tool, spec, seg.First))
		}
	}
	return out
}

func mochaFailure(lines []string, i int, title, tool, spec string, first int) model.Failure {
	names, at := []string{title}, i+1
	for ; at < len(lines) && !strings.HasSuffix(names[len(names)-1], ":") && strings.TrimSpace(lines[at]) != ""; at++ {
		names = append(names, strings.TrimSpace(lines[at]))
	}
	test := strings.TrimSuffix(strings.Join(names, " › "), ":")
	stop := at
	for stop < len(lines) && stop < i+maxExcerpt && !reMochaHead.MatchString(lines[stop]) && strings.TrimSpace(lines[stop]) != "(Results)" {
		stop++
	}
	f := model.Failure{
		Kind: model.FailTest, Tool: tool, Test: test, Title: test + " failed", File: spec, Message: mochaReason(lines[at:stop]),
		Excerpt: window(lines, i, stop), LogLine: first + i,
	}
	for _, l := range lines[at:stop] {
		if m := reMochaAt.FindStringSubmatch(l); m != nil && !strings.Contains(m[1], "node_modules") && !strings.Contains(m[1], "cypress_runner") {
			f.File = m[1]
			f.Line, _ = strconv.Atoi(m[2])
			break
		}
	}
	f.Hint = "Run this file alone with `npx " + mochaCommand(tool) + f.File + "`; if it passes alone, look for data or a login that another test leaves behind."
	return f
}

func mochaCommand(tool string) string {
	if tool == "cypress" {
		return "cypress run --spec "
	}
	return "mocha "
}

func mochaReason(block []string) string {
	said, sides := "", map[byte]string{}
	for _, l := range block {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "at ") {
			break
		}
		switch {
		case t == "" || t == "+ expected - actual":
		case said == "":
			said = strings.TrimSuffix(t, ":")
		case (t[0] == '+' || t[0] == '-') && sides[t[0]] == "":
			sides[t[0]] = strings.TrimSpace(t[1:])
		}
	}
	if said == "" {
		return "the log does not say why the test failed"
	}
	if sides['+'] != "" && sides['-'] != "" {
		return said + ": expected " + sides['+'] + ", received " + sides['-']
	}
	return said
}

func cypressLoad(lines []string, i, first int) model.Failure {
	file, why := "", ""
	stop := i + 1
	for ; stop < len(lines) && stop < i+maxExcerpt && !strings.HasPrefix(strings.TrimSpace(lines[stop]), "at "); stop++ {
		if m := reCypressLoad.FindStringSubmatch(lines[stop]); m != nil && file == "" {
			file = m[1]
		}
		if reErrorName.MatchString(lines[stop]) {
			why = strings.TrimSpace(lines[stop])
		}
	}
	if why == "" {
		why = "Cypress found an error while it prepared the file"
	}
	return model.Failure{
		Kind: model.FailBuild, Tool: "cypress", Title: "Cypress could not load " + file, File: file, Message: why,
		Excerpt: window(lines, i, stop), LogLine: first + i,
		Hint: "None of the tests of this file ran: fix the import or the syntax error in the message before you look at a test.",
	}
}
