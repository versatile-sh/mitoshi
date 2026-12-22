package a11y

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxProblems     = 20000
	maxProblemTests = 100
)

var order = []string{
	model.A11yCritical, model.A11ySerious, model.A11yError, model.A11yModerate, model.A11yWarning, model.A11yMinor, model.A11yNotice, "",
}

// Rank orders severities from the worst to the least; an unknown one comes last.
func Rank(severity string) int {
	if i := slices.Index(order, severity); i >= 0 {
		return i
	}
	return len(order)
}

type ruleKey struct{ tool, id string }

type joiner struct {
	scan     *model.A11yScan
	tests    map[string]int
	rules    map[ruleKey]int
	checks   map[ruleKey]int
	problems map[string]int
	cut      int
}

// Join puts the checks of a run together: one problem for each rule, view and element, however many tests found it.
// The second value is how many problems were left out.
func Join(checks []Check) (*model.A11yScan, int) {
	if len(checks) == 0 {
		return nil, 0
	}
	j := joiner{
		scan: &model.A11yScan{
			Tools: []model.A11yTool{}, Checks: []model.A11yCheck{}, Rules: []model.A11yRule{}, Problems: []model.A11yProblem{}, Tests: []model.UITest{},
		},
		tests: map[string]int{}, rules: map[ruleKey]int{}, checks: map[ruleKey]int{}, problems: map[string]int{},
	}
	for _, c := range checks {
		j.add(c)
	}
	return j.sorted(), j.cut
}

func (j *joiner) add(c Check) {
	if t := (model.A11yTool{Name: c.Tool, Version: c.Version}); !slices.Contains(j.scan.Tools, t) && len(j.scan.Tools) < 10 {
		j.scan.Tools = append(j.scan.Tools, t)
	}
	at, seen := j.checks[ruleKey{c.Tool, c.View}]
	if !seen {
		at = len(j.scan.Checks)
		j.checks[ruleKey{c.Tool, c.View}] = at
		j.scan.Checks = append(j.scan.Checks, model.A11yCheck{View: c.View, Tool: c.Tool})
	}
	j.scan.Checks[at].Checks++
	if c.Broken {
		j.scan.Checks[at].Failed++
		return
	}
	test := -1
	if c.Test != nil {
		if test, seen = j.tests[c.Test.ID]; !seen {
			test = len(j.scan.Tests)
			j.tests[c.Test.ID] = test
			j.scan.Tests = append(j.scan.Tests, *c.Test)
		}
	}
	found := map[int]int{}
	for _, f := range c.Found {
		rule := j.rule(c.Tool, f)
		for _, n := range f.Nodes {
			if at := j.problem(c, f, n, rule); at >= 0 {
				found[at]++
			}
		}
	}
	for at, n := range found {
		p := &j.scan.Problems[at]
		p.Count = max(p.Count, n)
		if test >= 0 && len(p.Tests) < maxProblemTests && !slices.Contains(p.Tests, test) {
			p.Tests = append(p.Tests, test)
		}
	}
}

func (j *joiner) rule(tool string, f Finding) int {
	key := ruleKey{tool, f.Rule}
	at, seen := j.rules[key]
	if !seen {
		at = len(j.scan.Rules)
		j.rules[key] = at
		j.scan.Rules = append(j.scan.Rules, model.A11yRule{ID: f.Rule, Tool: tool, Title: f.Title, Severity: f.Severity, WCAG: wcag(f.WCAG), HelpURL: f.HelpURL})
	}
	if r := &j.scan.Rules[at]; Rank(f.Severity) < Rank(r.Severity) {
		r.Severity = f.Severity
	}
	return at
}

func hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

func element(role, name, selector string) string {
	if name != "" {
		return role + "\x00" + name
	}
	return cmp.Or(selector, role)
}

// Everywhere identifies a problem on whatever view it is: the same rule about the same element.
func Everywhere(r model.A11yRule, p model.A11yProblem) string {
	return hash(r.Tool, r.ID, element(p.Role, p.Name, p.Selector))
}

func (j *joiner) problem(c Check, f Finding, n Node, rule int) int {
	id := hash(c.Tool, f.Rule, c.View, element(n.Role, n.Name, n.Selector))
	at, seen := j.problems[id]
	if !seen {
		if len(j.scan.Problems) >= maxProblems {
			j.cut++
			return -1
		}
		at = len(j.scan.Problems)
		j.problems[id] = at
		j.scan.Problems = append(j.scan.Problems, model.A11yProblem{
			ID: id, Rule: rule, View: c.View, Role: n.Role, Name: n.Name, Selector: n.Selector, Message: n.Message, Review: f.Review, Severity: f.Severity, Tests: []int{},
		})
	}
	p := &j.scan.Problems[at]
	if p.Review && !f.Review {
		p.Review, p.Message, p.Selector = false, n.Message, n.Selector
	}
	if Rank(f.Severity) < Rank(p.Severity) {
		p.Severity = f.Severity
	}
	return at
}

func (j *joiner) sorted() *model.A11yScan {
	s := j.scan
	old := slices.Clone(s.Rules)
	byRank := func(a, b model.A11yRule) int {
		return cmp.Or(cmp.Compare(Rank(a.Severity), Rank(b.Severity)), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Tool, b.Tool))
	}
	slices.SortFunc(s.Rules, byRank)
	for i := range s.Problems {
		s.Problems[i].Rule, _ = slices.BinarySearchFunc(s.Rules, old[s.Problems[i].Rule], byRank)
		slices.Sort(s.Problems[i].Tests)
	}
	slices.SortStableFunc(s.Problems, func(a, b model.A11yProblem) int {
		return cmp.Or(cmp.Compare(Rank(a.Severity), Rank(b.Severity)), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.View, b.View))
	})
	slices.SortFunc(s.Checks, func(a, b model.A11yCheck) int {
		return cmp.Or(cmp.Compare(a.View, b.View), cmp.Compare(a.Tool, b.Tool))
	})
	return s
}

// Delta is what changed between two runs. States has one entry for each problem of the newer run: new, known, or unknown when the older run did
// not check that view with that tool. Fixed are problems of the older run that the newer one looked for and did not find.
type Delta struct {
	States []string
	Fixed  []model.A11yProblem
}

// Compare tells what the newer run changed. With no older run every state is unknown.
func Compare(here, base *model.A11yScan) Delta {
	out := Delta{States: make([]string, len(here.Problems))}
	checked := func(s *model.A11yScan) map[ruleKey]bool {
		views := map[ruleKey]bool{}
		for _, c := range s.Checks {
			views[ruleKey{c.Tool, c.View}] = c.Checks > c.Failed
		}
		return views
	}
	ids := func(s *model.A11yScan) map[string]bool {
		set := map[string]bool{}
		for _, p := range s.Problems {
			set[p.ID] = true
		}
		return set
	}
	if base == nil {
		for i := range out.States {
			out.States[i] = model.UIUnknown
		}
		return out
	}
	before, known := checked(base), ids(base)
	for i, p := range here.Problems {
		switch {
		case known[p.ID]:
			out.States[i] = model.UIKnown
		case before[ruleKey{here.Rules[p.Rule].Tool, p.View}]:
			out.States[i] = model.UINew
		default:
			out.States[i] = model.UIUnknown
		}
	}
	now, still := checked(here), ids(here)
	for _, p := range base.Problems {
		if !still[p.ID] && now[ruleKey{base.Rules[p.Rule].Tool, p.View}] {
			out.Fixed = append(out.Fixed, p)
		}
	}
	return out
}
