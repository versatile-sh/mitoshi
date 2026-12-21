package junit

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var (
	tapPoint     = regexp.MustCompile(`^(\s*)(not ok|ok)(?:\s+(\d+))?(?:\s+-)?\s*(.*)$`)
	tapSubtest   = regexp.MustCompile(`^(\s*)# Subtest:\s*(.*)$`)
	tapPlan      = regexp.MustCompile(`^1\.\.(\d+)`)
	tapDirective = regexp.MustCompile(`(?i)\s+#\s*(skip\w*|todo)\b.*$`)
	tapDuration  = regexp.MustCompile(`^duration_ms:\s*([0-9.eE+-]+)`)
)

const maxTAPLine = 8 << 10

type tapScope struct {
	indent int
	name   string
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
	inYAML  bool
	yaml    []string
}

func newTAP() *tap { return &tap{kids: map[int]*tapKids{}} }

func (t *tap) Flush() []Event {
	t.inYAML = false
	return t.finalize()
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
		return nil
	}
	if t.pending != nil && trimmed == "---" {
		t.inYAML = true
		t.yaml = t.yaml[:0]
		return nil
	}
	evs := t.finalize()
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
	if m := tapPoint.FindStringSubmatch(s); m != nil {
		t.point(len(m[1]), m[2] == "ok", m[3], m[4])
	}
	return evs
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
	if m := tapDirective.FindStringSubmatch(desc); m != nil {
		desc = desc[:len(desc)-len(m[0])]
		if strings.EqualFold(m[1], "todo") {
			if !ok {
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
	parent, hasParent := 0, false
	for _, s := range t.scope {
		if s.indent >= indent {
			continue
		}
		if hasParent && len(suite) <= maxText {
			suite += "/"
		}
		if len(suite) <= maxText {
			suite += s.name
		}
		parent, hasParent = s.indent, true
	}
	p := &tapPending{top: !hasParent, parent: parent, hasParent: hasParent}
	if k := t.kids[indent]; k != nil {
		p.kids = *k
		delete(t.kids, indent)
	}
	p.res.Case = model.TestCase{Suite: clip(suite), Name: clip(desc), Status: status}
	t.closeScope(indent)
	t.pending = p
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

func (t *tap) finalize() []Event {
	p := t.pending
	if p == nil {
		return nil
	}
	t.pending = nil
	failing := p.res.Case.Failing()
	container := p.kids.n > 0 && (!failing || p.kids.failed)
	if failing {
		p.res.Output = outputLines(false, t.yaml...)
	}
	t.yaml = t.yaml[:0]
	if p.hasParent {
		k := t.kids[p.parent]
		if k == nil {
			k = &tapKids{}
			t.kids[p.parent] = k
		}
		k.n++
		k.failed = k.failed || failing
	}
	return []Event{{Result: p.res, Top: p.top, Container: container}}
}
