package junit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	tapSubtest   = regexp.MustCompile(`^(\s*)# Subtest:\s*(.*)$`)
	tapPlan      = regexp.MustCompile(`^1\.\.(\d+)`)
	tapDirective = regexp.MustCompile(`(?i)\s+#\s*(skip\w*|todo)\b.*$`)
	tapDuration  = regexp.MustCompile(`^duration_ms:\s*([0-9.eE+-]+)`)
	tapTime      = regexp.MustCompile(`\s+#\s*time=([0-9.]+)(ms|s)?$`)
)

const maxTAPLine = 8 << 10

type tapScope struct {
	indent int
	name   string
	group  *tapPending
}

type tapKids struct {
	n      int
	failed bool
}

type tapPending struct {
	res       Result
	top       bool
	parent    int
	hasParent bool
	kids      tapKids
}

type tap struct {
	scope   []tapScope
	kids    map[int]*tapKids
	pending *tapPending
	last    tapPending
	events  []Event
	inYAML  bool
	margin  int
	yaml    []string
	text    []byte
	grouped bool
}

func newTAP() *tap { return &tap{kids: map[int]*tapKids{}} }

func (t *tap) Flush() []Event {
	t.inYAML = false
	return append(slices.Clone(t.finalize()), t.closeGroups(0)...)
}

func (t *tap) closeGroups(indent int) (evs []Event) {
	for i := len(t.scope) - 1; i >= 0 && t.scope[i].indent >= indent; i-- {
		s := t.scope[i]
		t.scope = t.scope[:i]
		if s.group == nil {
			continue
		}
		t.pending, t.yaml, t.text = s.group, t.yaml[:0], t.text[:0]
		t.adoptKids(t.pending, s.indent)
		evs = append(evs, t.finalize()...)
	}
	return evs
}

func (t *tap) adoptKids(p *tapPending, indent int) {
	if k := t.kids[indent]; k != nil {
		p.kids = *k
		delete(t.kids, indent)
	}
}

func (t *tap) Feed(line []byte) []Event {
	s := strings.TrimRight(string(line), "\r\n")
	if len(s) > maxTAPLine {
		s = s[:maxTAPLine]
	}
	trimmed := strings.TrimSpace(s)
	if t.inYAML {
		if trimmed == "..." {
			t.inYAML = false
			return t.finalize()
		}
		t.yamlLine(trimmed)
		t.keep(s[min(len(s)-len(strings.TrimLeft(s, " ")), t.margin):])
		return nil
	}
	if t.pending != nil && trimmed == "---" {
		t.inYAML, t.margin = true, strings.Index(s, "---")
		t.yaml, t.text = t.yaml[:0], t.text[:0]
		return nil
	}
	if note, ok := strings.CutPrefix(trimmed, "#"); ok && t.pending != nil && t.pending.res.Case.Failing() && !tapSubtest.MatchString(s) {
		t.note(strings.TrimPrefix(note, " "))
		return nil
	}
	evs := t.finalize()
	if n, ok, number, desc, found := tapPoint(s, trimmed); found {
		t.point(n, ok, number, desc)
		return evs
	}
	if trimmed == "}" && t.grouped {
		return append(slices.Clone(evs), t.closeGroups(strings.Index(s, "}"))...)
	}
	if m := tapSubtest.FindStringSubmatch(s); m != nil {
		t.openScope(len(m[1]), strings.TrimSpace(m[2]))
		return evs
	}
	if m := tapPlan.FindStringSubmatch(s); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			evs = append(evs, Event{Planned: n})
		}
		return evs
	}
	return evs
}

func tapPoint(s, trimmed string) (indent int, ok bool, number, desc string, found bool) {
	rest, ok := strings.CutPrefix(trimmed, "ok")
	if !ok {
		if rest, found = strings.CutPrefix(trimmed, "not ok"); !found {
			return 0, false, "", "", false
		}
	}
	after := strings.TrimLeft(rest, " \t")
	if n := len(after) - len(strings.TrimLeft(after, "0123456789")); n > 0 && len(after) < len(rest) {
		number, rest = after[:n], after[n:]
		after = strings.TrimLeft(rest, " \t")
	}
	if len(after) < len(rest) {
		after = strings.TrimPrefix(after, "-")
	}
	return strings.Index(s, trimmed), ok, number, strings.TrimLeft(after, " \t"), true
}

