package diag

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const golangci = "golangci-lint"

var (
	reGolangci    = regexp.MustCompile(`^(\S+\.go):(\d+)(?::(\d+))?: (.+) \(([A-Za-z0-9_-]+)\)$`)
	reGolangciErr = regexp.MustCompile(`^level=(?:error|fatal) msg="(.*)"$`)
	reESStylish   = regexp.MustCompile(`^\s+(\d+):(\d+)\s+error\s+(.+?)(?:\s{2,}([@\w/.-]+))?\s*$`)
	reESUnix      = regexp.MustCompile(`^(\S[^:]*):(\d+):(\d+): (.+) \[Error/([^\]]+)\]$`)
	reOxlint      = regexp.MustCompile(`^\s*(?:× (.+)|x ([@\w/-]+\([@\w/-]+\): .+))$`)
	reOxlintRule  = regexp.MustCompile(`^([@\w/-]+\([@\w/-]+\)): `)
	reOxlintLoc   = regexp.MustCompile(`(?:╭─|,-)\[(.+?):(\d+):(\d+)\]`)
	reESSummary   = regexp.MustCompile(`^\s*✖ \d+ problems?`)
)

func overflow(out []model.Failure, tool, kind string, extra int, hint string) []model.Failure {
	if extra <= 0 {
		return out
	}
	return append(out, model.Failure{
		Kind: kind, Tool: tool, Title: fmt.Sprintf("and %d more %s issues", extra, cmp.Or(tool, "lint")),
		Message: fmt.Sprintf("%d further issues were not listed", extra), Hint: hint,
	})
}

func parseGolangci(seg Segment) []model.Failure {
	var out []model.Failure
	extra := 0
	sh := shell{step: seg.Name}
	for i, raw := range seg.Lines {
		l := unprefix(raw)
		if m := reGolangci.FindStringSubmatch(l); m != nil {
			if len(out) >= maxPerTool {
				extra++
				continue
			}
			line, _ := strconv.Atoi(m[2])
			kind := model.FailLint
			if m[5] == "typecheck" {
				kind = model.FailBuild
			}
			ex := []string{l}
			for _, c := range seg.Lines[i+1 : min(i+5, len(seg.Lines))] {
				if !strings.HasPrefix(c, "\t") && !strings.HasPrefix(c, "  ") && !strings.HasPrefix(c, "^") {
					break
				}
				ex = append(ex, c)
			}
			f := model.Failure{
				Kind: kind, Tool: golangci, Title: m[5] + ": " + shortMsg(m[4]), File: m[1], Line: line,
				Message: m[4], Excerpt: ex, LogLine: seg.First + i,
				Hint: "Run `golangci-lint run ./...` locally; fix the code, and use //nolint:" + m[5] + " only with a reason if the finding is a false positive.",
			}
			if kind == model.FailLint {
				f.Rule = m[5]
			}
			if name, command, _ := sh.linter(); name != "" && name != golangci {
				f.Tool, f.Hint = name, lintHintOf(name, command)
			}
			out = append(out, f)
			continue
		}
		sh.read(raw)
		if m := reGolangciErr.FindStringSubmatch(l); m != nil && segmentMentions(seg, "golangci") {
			out = append(out, model.Failure{
				Kind: model.FailLint, Tool: golangci, Title: "golangci-lint could not run", Message: m[1],
				Excerpt: window(seg.Lines, i-2, i+3), LogLine: seg.First + i,
				Hint: "golangci-lint failed before linting: check the config file version, the Go version it was built with and the modules it loads.",
			})
		}
	}
	return overflow(out, golangci, model.FailLint, extra, "Run `golangci-lint run ./...` locally to see every issue.")
}

func segmentMentions(seg Segment, s string) bool {
	for _, l := range seg.Lines {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

func parseESLint(seg Segment) []model.Failure {
	var out []model.Failure
	extra := 0
	file := ""
	oxc := segmentMentions(seg, "oxlint")
	add := func(f model.Failure) {
		if len(out) >= maxPerTool {
			extra++
			return
		}
		out = append(out, f)
	}
	for i, l := range seg.Lines {
		if m := reESStylish.FindStringSubmatch(l); m != nil && file != "" {
			line, _ := strconv.Atoi(m[1])
			rule := m[4]
			tool := "eslint"
			if oxc {
				tool = "oxlint"
			}
			add(model.Failure{
				Kind: model.FailLint, Tool: tool, Rule: rule, Title: lintTitle(rule, m[3]), File: file, Line: line, Message: m[3],
				Excerpt: []string{file, l}, LogLine: seg.First + i, Hint: lintHint(tool, rule),
			})
			continue
		}
		if m := reESUnix.FindStringSubmatch(l); m != nil {
			line, _ := strconv.Atoi(m[2])
			tool := "eslint"
			if oxc || strings.Contains(m[5], "(") {
				tool = "oxlint"
			}
			add(model.Failure{
				Kind: model.FailLint, Tool: tool, Rule: m[5], Title: lintTitle(m[5], m[4]), File: m[1], Line: line, Message: m[4],
				Excerpt: []string{l}, LogLine: seg.First + i, Hint: lintHint(tool, m[5]),
			})
			continue
		}
		if m := reOxlint.FindStringSubmatch(l); m != nil {
			said := m[1] + m[2]
			f := model.Failure{
				Kind: model.FailLint, Tool: "oxlint", Title: shortMsg(said), Message: said, LogLine: seg.First + i,
				Hint: "Run `npx oxlint` locally; the rule name is in front of the message, fix the code or disable that rule in the config with a reason.",
			}
			if r := reOxlintRule.FindStringSubmatch(said); r != nil {
				f.Rule = r[1]
			}
			end := i + 1
			for end < len(seg.Lines) && end < i+maxExcerpt {
				next := seg.Lines[end]
				if reOxlint.MatchString(next) || (f.File != "" && strings.TrimSpace(next) == "") {
					break
				}
				if lm := reOxlintLoc.FindStringSubmatch(next); lm != nil {
					f.File = lm[1]
					f.Line, _ = strconv.Atoi(lm[2])
				}
				end++
			}
			f.Excerpt = window(seg.Lines, i, end)
			add(f)
			continue
		}
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") && !reESSummary.MatchString(l) {
			file = t
		}
	}
	return overflow(out, "eslint", model.FailLint, extra, "Run the linter locally to see every issue.")
}

func lintTitle(rule, msg string) string {
	if rule == "" {
		return shortMsg(msg)
	}
	return rule + ": " + shortMsg(msg)
}

func lintHint(tool, rule string) string {
	cmd := "npx eslint ."
	if tool == "oxlint" {
		cmd = "npx oxlint"
	}
	if rule == "" {
		return "Run `" + cmd + "` locally; this is a parse or config error, so check the syntax of the file and the parser options."
	}
	return "Run `" + cmd + "` locally; fix the code for rule " + rule + " or turn the rule off in the config with a reason."
}
