package diag

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

var (
	reGoFail    = regexp.MustCompile(`^(\s*)--- FAIL: (\S+) \(`)
	reGoPkgFail = regexp.MustCompile(`^FAIL\t(\S+)(?:\t\S+)?\s*$`)
	reGoPanic   = regexp.MustCompile(`^panic: (.*)$`)
	reGoSrc     = regexp.MustCompile(`(\S+\.go):(\d+)(?::\d+)?:? ?(.*)`)
	reGoFrame   = regexp.MustCompile(`^\s+(\S+\.go):(\d+)`)
	reGoTimeout = regexp.MustCompile(`^panic: test timed out after (\S+)`)
	reGoRunning = regexp.MustCompile(`^\s+(Test\w+|Benchmark\w+|Fuzz\w+) \(`)
)

func goHint(name, pkg string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = "^" + p + "$"
	}
	if pkg == "" {
		pkg = "./..."
	}
	return "Run the test alone with `go test -run '" + strings.Join(parts, "/") + "' -count=1 -race " + pkg + "`; if it passes alone, suspect shared state, ordering or timing."
}

func goFrameLoc(lines []string, from int) (string, int) {
	for _, l := range lines[min(from, len(lines)):] {
		m := reGoFrame.FindStringSubmatch(l)
		if m == nil || strings.Contains(m[1], "/runtime/") || strings.Contains(m[1], "/testing/") || strings.Contains(m[1], "/go/src/") {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		return m[1], n
	}
	return "", 0
}

func goHasTestMarkers(lines []string) bool {
	for _, l := range lines {
		if strings.HasPrefix(l, "FAIL\t") || strings.HasPrefix(l, "ok  \t") || strings.HasPrefix(l, "--- FAIL") || strings.HasPrefix(l, "=== RUN") {
			return true
		}
	}
	return false
}

func parseGoTest(seg Segment) []model.Failure {
	for _, l := range seg.Lines {
		if strings.HasPrefix(l, `{"Time":`) || strings.HasPrefix(l, `{"Action":`) {
			if out := parseGoJSON(seg); len(out) > 0 {
				return out
			}
			break
		}
	}
	lines := seg.Lines
	type testFail struct {
		idx  int
		name string
		f    model.Failure
	}
	var tests []testFail
	names := map[string]bool{}
	for i, l := range lines {
		if m := reGoFail.FindStringSubmatch(l); m != nil {
			names[m[2]] = true
			tests = append(tests, testFail{idx: i, name: m[2]})
		}
	}
	pkgAfter := func(i int) string {
		for _, l := range lines[i:] {
			if m := reGoPkgFail.FindStringSubmatch(l); m != nil {
				return m[1]
			}
		}
		return ""
	}
	var out []model.Failure
	var kept []testFail
	for _, t := range tests {
		parent := false
		for n := range names {
			if strings.HasPrefix(n, t.name+"/") {
				parent = true
				break
			}
		}
		if parent {
			continue
		}
		indent := len(reGoFail.FindStringSubmatch(lines[t.idx])[1])
		var detail []string
		for j := t.idx + 1; j < len(lines) && len(detail) < 40; j++ {
			l := lines[j]
			if strings.TrimSpace(l) == "" {
				continue
			}
			if len(l)-len(strings.TrimLeft(l, " \t")) <= indent {
				break
			}
			detail = append(detail, strings.TrimSpace(l))
		}
		if len(detail) == 0 {
			for j := t.idx - 1; j >= 0 && len(detail) < 40; j-- {
				l := lines[j]
				if strings.HasPrefix(l, "=== RUN") || strings.HasPrefix(l, "=== CONT") {
					if strings.HasSuffix(l, " "+t.name) {
						break
					}
					continue
				}
				if strings.HasPrefix(l, "=== ") || strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "FAIL") || strings.HasPrefix(l, "ok ") {
					if len(detail) > 0 {
						break
					}
					continue
				}
				detail = append([]string{strings.TrimSpace(l)}, detail...)
			}
		}
		pkg := pkgAfter(t.idx)
		f := model.Failure{
			Kind: model.FailTest, Tool: "go test", Test: t.name, Title: t.name + " failed",
			Excerpt: detail, LogLine: seg.First + t.idx,
			Hint: goHint(t.name, pkg),
		}
		if pkg != "" {
			f.Title += " in " + pkg
		}
		for _, d := range detail {
			if m := reGoSrc.FindStringSubmatch(d); m != nil {
				f.File = m[1]
				f.Line, _ = strconv.Atoi(m[2])
				f.Message = m[3]
				break
			}
		}
		if f.Message == "" && len(detail) > 0 {
			f.Message = detail[0]
		}
		if f.Message == "" {
			f.Message = "test failed without output"
		}
		kept = append(kept, testFail{idx: t.idx, name: t.name, f: f})
	}
	for i, l := range lines {
		m := reGoPanic.FindStringSubmatch(l)
		if m == nil || reGoTimeout.MatchString(l) {
			continue
		}
		block := window(lines, i, i+maxExcerpt)
		file, line := goFrameLoc(lines, i)
		merged := false
		for k := range kept {
			gap := i - kept[k].idx
			if gap > 0 && gap <= 3 && kept[k].f.Message != "" && !strings.HasPrefix(kept[k].f.Message, "panic:") {
				kept[k].f.Message = "panic: " + shortMsg(m[1])
				kept[k].f.Excerpt = block
				if file != "" {
					kept[k].f.File, kept[k].f.Line = file, line
				}
				merged = true
				break
			}
		}
		if merged {
			continue
		}
		tool := "go"
		if goHasTestMarkers(lines) {
			tool = "go test"
		}
		out = append(out, model.Failure{
			Kind: model.FailTest, Tool: tool, Title: "panic: " + shortMsg(m[1]), Message: "panic: " + shortMsg(m[1]),
			File: file, Line: line, Excerpt: block, LogLine: seg.First + i,
			Hint: "Open the first frame of the goroutine trace that is in your code; a nil dereference or an index out of range there is the usual cause.",
		})
	}
	for _, k := range kept {
		out = append(out, k.f)
	}
	out = append(out, goTimeouts(seg)...)
	out = append(out, goRaces(seg)...)
	if len(out) == 0 {
		out = goPackageFails(seg)
	}
	return out
}

