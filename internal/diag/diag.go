// Package diag turns the log text and the job and step metadata of a failed job into diagnosed failures.
// It is pure: no network, no clock, no logging of log content.
package diag

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxExcerpt   = 30
	maxLineBytes = 400
	maxTitle     = 140
	maxPerTool   = 25
	tabStop      = 4
)

// Input is one failed job with its log, its annotations and optional JUnit XML artifacts.
type Input struct {
	Job         model.Job
	Log         model.JobLog
	Annotations []model.Annotation
	JUnit       [][]byte
}

type parser func(Segment) []model.Failure

var parsers = []parser{
	parseGoTest, parseGoBuild, parseJest, parsePlaywright, parseMocha, parsePytest, parseGolangci, parseESLint, parseTSC, parseNPM, parseDocker,
	parseInfra, parsePermission,
}

func isFailed(c model.Conclusion) bool {
	return c == model.ConclusionFailure || c == model.ConclusionTimedOut || c == model.ConclusionCancelled
}

// Diagnose returns the failures of one job: parsers run over the log of each failed step, then annotations and JUnit add what the log lacks.
func Diagnose(in Input) []model.Failure {
	var out []model.Failure
	segs := Split(in.Log.Text, in.Log.SkippedLines, in.Job.Steps)
	anyFailed := false
	for _, seg := range segs {
		anyFailed = anyFailed || seg.Failed
	}
	for _, seg := range segs {
		if !seg.Failed && (anyFailed || !isFailed(in.Job.Conclusion)) {
			continue
		}
		out = append(out, diagnoseSegment(seg)...)
	}
	out = append(out, onlyNew(out, fromAnnotations(in))...)
	for _, x := range in.JUnit {
		out = append(out, ParseJUnit(x)...)
	}
	if in.Job.Conclusion == model.ConclusionTimedOut && !hasKind(out, model.FailTimeout) {
		out = append(out, timeoutFailure(in.Job))
	}
	if len(out) == 0 && in.Job.Conclusion == model.ConclusionCancelled {
		out = append(out, cancelledFailure(in.Job))
	}
	if len(out) == 0 && isFailed(in.Job.Conclusion) {
		out = append(out, jobFailure(in))
	}
	return finalize(in.Job, dedupe(out))
}

func hasKind(fs []model.Failure, kind string) bool {
	for _, f := range fs {
		if f.Kind == kind {
			return true
		}
	}
	return false
}

func diagnoseSegment(seg Segment) []model.Failure {
	seg = withoutTasks(seg)
	var out []model.Failure
	for _, p := range parsers {
		out = append(out, p(seg)...)
	}
	out = dropWeak(out)
	if len(out) == 0 && (seg.Failed || seg.Step == 0) && seg.Conclusion != model.ConclusionCancelled {
		out = append(out, genericFailure(seg))
	}
	for i := range out {
		if out[i].StepNumber == 0 {
			out[i].StepNumber = seg.Step
		}
	}
	return out
}

func onlyNew(have, extra []model.Failure) []model.Failure {
	seen := map[string]bool{}
	for _, f := range have {
		seen[f.Kind+"|"+f.Tool+"|"+f.Title] = true
	}
	var out []model.Failure
	for _, f := range extra {
		if !seen[f.Kind+"|"+f.Tool+"|"+f.Title] {
			out = append(out, f)
		}
	}
	return out
}

func jobFailure(in Input) model.Failure {
	f := model.Failure{
		Kind: model.FailUnknown, Title: "Job failed", Message: "no log or annotation explains the failure",
		Hint: "Open the job on GitHub: its log was not available here, so the cause is unknown.",
	}
	if i := slices.IndexFunc(in.Job.Steps, failedStep); i >= 0 {
		f.Title, f.StepNumber = "Step \""+in.Job.Steps[i].Name+"\" failed", in.Job.Steps[i].Number
	}
	if in.Log.Text != "" {
		f.Message = "the log has no line of what failed"
		f.Hint = "Open the job on GitHub: the log does not show what failed, so the cause is unknown."
	}
	for _, a := range in.Annotations {
		if a.Level == "failure" && a.Message != "" {
			f.Message, f.Excerpt = a.Message, strings.Split(a.Message, "\n")
			break
		}
	}
	return f
}

