package uicover

import (
	"cmp"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/a11y"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Base is the run that a report is compared with. Without one Why is a no-base reason, and Report is what the run left.
type Base struct {
	Run    model.Run
	Report model.UIReport
	Why    string
}

func startOf(run model.Run) model.UIBase {
	at := run.CreatedAt
	if run.StartedAt != nil {
		at = *run.StartedAt
	}
	return model.UIBase{RunID: run.ID, RunAttempt: run.Attempt, RunNumber: run.Number, SHA: run.SHA, At: at}
}

func lacksShards(r model.UIReport) bool {
	return r.Coverage != nil && r.Coverage.Shards != nil && len(r.Coverage.Shards.Missing) > 0
}

// OpensPages says whether the tests of a tool use an interface, so that one that failed may have stopped before it used or checked everything.
func OpensPages(framework string) bool {
	return framework == model.E2EPlaywright || framework == model.E2ECypress
}

// Partial reports whether something of the report may be missing: a shard, an artifact, lines of one, or what a failed test had still to do.
func Partial(r model.UIReport) bool { return len(r.Notes) > 0 || r.Failed > 0 || lacksShards(r) }

// Gaps names what may hide controls or problems of a run.
func Gaps(run model.Run, r model.UIReport) []string {
	out := []string{}
	add := func(reason string) {
		if !slices.Contains(out, reason) {
			out = append(out, reason)
		}
	}
	if run.Status != model.StatusCompleted {
		add(model.UIGapRunning)
	}
	if lacksShards(r) {
		add(model.SkipMissingShard)
	}
	for _, n := range r.Notes {
		add(n.Reason)
	}
	if r.Failed > 0 {
		add(model.UIGapFailed)
	}
	return out
}

type index struct {
	own    map[string]map[string]bool
	shared map[string]bool
	any    map[string]bool
}

func indexOf(c *model.UICoverage) index {
	x := index{own: map[string]map[string]bool{}, shared: map[string]bool{}, any: map[string]bool{}}
	for _, v := range c.Views {
		x.own[v.View] = map[string]bool{}
		for _, o := range v.Controls {
			key := keyOf(o)
			x.own[v.View][key] = len(o.Tests) > 0
			x.any[key] = x.any[key] || len(o.Tests) > 0
		}
	}
	for _, o := range c.Shared {
		x.shared[keyOf(o)] = len(o.Tests) > 0
	}
	return x
}

func (x index) find(view string, c model.UIControl) (known, used bool) {
	key, own := keyOf(c), x.any
	if view != "" {
		own = x.own[view]
	}
	usedShared, shared := x.shared[key]
	usedAlone, alone := own[key]
	return shared || alone, usedShared || usedAlone
}

func judge(x *index, view string, c model.UIControl, row *model.UIControlRow) {
	if x == nil {
		return
	}
	known, used := x.find(view, c)
	if row.State = model.UIKnown; !known {
		row.State = model.UINew
	}
	row.Lost = used && len(c.Tests) == 0
}

func rowOf(view string, c model.UIControl, x *index) model.UIControlRow {
	row := model.UIControlRow{
		ID: c.ID, View: view, Role: c.Role, Name: c.Name, To: c.To, TestID: c.TestID, Selector: c.Selector, In: c.In, Count: c.Count, Off: c.Off, Tests: len(c.Tests),
	}
	judge(x, view, c, &row)
	return row
}

func order(r model.UIControlRow) int {
	switch {
	case r.State == model.UINew && r.Tests == 0:
		return 0
	case r.Lost:
		return 1
	case r.Tests == 0:
		return 2
	}
	return 3
}

func problemsOf(scan *model.A11yScan) map[string]int {
	if scan == nil {
		return nil
	}
	out := map[string]int{}
	for _, c := range scan.Checks {
		if c.Checks > c.Failed {
			out[c.View] += 0
		}
	}
	for _, p := range scan.Problems {
		if !p.Review {
			out[p.View]++
		}
	}
	return out
}

func viewRow(v model.UIView, x *index, problems map[string]int) model.UIViewRow {
	row := model.UIViewRow{View: v.View, UICount: v.Count(), Tests: len(v.Tests)}
	if n, ok := problems[v.View]; ok {
		row.Problems = &n
	}
	if x == nil {
		return row
	}
	if row.State = model.UIKnown; x.own[v.View] == nil {
		row.State = model.UINew
	}
	fresh, untested := 0, 0
	for _, c := range v.Controls {
		if r := rowOf(v.View, c, x); r.State == model.UINew {
			fresh++
			if r.Tests == 0 {
				untested++
			}
		}
	}
	row.New, row.Untested = &fresh, &untested
	return row
}

// Coverage answers what the tests of a run used of the interface and, with a base, what the run changed. Every lists all controls instead of the first MaxUIRows.
func Coverage(run model.Run, r model.UIReport, base Base, every bool) model.UIRunCoverage {
	out := model.UIRunCoverage{
		Repo: run.Repo, RunID: run.ID, RunAttempt: run.Attempt, Tools: []string{}, Views: []model.UIViewRow{}, Controls: []model.UIControlRow{},
		Unopened: []model.UIUnopened{}, NoBase: base.Why, Gaps: Gaps(run, r), Notes: append([]model.CoverageNote{}, r.Notes...),
		Sources: append([]string{}, r.Sources...),
	}
	c := r.Coverage
	if c == nil {
		return out
	}
	out.Tools, out.Tests, out.Total, out.Unopened, out.Shards = c.Tools, len(c.Tests), new(c.Count()), c.Unopened, c.Shards
	var x *index
	if b := base.Report.Coverage; base.Why == "" && b != nil {
		x = new(indexOf(b))
		out.Base = new(startOf(base.Run))
		out.Base.Total, out.Base.Partial = new(b.Count()), Partial(base.Report)
	}
	views, on := make([]int, len(c.Shared)), make([]string, len(c.Shared))
	problems := problemsOf(r.Access)
	for _, v := range c.Views {
		out.Views = append(out.Views, viewRow(v, x, problems))
		for _, o := range v.Controls {
			out.Controls = append(out.Controls, rowOf(v.View, o, x))
		}
		for _, s := range v.Shared {
			if views[s.Control]++; views[s.Control] == 1 {
				on[s.Control] = v.View
			}
		}
	}
	for i, o := range c.Shared {
		row := rowOf("", o, x)
		row.Views, row.On = views[i], on[i]
		out.Controls = append(out.Controls, row)
		out.Shared.Controls++
		if row.Tests > 0 {
			out.Shared.Used++
		}
	}
	if x != nil {
		out.Change = &model.UIChange{}
		for _, row := range out.Controls {
			if row.State == model.UINew {
				out.Change.New++
				if row.Tests == 0 {
					out.Change.Untested++
				}
			}
			if row.Lost {
				out.Change.Lost++
			}
		}
	}
	slices.SortStableFunc(out.Controls, func(a, b model.UIControlRow) int { return cmp.Compare(order(a), order(b)) })
	if !every && len(out.Controls) > model.MaxUIRows {
		out.Controls = out.Controls[:model.MaxUIRows]
	}
	return out
}

type testList struct {
	from []model.UITest
	at   map[int]int
	list []model.UITest
}

func (t *testList) pick(tests []int) []int {
	out := []int{}
	for _, i := range tests {
		if i < 0 || i >= len(t.from) {
			continue
		}
		n, seen := t.at[i]
		if !seen {
			n = len(t.list)
			t.at[i] = n
			t.list = append(t.list, t.from[i])
		}
		out = append(out, n)
	}
	return out
}

// View answers what stands where on one view; false when no test opened it. The controls are compared with cover and the problems with access.
func View(r model.UIReport, cover, access Base, name string) (model.UIViewMap, bool) {
	c := r.Coverage
	if c == nil {
		return model.UIViewMap{}, false
	}
	n := slices.IndexFunc(c.Views, func(v model.UIView) bool { return v.View == name })
	if n < 0 {
		return model.UIViewMap{}, false
	}
	v := c.Views[n]
	var x *index
	if b := cover.Report.Coverage; cover.Why == "" && b != nil {
		x = new(indexOf(b))
	}
	problems := problemsOf(r.Access)
	out := model.UIViewMap{View: name, Row: viewRow(v, x, problems), Screens: []model.UIMapScreen{}, Controls: []model.UIMapControl{}, Problems: []model.A11yProblemRow{}}
	_, out.Checked = problems[name]
	for _, s := range v.Screens {
		out.Screens = append(out.Screens, model.UIMapScreen{Screen: s.Screen, Viewport: c.Screens[s.Screen], Page: s.Page})
	}
	about := map[string][]int{}
	if r.Access != nil {
		var states []string
		if before := access.Report.Access; access.Why == "" && before != nil {
			states = a11y.Compare(r.Access, before).States
		}
		g := groups{}
		for i, p := range r.Access.Problems {
			if p.View == name {
				g.add(r.Access, p, stateAt(states, i))
			}
		}
		out.Problems = g.sorted()
		for i, p := range out.Problems {
			if id := p.Places[0].Control; id != "" {
				about[id] = append(about[id], i)
			}
		}
	}
	tests := testList{from: c.Tests, at: map[int]int{}, list: []model.UITest{}}
	add := func(view string, o model.UIControl) {
		m := model.UIMapControl{UIControlRow: rowOf(view, o, x), Shared: view == "", Places: o.Places, UsedBy: tests.pick(o.Tests), Problems: about[o.ID]}
		if m.Problems == nil {
			m.Problems = []int{}
		}
		out.Controls = append(out.Controls, m)
	}
	for _, o := range v.Controls {
		add(name, o)
	}
	for _, s := range v.Shared {
		o := c.Shared[s.Control]
		o.Places = s.Places
		add("", o)
	}
	out.Opened = tests.pick(v.Tests)
	out.Tests = tests.list
	return out, true
}

func stateAt(states []string, i int) string {
	if states == nil {
		return ""
	}
	return states[i]
}

type groups struct {
	at    map[string]int
	rows  []model.A11yProblemRow
	tests []map[int]bool
}

func (g *groups) add(s *model.A11yScan, p model.A11yProblem, state string) {
	rule := s.Rules[p.Rule]
	id := a11y.Everywhere(rule, p)
	key := id
	if p.Review {
		key += "?"
	}
	at, seen := g.at[key]
	if !seen {
		if g.at == nil {
			g.at = map[string]int{}
		}
		at = len(g.rows)
		g.at[key] = at
		g.tests = append(g.tests, map[int]bool{})
		g.rows = append(g.rows, model.A11yProblemRow{
			ID: id, Rule: rule.ID, Tool: rule.Tool, Severity: p.Severity, Role: p.Role, Name: p.Name, Selector: p.Selector, Message: p.Message,
			Count: p.Count, Review: p.Review, State: state,
		})
	}
	row := &g.rows[at]
	row.Count = max(row.Count, p.Count)
	if a11y.Rank(p.Severity) < a11y.Rank(row.Severity) {
		row.Severity = p.Severity
	}
	if row.State == "" || state == model.UINew || (state == model.UIKnown && row.State == model.UIUnknown) {
		row.State = state
	}
	for _, t := range p.Tests {
		g.tests[at][t] = true
	}
	row.Tests = len(g.tests[at])
	row.Places = append(row.Places, model.A11yPlace{View: p.View, Control: p.Control, State: state})
}

func (g *groups) sorted() []model.A11yProblemRow {
	first := func(r model.A11yProblemRow) int {
		switch {
		case r.Review:
			return 2
		case r.State == model.UINew:
			return 0
		}
		return 1
	}
	slices.SortStableFunc(g.rows, func(a, b model.A11yProblemRow) int {
		return cmp.Or(cmp.Compare(first(a), first(b)), cmp.Compare(a11y.Rank(a.Severity), a11y.Rank(b.Severity)))
	})
	return append([]model.A11yProblemRow{}, g.rows...)
}

func grouped(s *model.A11yScan, states []string) []model.A11yProblemRow {
	g := groups{}
	for i, p := range s.Problems {
		g.add(s, p, stateAt(states, i))
	}
	return g.sorted()
}

func rulesOf(s *model.A11yScan, problems []model.A11yProblemRow) []model.A11yRuleCount {
	type key struct{ tool, id string }
	out, at := make([]model.A11yRuleCount, len(s.Rules)), map[key]int{}
	views := make([]map[string]bool, len(s.Rules))
	for i, r := range s.Rules {
		out[i] = model.A11yRuleCount{ID: r.ID, Tool: r.Tool, Title: r.Title, Severity: r.Severity, WCAG: r.WCAG, HelpURL: r.HelpURL}
		views[i], at[key{r.Tool, r.ID}] = map[string]bool{}, i
	}
	for _, p := range problems {
		if p.Review {
			continue
		}
		i := at[key{p.Tool, p.Rule}]
		out[i].Problems++
		for _, on := range p.Places {
			views[i][on.View] = true
		}
	}
	for i := range out {
		out[i].Views = len(views[i])
	}
	return out
}

func severities(problems []model.A11yProblemRow) (total map[string]int, review int) {
	total = map[string]int{}
	for _, p := range problems {
		if p.Review {
			review++
			continue
		}
		total[p.Severity]++
	}
	return total, review
}

func sum(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// Access answers which accessibility problems the tested pages of a run have and, with a base, what the run changed.
// Every lists all problems instead of the first MaxUIRows.
func Access(run model.Run, r model.UIReport, base Base, every bool) model.A11yRun {
	out := model.A11yRun{
		Repo: run.Repo, RunID: run.ID, RunAttempt: run.Attempt, Tools: []model.A11yTool{}, BaseTools: []model.A11yTool{}, Checks: []model.A11yCheck{}, Rules: []model.A11yRuleCount{},
		Problems: []model.A11yProblemRow{}, Fixed: []model.A11yProblemRow{}, NoBase: base.Why, Gaps: Gaps(run, r), Notes: append([]model.CoverageNote{}, r.Notes...),
		Sources: append([]string{}, r.Sources...),
	}
	s := r.Access
	if s == nil {
		return out
	}
	var states []string
	if before := base.Report.Access; base.Why == "" && before != nil {
		delta := a11y.Compare(s, before)
		states = delta.States
		total, _ := severities(grouped(before, nil))
		out.Base, out.BaseTools, out.Change = new(startOf(base.Run)), before.Tools, &model.A11yChange{}
		out.Base.Problems, out.Base.Partial = new(sum(total)), Partial(base.Report)
		gone := groups{}
		for _, p := range delta.Fixed {
			if !p.Review {
				gone.add(before, p, "")
			}
		}
		out.Fixed = gone.sorted()
		out.Change.Fixed = len(out.Fixed)
	}
	out.Problems = grouped(s, states)
	out.Tools, out.Checks, out.Rules = s.Tools, s.Checks, rulesOf(s, out.Problems)
	out.Total, out.Review = severities(out.Problems)
	for _, p := range out.Problems {
		if out.Change == nil || p.Review {
			continue
		}
		switch p.State {
		case model.UINew:
			out.Change.New++
		case model.UIKnown:
			out.Change.Known++
		default:
			out.Change.Unknown++
		}
	}
	if !every {
		out.Problems = out.Problems[:min(len(out.Problems), model.MaxUIRows)]
		out.Fixed = out.Fixed[:min(len(out.Fixed), model.MaxUIRows)]
	}
	return out
}

// Pull answers what one run of a pull request changed, from the two answers about it.
func Pull(run model.Run, cover model.UIRunCoverage, access model.A11yRun) model.UIPullRun {
	out := model.UIPullRun{
		RunID: run.ID, RunAttempt: run.Attempt, Workflow: run.Workflow, Total: cover.Total, Base: cover.Base, NoBase: cmp.Or(cover.NoBase, access.NoBase),
		Change: cover.Change, Access: access.Change, Gaps: cover.Gaps,
	}
	if out.Base == nil {
		out.Base = access.Base
	}
	if access.Total != nil {
		out.Problems = new(sum(access.Total))
	}
	return out
}

const (
	maxSummaryViews = 300
	maxSummaryRules = 200
)

// Record returns what is kept of a run: its report and its row in the lists.
func Record(run model.Run, class string, r model.UIReport) model.UIRecord {
	out := model.UIRunSummary{
		Repo: run.Repo, RunID: run.ID, RunAttempt: run.Attempt, RunNumber: run.Number, Workflow: run.Workflow, Branch: run.Branch, SHA: run.SHA,
		RefClass: class, At: startOf(run).At, Partial: Partial(r), Views: []model.UIViewCount{}, Rules: []model.A11yRuleCount{},
	}
	if c := r.Coverage; c != nil {
		out.Total, out.Unopened = new(c.Count()), len(c.Unopened)
		for _, v := range c.Views {
			out.Views = append(out.Views, model.UIViewCount{View: v.View, UICount: v.Count()})
		}
		slices.SortStableFunc(out.Views, func(a, b model.UIViewCount) int {
			return cmp.Compare(b.Controls-b.Used, a.Controls-a.Used)
		})
		out.Views = out.Views[:min(len(out.Views), maxSummaryViews)]
	}
	if s := r.Access; s != nil {
		problems := grouped(s, nil)
		out.Problems, out.Review = severities(problems)
		out.Checked = len(problemsOf(s))
		out.Rules = rulesOf(s, problems)
		out.Rules = out.Rules[:min(len(out.Rules), maxSummaryRules)]
	}
	return model.UIRecord{Ref: run.RunRef, Summary: out, Report: r}
}