func goTimeouts(seg Segment) []model.Failure {
	var out []model.Failure
	for i, l := range seg.Lines {
		m := reGoTimeout.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		f := model.Failure{
			Kind: model.FailTimeout, Tool: "go test", Title: "go test timed out after " + m[1],
			Message: l, Excerpt: window(seg.Lines, i, i+maxExcerpt), LogLine: seg.First + i,
			Hint: "The test binary hit -timeout. Look for the test listed under \"running tests\" and a missing cancel, an unbuffered channel or a blocked lock; raise -timeout only if the work is legitimately long.",
		}
		for _, r := range seg.Lines[i+1 : min(i+8, len(seg.Lines))] {
			if rm := reGoRunning.FindStringSubmatch(r); rm != nil {
				f.Test = rm[1]
				f.Title = "go test timed out after " + m[1] + " in " + rm[1]
				break
			}
		}
		out = append(out, f)
		break
	}
	return out
}

func goRaces(seg Segment) []model.Failure {
	var out []model.Failure
	for i, l := range seg.Lines {
		if l != "WARNING: DATA RACE" || len(out) >= 5 {
			continue
		}
		file, line := goFrameLoc(seg.Lines, i)
		out = append(out, model.Failure{
			Kind: model.FailTest, Tool: "go test", Title: "data race detected", Message: "WARNING: DATA RACE",
			File: file, Line: line, Excerpt: window(seg.Lines, i, i+maxExcerpt), LogLine: seg.First + i,
			Hint: "Two goroutines touch the same memory without synchronization; guard it with a mutex or a channel, then rerun with `go test -race -count=5`.",
		})
	}
	return out
}