func dropWeak(fs []model.Failure) []model.Failure {
	strong := false
	for _, f := range fs {
		if !weak(f) {
			strong = true
		}
	}
	if !strong {
		return fs
	}
	out := fs[:0]
	for _, f := range fs {
		if weak(f) {
			continue
		}
		out = append(out, f)
	}
	return out
}

var reExit = regexp.MustCompile(`exit code (\d+)`)

func stepKindOf(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "lint") || strings.Contains(n, "vet") || strings.Contains(n, "format"):
		return model.FailLint
	case strings.Contains(n, "test") || strings.Contains(n, "e2e"):
		return model.FailTest
	case strings.Contains(n, "build") || strings.Contains(n, "compile"):
		return model.FailBuild
	case strings.Contains(n, "install") || strings.Contains(n, "dependenc"):
		return model.FailDependency
	}
	return model.FailUnknown
}

var reSignal = regexp.MustCompile(`^\s*(?:✘|✖|×|FAIL\b|Error:|Assertion failed|AssertionError)|AssertionError`)

const signalReach = 29

func isSignal(l string) bool {
	return strings.HasPrefix(l, "##[error]") || reSignal.MatchString(l)
}

func lastIndex(lines []string, ok func(string) bool) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if ok(lines[i]) {
			return i
		}
	}
	return -1
}

func firstSignalBefore(lines []string, end int) int {
	for i := max(0, end-signalReach); i < end; i++ {
		if isSignal(lines[i]) && !strings.HasPrefix(lines[i], "##[error]Process completed") {
			return i
		}
	}
	return -1
}

func genericFailure(seg Segment) model.Failure {
	last := lastIndex(seg.Lines, func(l string) bool { return strings.HasPrefix(l, "##[error]") })
	f := model.Failure{
		Kind:  stepKindOf(seg.Name),
		Title: "Step \"" + seg.Name + "\" failed",
		Hint:  "Read the excerpt, then run the command of this step locally to reproduce the failure.",
	}
	if seg.Name == "" {
		f.Title = "Job failed"
	}
	if last < 0 {
		at := lastIndex(seg.Lines, func(l string) bool { return reSignal.MatchString(l) })
		if at < 0 {
			f.Message = "the step failed without an error line"
			f.Excerpt = tail(seg.Lines, 15)
			f.LogLine = seg.First + max(len(seg.Lines)-1, 0)
			return f
		}
		f.Message = strings.TrimSpace(seg.Lines[at])
		f.Excerpt = window(seg.Lines, at-15, at+4)
		f.LogLine = seg.First + at
		return f
	}
	f.Message = strings.TrimSpace(strings.TrimPrefix(seg.Lines[last], "##[error]"))
	if m := reExit.FindStringSubmatch(f.Message); m != nil {
		f.Title += " with exit code " + m[1]
	}
	from := max(0, last-15)
	cause := -1
	if strings.HasPrefix(f.Message, "Process completed with exit code") {
		cause = firstSignalBefore(seg.Lines, last)
	}
	if cause >= 0 {
		f.Message = strings.TrimSpace(strings.TrimPrefix(seg.Lines[cause], "##[error]"))
		from = max(0, min(from, cause-1))
	}
	f.Excerpt = append([]string(nil), seg.Lines[from:last+1]...)
	f.LogLine = seg.First + last
	if code, ok := exitCodeOf(seg.Lines[last]); ok {
		return classifyExit(f, seg, code)
	}
	return f
}

