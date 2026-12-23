package diag

import (
	"regexp"
	"sort"
	"strings"
	"time"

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

func timestampLen(l string) int {
	i := strings.IndexByte(l, ' ')
	if i < 20 || i > 34 || l[i-1] != 'Z' || l[4] != '-' || l[10] != 'T' {
		return 0
	}
	return i
}

func stripTimestamp(l string) string {
	if n := timestampLen(l); n > 0 {
		return l[n+1:]
	}
	return l
}

func timeOf(l string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, l[:timestampLen(l)])
	if err != nil {
		return time.Time{}
	}
	return t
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

func cleanRaw(log string) []string {
	log = strings.TrimSuffix(strings.TrimPrefix(log, "\ufeff"), "\n")
	if log == "" {
		return nil
	}
	raw := strings.Split(log, "\n")
	for i, l := range raw {
		raw[i] = strings.TrimRight(StripANSI(l), "\r")
	}
	return raw
}

func withoutTimes(raw []string) []string {
	out := make([]string, len(raw))
	for i, l := range raw {
		out[i] = stripTimestamp(l)
	}
	return out
}

// Split cuts a job log into one Segment per step that wrote to it: the lines of a step start where the runner shows its command, while that step ran.
// skipped is the count of lines already dropped from the head of the log.
func Split(log string, skipped int, steps []model.Step) []Segment {
	raw := cleanRaw(log)
	if raw == nil {
		return nil
	}
	c := cutter{lines: withoutTimes(raw), raw: raw, steps: loggable(steps), names: namesOf(steps)}
	parts := c.parts(skipped > 0)
	segs := make([]Segment, len(parts))
	for n, p := range parts {
		end := len(raw)
		if n+1 < len(parts) {
			end = parts[n+1].from
		}
		seg := Segment{First: skipped + p.from + 1, Lines: c.lines[p.from:end:end], Raw: raw[p.from:end:end]}
		if p.step < len(c.steps) {
			s := c.steps[p.step]
			seg.Step, seg.Name, seg.Failed, seg.Conclusion = s.Number, s.Name, failedStep(s), s.Conclusion
		}
		segs[n] = seg
	}
	return segs
}

// Lines returns the whole log as clean lines without timestamps, one entry per raw line.
func Lines(log string) []string {
	raw := cleanRaw(log)
	if raw == nil {
		return nil
	}
	return withoutTimes(raw)
}
