package diag

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	groupMark    = "##[group]"
	errorMark    = "##[error]"
	cleanupLine  = "Post job cleanup."
	setupStep    = "Set up job"
	dockerCheck  = "##[group]Checking docker version"
	actionImage  = "##[group]Pull down action image "
	actionDocker = "##[group]Build container for action use: "
)

var (
	actionStep = regexp.MustCompile(`^Run (?:[\w.-]+/[\w./-]+@\S+|\.{1,2}/\S*)$`)
	stopLines  = []string{"Print service container logs: ", "Stop and remove container: ", "Remove container network: "}
	endLines   = []string{"Evaluate and set job outputs", "Evaluate and set environment url", "Uploading runner diagnostic logs", "Cleaning up orphan processes"}
)

type part struct{ from, step int }

type cutter struct {
	lines, raw []string
	steps      []model.Step
	names      map[string]bool
}

func namesOf(steps []model.Step) map[string]bool {
	names := make(map[string]bool, len(steps))
	for _, s := range steps {
		names[s.Name] = true
	}
	return names
}

func beginsWith(l string, starts []string) bool {
	return slices.ContainsFunc(starts, func(s string) bool { return strings.HasPrefix(l, s) })
}

func mayStart(l string) bool {
	return strings.HasPrefix(l, groupMark) || l == cleanupLine || beginsWith(l, stopLines) || beginsWith(l, endLines)
}

func isTitleOf(l, name string) bool {
	title, ok := strings.CutPrefix(l, groupMark)
	title = strings.TrimSpace(title)
	if cut, long := strings.CutSuffix(title, "..."); ok && long {
		return strings.HasPrefix(name, cut)
	}
	return ok && title == name
}

func (c cutter) closes(name string) bool {
	of, ok := strings.CutPrefix(name, "Post ")
	return ok && (c.names[of] || strings.HasPrefix(of, "Run "))
}

func (c cutter) shows(l string, s model.Step) bool {
	switch {
	case s.Name == setupStep:
		return false
	case s.Name == "Complete job":
		return beginsWith(l, endLines)
	case s.Name == "Initialize containers":
		return strings.HasPrefix(l, dockerCheck)
	case s.Name == "Stop containers":
		return beginsWith(l, stopLines)
	case c.closes(s.Name):
		return l == cleanupLine
	case strings.HasPrefix(l, actionImage):
		return strings.HasPrefix(s.Name, "Pull ")
	case strings.HasPrefix(l, actionDocker):
		return strings.HasPrefix(s.Name, "Build ")
	}
	return strings.HasPrefix(l, groupMark+"Run ") && !actionStep.MatchString(s.Name)
}

func second(t time.Time) time.Time { return t.Truncate(time.Second) }

func begun(s model.Step, t time.Time) bool {
	return s.StartedAt != nil && !t.IsZero() && !second(*s.StartedAt).After(second(t))
}

func over(s model.Step, t time.Time) bool {
	return s.CompletedAt != nil && !t.IsZero() && second(*s.CompletedAt).Before(second(t))
}

func (c cutter) startedBy(i, cur int, inGroup bool) int {
	l, t := c.lines[i], timeOf(c.raw[i])
	titled, fits := -1, -1
	for k := cur + 1; k < len(c.steps); k++ {
		s := c.steps[k]
		timed := begun(s, t)
		if !timed && s.StartedAt != nil && !t.IsZero() || over(s, t) {
			continue
		}
		if titled < 0 && isTitleOf(l, s.Name) {
			titled = k
		}
		if fits < 0 && (timed || !inGroup) && c.shows(l, s) {
			fits = k
		}
	}
	if titled >= 0 && (fits < 0 || titled <= fits || strings.HasPrefix(c.steps[fits].Name, "Run ")) {
		return titled
	}
	return fits
}

func (c cutter) writersAt(t time.Time) (first, last int) {
	for k, s := range c.steps {
		if begun(s, t) {
			last = k
		}
	}
	for first = last; first > 0 && !over(c.steps[first-1], t); first-- {
		continue
	}
	return first, last
}

func (c cutter) parts(headless bool) []part {
	first, last := 0, 0
	if headless {
		first, last = c.writersAt(timeOf(c.raw[0]))
	}
	out := []part{{0, first}}
	nested, inGroup := 0, false
	for i, l := range c.lines {
		cur := out[len(out)-1].step
		if i > 0 && nested == 0 && cur < len(c.steps)-1 && mayStart(l) {
			if to := c.startedBy(i, cur, inGroup); to > cur {
				out = append(out, part{i, to})
			}
		}
		switch {
		case strings.HasPrefix(l, groupMark):
			inGroup = true
		case strings.HasPrefix(l, "##[endgroup]"):
			inGroup = false
		case strings.HasPrefix(l, "##[start-action"):
			nested++
		case strings.HasPrefix(l, "##[end-action"):
			nested = max(0, nested-1)
		}
	}
	if len(out) > 1 {
		last = min(last, out[1].step-1)
	}
	out[0].step = max(first, last)
	return c.withSilentFailures(out)
}

func (c cutter) withSilentFailures(parts []part) []part {
	out := make([]part, 0, len(parts))
	for n, p := range parts {
		out = append(out, p)
		end, next := len(c.lines), len(c.steps)
		if n+1 < len(parts) {
			end, next = parts[n+1].from, parts[n+1].step
		}
		for k := p.step + 1; k < next; k++ {
			if from := c.errorOf(k, p, end); from < end {
				out = append(out, part{from, k})
				break
			}
		}
	}
	return out
}

func (c cutter) errorOf(k int, before part, end int) int {
	s, prev := c.steps[k], c.steps[before.step]
	if !failedStep(s) {
		return end
	}
	for i := before.from + 1; i < end; i++ {
		if !strings.HasPrefix(c.lines[i], errorMark) {
			continue
		}
		if t := timeOf(c.raw[i]); begun(s, t) && (!failedStep(prev) || over(prev, t)) {
			return i
		}
	}
	return end
}