func goPackageFails(seg Segment) []model.Failure {
	var out []model.Failure
	for i, l := range seg.Lines {
		m := reGoPkgFail.FindStringSubmatch(l)
		if m == nil || strings.Contains(l, "[build failed]") || strings.Contains(l, "[setup failed]") {
			continue
		}
		from := i
		for from > 0 && !strings.HasPrefix(seg.Lines[from-1], "ok ") && !strings.HasPrefix(seg.Lines[from-1], "FAIL") && !strings.HasPrefix(seg.Lines[from-1], "?") {
			from--
		}
		out = append(out, model.Failure{
			Kind: model.FailTest, Tool: "go test", Title: "package " + m[1] + " failed", Message: "FAIL " + m[1],
			Excerpt: tail(seg.Lines[from:i+1], maxExcerpt), LogLine: seg.First + i,
			Hint: "The package failed without a failing test line: look for log.Fatal, os.Exit in TestMain or a crash in the output above.",
		})
	}
	return out
}

type goEvent struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
	Output  string `json:"Output"`
}

func parseGoJSON(seg Segment) []model.Failure {
	type key struct{ pkg, test string }
	outputs := map[key][]string{}
	failIdx := map[key]int{}
	var order []key
	for i, l := range seg.Lines {
		if !strings.HasPrefix(l, "{") {
			continue
		}
		var e goEvent
		if json.Unmarshal([]byte(l), &e) != nil || e.Action == "" {
			continue
		}
		k := key{e.Package, e.Test}
		switch e.Action {
		case "output":
			t := strings.TrimRight(e.Output, "\r\n")
			if strings.HasPrefix(t, "=== ") || strings.HasPrefix(t, "--- FAIL") || strings.HasPrefix(t, "--- PASS") {
				continue
			}
			outputs[k] = append(outputs[k], strings.TrimSpace(t))
		case "fail":
			if _, ok := failIdx[k]; !ok {
				failIdx[k] = i
				order = append(order, k)
			}
		}
	}
	var out []model.Failure
	for _, k := range order {
		if k.test == "" {
			continue
		}
		parent := false
		for _, o := range order {
			if o.pkg == k.pkg && strings.HasPrefix(o.test, k.test+"/") {
				parent = true
			}
		}
		if parent {
			continue
		}
		detail := outputs[k]
		f := model.Failure{
			Kind: model.FailTest, Tool: "go test", Test: k.test, Title: k.test + " failed in " + k.pkg,
			Excerpt: detail, LogLine: seg.First + failIdx[k],
			Hint: goHint(k.test, k.pkg),
		}
		for _, d := range detail {
			if m := reGoSrc.FindStringSubmatch(d); m != nil {
				f.File = m[1]
				f.Line, _ = strconv.Atoi(m[2])
				f.Message = m[3]
				break
			}
		}
		if f.Message == "" && len(detail) > 0 {
			f.Message = detail[0]
		}
		if f.Message == "" {
			f.Message = "test failed without output"
		}
		out = append(out, f)
	}
	if len(out) > 0 {
		return out
	}
	for _, k := range order {
		if k.test != "" {
			continue
		}
		detail := outputs[k]
		kind, title := model.FailTest, "package "+k.pkg+" failed"
		for _, d := range detail {
			if strings.Contains(d, "[build failed]") || strings.Contains(d, "[setup failed]") {
				kind, title = model.FailBuild, "package "+k.pkg+" failed to build"
			}
		}
		msg := "package failed"
		if len(detail) > 0 {
			msg = detail[0]
		}
		out = append(out, model.Failure{
			Kind: kind, Tool: "go test", Title: title, Message: msg, Excerpt: tail(detail, maxExcerpt), LogLine: seg.First + failIdx[k],
			Hint: "Run `go test " + k.pkg + "` locally; a package failure without a failing test is a build error, a crash or a TestMain exit.",
		})
	}
	return out
}
