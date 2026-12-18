package diag

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var (
	rePytestSummary = regexp.MustCompile(`^(FAILED|ERROR) (\S+\.py(?:::\S.*?)?)(?: - (.*))?$`)
	rePytestHeader  = regexp.MustCompile(`^_{2,} (.+?) _{2,}$`)
	rePytestLoc     = regexp.MustCompile(`^(\S+\.py):(\d+): `)
)

func parsePytest(seg Segment) []model.Failure {
	lines := seg.Lines
	summary := -1
	for i, l := range lines {
		if strings.Contains(l, "short test summary info") {
			summary = i
		}
	}
	if summary < 0 {
		return nil
	}
	var out []model.Failure
	for i := summary + 1; i < len(lines) && len(out) < maxPerTool; i++ {
		m := rePytestSummary.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		file, test, _ := strings.Cut(m[2], "::")
		kind := model.FailTest
		switch {
		case m[1] == "ERROR" && (strings.Contains(m[3], "ModuleNotFoundError") || strings.Contains(m[3], "ImportError")):
			kind = model.FailDependency
		case m[1] == "ERROR" && strings.Contains(m[3], "SyntaxError"):
			kind = model.FailBuild
		}
		f := model.Failure{
			Kind: kind, Tool: "pytest", Test: test, File: file, Message: m[3], LogLine: seg.First + i,
			Title: m[2] + " " + strings.ToLower(m[1]),
			Hint:  "Run `pytest '" + m[2] + "' -x -vv` locally; if it passes alone, look for fixtures with shared state or a test order dependency.",
		}
		if kind == model.FailDependency {
			f.Hint = "A module is missing in this environment: add it to the requirements or the install step, and check the Python version."
		}
		if f.Message == "" {
			f.Message = strings.ToLower(m[1]) + " in " + m[2]
		}
		leaf := test
		if j := strings.LastIndex(leaf, "::"); j >= 0 {
			leaf = leaf[j+2:]
		}
		if j := strings.IndexByte(leaf, '['); j >= 0 {
			leaf = leaf[:j]
		}
		if leaf != "" {
			f.Excerpt, f.Line = pytestSection(lines[:summary], leaf)
		}
		if len(f.Excerpt) == 0 {
			f.Excerpt = []string{lines[i]}
		}
		out = append(out, f)
	}
	return out
}

func pytestSection(lines []string, leaf string) ([]string, int) {
	for i, l := range lines {
		h := rePytestHeader.FindStringSubmatch(l)
		if h == nil || !(strings.HasSuffix(h[1], leaf) || strings.Contains(h[1], leaf+"[")) {
			continue
		}
		end := i + 1
		for end < len(lines) && !rePytestHeader.MatchString(lines[end]) && !strings.HasPrefix(lines[end], "====") {
			end++
		}
		body := lines[i+1 : end]
		line := 0
		for _, b := range body {
			if m := rePytestLoc.FindStringSubmatch(b); m != nil {
				line, _ = strconv.Atoi(m[2])
				break
			}
		}
		from := 0
		for k, b := range body {
			if strings.HasPrefix(b, ">") {
				from = k
				break
			}
		}
		return append([]string(nil), body[from:]...), line
	}
	return nil, 0
}
