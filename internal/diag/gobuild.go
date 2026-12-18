package diag

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var (
	reGoCompile  = regexp.MustCompile(`^(?:vet: )?((?:\./|\.\./)?[^\s:]+\.go):(\d+):(\d+): (.+)$`)
	reLinterTail = regexp.MustCompile(` \(([A-Za-z0-9_-]+)\)$`)
	reGoBuildBad = regexp.MustCompile(`^FAIL\t(\S+) \[(?:build|setup) failed\]$`)
	reGoDepMiss  = regexp.MustCompile(`(missing go\.sum entry|no required module provides package|cannot find module providing package|go: updates to go\.mod needed|go\.mod file indicates go [\d.]+, but maximum|module .* found \(.*\), but does not contain package)`)
)

func goCompileHint(msg string, vet bool) string {
	switch {
	case strings.Contains(msg, "declared and not used"), strings.Contains(msg, "imported and not used"):
		return "Remove the unused variable or import, or use it; the compiler rejects both."
	case strings.Contains(msg, "undefined:"):
		return "A name is used but not defined in this build: check for a missing import, a file excluded by build tags or a rename that missed this caller."
	case vet:
		return "Run `go vet ./...` locally and fix the reported pattern; vet findings fail `go test` too."
	}
	return "Run `go build ./...` locally with the same GOOS and GOARCH and fix the first error; later errors are often consequences."
}

func parseGoBuild(seg Segment) []model.Failure {
	var out []model.Failure
	vetCtx := false
	for _, l := range seg.Lines {
		if strings.Contains(l, "go vet") || strings.HasPrefix(l, "vet: ") {
			vetCtx = true
		}
	}
	for i, l := range seg.Lines {
		l = unprefix(l)
		m := reGoCompile.FindStringSubmatch(l)
		if m == nil || reLinterTail.MatchString(m[4]) || reGoDepMiss.MatchString(m[4]) || len(out) >= maxPerTool {
			continue
		}
		vet := vetCtx || strings.HasPrefix(l, "vet: ")
		tool := "go build"
		if vet {
			tool = "go vet"
		}
		line, _ := strconv.Atoi(m[2])
		ex := []string{l}
		for _, c := range seg.Lines[i+1 : min(i+6, len(seg.Lines))] {
			if !strings.HasPrefix(c, "\t") && !strings.HasPrefix(c, "  ") {
				break
			}
			ex = append(ex, c)
		}
		out = append(out, model.Failure{
			Kind: model.FailBuild, Tool: tool, Title: shortMsg(m[4]), File: strings.TrimPrefix(m[1], "./"), Line: line,
			Message: m[4], Excerpt: ex, LogLine: seg.First + i, Hint: goCompileHint(m[4], vet),
		})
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
