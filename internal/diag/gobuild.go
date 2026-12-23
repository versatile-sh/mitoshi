package diag

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	reGoCompile  = regexp.MustCompile(`^(?:vet: )?((?:\./|\.\./)?[^\s:]+\.go):(\d+):(\d+): (.+)$`)
	reGoCompiler = regexp.MustCompile(`^(?:undefined: |(?:\S+ )?declared and not used|"\S+" imported (?:as \S+ )?and not used|cannot use |missing return|syntax error: |not enough arguments|too many arguments|assignment mismatch|invalid operation)`)
	reLinterTail = regexp.MustCompile(` \(([A-Za-z0-9_-]+)\)$`)
	reCheckName  = regexp.MustCompile(`^([a-z][a-z0-9]*(?:-[a-z0-9]+)*): `)
	reGoBuildBad = regexp.MustCompile(`^FAIL\t(\S+) \[(?:build|setup) failed\]$`)
	reGoDepMiss  = regexp.MustCompile(`(missing go\.sum entry|no required module provides package|cannot find module providing package|go: updates to go\.mod needed|go\.mod file indicates go [\d.]+, but maximum|module .* found \(.*\), but does not contain package)`)
)

var compilerWords = []string{"undefined", "usage", "append", "convert", "slice", "error", "warning", "note"}

func ruleOf(msg string) string {
	m := reCheckName.FindStringSubmatch(msg)
	if m == nil || slices.Contains(compilerWords, m[1]) {
		return ""
	}
	return m[1]
}

func goCompileHint(msg string) string {
	switch {
	case strings.Contains(msg, "declared and not used"), strings.Contains(msg, "imported and not used"):
		return "Remove the unused variable or import, or use it; the compiler rejects both."
	case strings.Contains(msg, "undefined:"):
		return "A name is used but not defined in this build: check for a missing import, a file excluded by build tags or a rename that missed this caller."
	}
	return "Run `go build ./...` locally with the same GOOS and GOARCH and fix the first error; later errors are often consequences."
}

func goLines(seg Segment) (builds, lints []model.Failure) {
	sh := shell{step: seg.Name}
	for i, raw := range seg.Lines {
		l := unprefix(raw)
		var m []string
		if strings.Contains(l, ".go:") {
			m = reGoCompile.FindStringSubmatch(l)
		}
		if m == nil || reLinterTail.MatchString(m[4]) || reGoDepMiss.MatchString(m[4]) {
			sh.read(raw)
			continue
		}
		line, _ := strconv.Atoi(m[2])
		f := model.Failure{
			Kind: model.FailBuild, Tool: "go build", Title: shortMsg(m[4]), File: strings.TrimPrefix(m[1], "./"), Line: line,
			Message: m[4], Excerpt: withDetail(seg.Lines, i, l), LogLine: seg.First + i, Hint: goCompileHint(m[4]),
		}
		linter, command, isLint := sh.linter()
		rule := ruleOf(m[4])
		compiled := !sh.vets && (!isLint || sh.compiles && linter != goVet)
		switch {
		case strings.HasPrefix(l, "vet: "):
			f.Tool = goVet
		case reGoCompiler.MatchString(m[4]), rule == "" && compiled:
		case sh.vets:
			f.Kind, f.Tool, f.Hint = model.FailLint, goVet, lintHintOf(goVet, "")
		default:
			f.Kind, f.Tool, f.Hint = model.FailLint, linter, lintHintOf(linter, command)
		}
		if f.Kind == model.FailLint {
			f.Rule = rule
			lints = append(lints, f)
		} else {
			builds = append(builds, f)
		}
	}
	return builds, lints
}

func withDetail(lines []string, i int, first string) []string {
	out := []string{first}
	for _, c := range lines[i+1 : min(i+6, len(lines))] {
		if !strings.HasPrefix(c, "\t") && !strings.HasPrefix(c, "  ") {
			break
		}
		out = append(out, c)
	}
	return out
}

func parseGoBuild(seg Segment) []model.Failure {
	builds, lints := goLines(seg)
	out := slices.Clone(builds[:min(len(builds), maxPerTool)])
	if n := min(len(lints), maxPerTool); n > 0 {
		out = append(out, overflow(lints[:n:n], lints[0].Tool, model.FailLint, len(lints)-n, lints[0].Hint)...)
	}
	if len(out) == 0 {
		for i, l := range seg.Lines {
			if m := reGoBuildBad.FindStringSubmatch(l); m != nil && len(out) < maxPerTool {
				out = append(out, model.Failure{
					Kind: model.FailBuild, Tool: "go build", Title: "package " + m[1] + " failed to build", Message: l,
					Excerpt: window(seg.Lines, i-10, i+1), LogLine: seg.First + i,
					Hint: "Run `go vet " + m[1] + "` locally to see the compile error that this line hides.",
				})
			}
		}
	}
	for i, l := range seg.Lines {
		if m := reGoDepMiss.FindStringSubmatch(l); m != nil {
			out = append(out, model.Failure{
				Kind: model.FailDependency, Tool: "go", Title: "Go module resolution failed: " + m[1], Message: unprefix(l),
				Excerpt: window(seg.Lines, i-3, i+4), LogLine: seg.First + i,
				Hint: "Run `go mod tidy` and commit go.mod and go.sum; for a private module set GOPRIVATE and a token for git.",
			})
			break
		}
	}
	return out
}