func timeoutFailure(j model.Job) model.Failure {
	f := model.Failure{Kind: model.FailTimeout, Title: "Job timed out", Message: "the job hit its time limit", Hint: "Look which step took longest and make it faster. Raise the limit (timeout-minutes) only if the work is meant to take this long."}
	if j.TimeoutMinutes > 0 {
		f.Message = "the job hit its limit of " + strconv.Itoa(j.TimeoutMinutes) + " minutes"
		f.Hint = "Look which step took longest and make it faster. The limit is " + strconv.Itoa(j.TimeoutMinutes) + " minutes; raise it (timeout-minutes) only if the work is meant to take this long."
	}
	return f
}

func cancelledFailure(_ model.Job) model.Failure {
	return model.Failure{
		Kind: model.FailCancelled, Title: "Job was cancelled", Message: "the job was cancelled before it finished",
		Hint: "Look for a newer run that stopped it (a concurrency group with cancel-in-progress), for a job of the same group that failed first (fail-fast), or for a person who stopped it.",
	}
}

func tail(lines []string, n int) []string {
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return append([]string(nil), lines...)
}

func window(lines []string, from, to int) []string {
	from, to = max(from, 0), min(to, len(lines))
	if from >= to {
		return nil
	}
	return append([]string(nil), lines[from:to]...)
}

func cleanText(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return cutText(strings.TrimSpace(s), limit)
}

func cutText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	s = s[:limit]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "..."
}

func inColumns(s string) string {
	var b strings.Builder
	column := 0
	for _, r := range s {
		switch {
		case b.Len() > 4*maxLineBytes:
			return b.String()
		case r == '\t':
			n := tabStop - column%tabStop
			b.WriteString(strings.Repeat(" ", n))
			column += n
		case !unicode.IsControl(r):
			b.WriteRune(r)
			column++
		}
	}
	return strings.TrimRightFunc(b.String(), unicode.IsSpace)
}

func cleanExcerpt(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > maxExcerpt {
		lines = lines[:maxExcerpt]
	}
	out, shared := make([]string, len(lines)), math.MaxInt
	for i, l := range lines {
		out[i] = inColumns(l)
		if out[i] != "" {
			shared = min(shared, len(out[i])-len(strings.TrimLeft(out[i], " ")))
		}
	}
	for i, l := range out {
		out[i] = cutText(l[min(shared, len(l)):], maxLineBytes)
	}
	return out
}

func failureKey(f model.Failure) string {
	id := f.Test
	if id == "" {
		id = f.File + ":" + strconv.Itoa(f.Line)
	}
	return strings.Join([]string{f.Kind, f.Tool, id, f.Title}, "|")
}

// Key identifies a failure across attempts and runs: kind, tool, test or location, and title; never the job or the log position.
func Key(f model.Failure) string { return failureKey(f) }

func failureID(job int64, f model.Failure) string {
	h := sha256.Sum256([]byte(strconv.FormatInt(job, 10) + "|" + strconv.Itoa(f.StepNumber) + "|" + failureKey(f)))
	return "f:" + hex.EncodeToString(h[:6])
}

func dedupe(fs []model.Failure) []model.Failure {
	seen := map[string]bool{}
	out := make([]model.Failure, 0, len(fs))
	for _, f := range fs {
		k := strconv.Itoa(f.StepNumber) + "|" + failureKey(f)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	return out
}

func finalize(j model.Job, fs []model.Failure) []model.Failure {
	for i := range fs {
		f := &fs[i]
		f.JobID = j.ID
		f.Title = cleanText(f.Title, maxTitle)
		f.Test = cleanText(f.Test, maxTitle*2)
		f.File = cleanText(f.File, 300)
		f.Message = cleanText(f.Message, 600)
		f.Excerpt = cleanExcerpt(f.Excerpt)
		f.ID = failureID(j.ID, *f)
	}
	return fs
}

func unprefix(l string) string {
	l = strings.TrimPrefix(l, "##[error]")
	l = strings.TrimPrefix(l, "##[warning]")
	return strings.TrimPrefix(l, "Error: ")
}

func shortMsg(s string) string { return cleanText(s, 100) }

func weak(f model.Failure) bool {
	return (f.Tool == "npm" || f.Tool == "pnpm") && f.Kind == model.FailUnknown
}