func (t *tap) openScope(indent int, name string) {
	t.closeScope(indent)
	t.scope = append(t.scope, tapScope{indent: indent, name: name})
}

func (t *tap) closeScope(indent int) {
	for len(t.scope) > 0 && t.scope[len(t.scope)-1].indent >= indent {
		t.scope = t.scope[:len(t.scope)-1]
	}
}

func (t *tap) point(indent int, ok bool, number, desc string) {
	status := model.TestPassed
	if !ok {
		status = model.TestFailed
	}
	desc, group := strings.CutSuffix(desc, " {")
	t.grouped = t.grouped || group
	took := 0.0
	if m := tapTime.FindStringSubmatch(desc); m != nil {
		desc = desc[:len(desc)-len(m[0])]
		if took, _ = strconv.ParseFloat(m[1], 64); m[2] == "ms" {
			took /= 1000
		}
	}
	if m := tapDirective.FindStringSubmatch(desc); m != nil {
		desc = desc[:len(desc)-len(m[0])]
		if strings.EqualFold(m[1], "todo") {
			if !ok || t.grouped {
				status = model.TestSkipped
			}
		} else {
			status = model.TestSkipped
		}
	}
	desc = strings.TrimSpace(strings.ReplaceAll(desc, `\#`, "#"))
	if desc == "" {
		desc = "test " + number
	}
	suite := ""
	var above []string
	parent, hasParent := 0, false
	for _, s := range t.scope {
		if s.indent >= indent {
			continue
		}
		above = append(above, s.name)
		if hasParent && len(suite) <= maxText {
			suite += "/"
		}
		if len(suite) <= maxText {
			suite += s.name
		}
		parent, hasParent = s.indent, true
	}
	t.last = tapPending{top: !hasParent, parent: parent, hasParent: hasParent}
	t.last.res.Case, t.last.res.Above = model.TestCase{Suite: clip(suite), Name: clip(desc), Status: status, DurationS: nonNegative(took)}, above
	if group {
		p := t.last
		t.closeScope(indent)
		t.scope = append(t.scope, tapScope{indent: indent, name: desc, group: &p})
		return
	}
	t.adoptKids(&t.last, indent)
	t.closeScope(indent)
	t.pending = &t.last
}

func (t *tap) yamlLine(line string) {
	if t.pending == nil {
		return
	}
	if m := tapDuration.FindStringSubmatch(line); m != nil {
		if ms, err := strconv.ParseFloat(m[1], 64); err == nil {
			t.pending.res.Case.DurationS = nonNegative(ms / 1000)
		}
		return
	}
	if line != "" && len(t.yaml) < 4*model.MaxResultOutput {
		t.yaml = append(t.yaml, line)
	}
}

func (t *tap) note(line string) {
	if line != "" && len(t.yaml) < 4*model.MaxResultOutput {
		t.yaml = append(t.yaml, line)
	}
	t.keep(line)
}

func (t *tap) keep(line string) {
	if t.pending != nil && t.pending.res.Case.Failing() && len(t.text)+len(line) < maxFailure {
		t.text = append(append(t.text, line...), '\n')
	}
}

func (t *tap) finalize() []Event {
	p := t.pending
	if p == nil {
		return nil
	}
	t.pending = nil
	failing := p.res.Case.Failing()
	container := p.kids.n > 0 && (!failing || p.kids.failed)
	if failing {
		p.res.Output, p.res.Text = outputLines(false, t.yaml...), string(t.text)
	}
	t.yaml, t.text = t.yaml[:0], t.text[:0]
	if p.hasParent {
		k := t.kids[p.parent]
		if k == nil {
			k = &tapKids{}
			t.kids[p.parent] = k
		}
		k.n++
		k.failed = k.failed || failing
	}
	t.events = append(t.events[:0], Event{Result: p.res, Top: p.top, Container: container})
	return t.events
}
