package diag

import (
	"regexp"
	"sort"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

// StripANSI removes terminal escape sequences from s.
func StripANSI(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	return ansiPattern.ReplaceAllString(s, "")
}

func stripTimestamp(l string) string {
	i := strings.IndexByte(l, ' ')
	if i < 20 || i > 34 || l[i-1] != 'Z' || l[4] != '-' || l[10] != 'T' {
		return l
	}
	return l[i+1:]
}

// Segment is the log of one step: Lines hold the text without timestamps, Raw the same lines with them.
// First is the 1-based number of Lines[0] in the whole job log.
type Segment struct {
	Step       int
	Name       string
	First      int
	Lines      []string
	Raw        []string
	Failed     bool
	Conclusion model.Conclusion
}

func failedStep(s model.Step) bool {
	switch s.Conclusion {
	case model.ConclusionFailure, model.ConclusionTimedOut:
		return true
	case model.ConclusionCancelled:
		return s.StartedAt != nil
	}
	return false
}

func loggable(steps []model.Step) []model.Step {
	out := make([]model.Step, 0, len(steps))
	for _, s := range steps {
		if s.Conclusion == model.ConclusionSkipped || (s.Conclusion == model.ConclusionCancelled && s.StartedAt == nil) {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Number < out[b].Number })
	return out
}

func stepBoundary(msg string) bool {
	return strings.HasPrefix(msg, "##[group]Run ") || msg == "Post job cleanup." || strings.HasPrefix(msg, "Cleaning up orphan processes")
}

// Split cuts a job log into one Segment per step that produced output, assigning step numbers in order.
// skipped is the count of lines already dropped from the head of the log.
func Split(log string, skipped int, steps []model.Step) []Segment {
	if log == "" {
		return nil
	}
	log = strings.TrimPrefix(log, "\ufeff")
	log = strings.TrimSuffix(log, "\n")
	raw := strings.Split(log, "\n")
	logged := loggable(steps)
	var segs []Segment
	cur := 0
	start := 0
	inGroup := false
	inAction := false
	flush := func(end int) {
		seg := Segment{First: skipped + start + 1, Raw: make([]string, 0, end-start), Lines: make([]string, 0, end-start)}
		for _, l := range raw[start:end] {
			l = strings.TrimRight(StripANSI(l), "\r")
			seg.Raw = append(seg.Raw, l)
			seg.Lines = append(seg.Lines, stripTimestamp(l))
		}
		if cur < len(logged) {
			seg.Step, seg.Name, seg.Failed, seg.Conclusion = logged[cur].Number, logged[cur].Name, failedStep(logged[cur]), logged[cur].Conclusion
		}
		segs = append(segs, seg)
	}
	for i, l := range raw {
		msg := stripTimestamp(strings.TrimRight(StripANSI(l), "\r"))
		if i > start && !inGroup && !inAction && stepBoundary(msg) && cur < len(logged)-1 {
			flush(i)
			cur++
			start = i
		}
		switch {
		case strings.HasPrefix(msg, "##[group]"):
			inGroup = true
		case strings.HasPrefix(msg, "##[endgroup]"):
			inGroup = false
		case strings.HasPrefix(msg, "##[start-action"):
			inAction = true
		case strings.HasPrefix(msg, "##[end-action"):
			inAction = false
		}
	}
	flush(len(raw))
	return segs
}

// Lines returns the whole log as clean lines without timestamps, one entry per raw line.
func Lines(log string) []string {
	log = strings.TrimSuffix(strings.TrimPrefix(log, "\ufeff"), "\n")
	if log == "" {
		return nil
	}
	raw := strings.Split(log, "\n")
	out := make([]string, len(raw))
	for i, l := range raw {
		out[i] = stripTimestamp(strings.TrimRight(StripANSI(l), "\r"))
	}
	return out
}
