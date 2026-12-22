package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxInterfaceTests  = 5
	maxInterfacePlaces = 5

	showUntested = "untested"
	showNew      = "new"
	showLost     = "lost"
	showUsed     = "used"
	showAll      = "all"
	showKnown    = "known"
	showFixed    = "fixed"
	showReview   = "review"
)

// InterfaceFilter picks the runs that the interface over time is read from.
type InterfaceFilter struct{ Repo, Workflow, Ref, Since, Until string }

// InterfaceReader reads which controls of an interface tests used and which accessibility problems the tested pages have.
type InterfaceReader interface {
	InterfaceRun(ctx context.Context, repo string, id int64, attempt int) (model.UIRunCoverage, error)
	InterfaceView(ctx context.Context, repo string, id int64, attempt int, view string) (model.UIViewMap, error)
	InterfacePull(ctx context.Context, repo string, number int) (model.UIPull, error)
	InterfaceAccess(ctx context.Context, repo string, id int64, attempt int) (model.A11yRun, error)
	InterfaceFleet(ctx context.Context, f InterfaceFilter) (model.UIFleet, error)
}

type controlRow struct {
	Used      bool              `json:"used"`
	Tests     int               `json:"tests"`
	Count     int               `json:"count"`
	Views     int               `json:"views,omitempty"`
	Disabled  bool              `json:"disabled,omitempty"`
	State     string            `json:"state,omitempty"`
	Lost      bool              `json:"lost,omitempty"`
	UsedBy    []string          `json:"used_by,omitempty"`
	Untrusted map[string]string `json:"untrusted"`
}

func present(m map[string]string) map[string]string {
	for k, v := range m {
		if v == "" {
			delete(m, k)
		} else {
			m[k] = clipText(v, clipLine)
		}
	}
	return m
}

func controlRowOf(c model.UIControlRow) controlRow {
	return controlRow{
		Used: c.Tests > 0, Tests: c.Tests, Count: c.Count, Views: c.Views, Disabled: c.Off, State: c.State, Lost: c.Lost,
		Untrusted: present(map[string]string{"view": c.View, "role": c.Role, "name": c.Name, "to": c.To, "test_id": c.TestID, "selector": c.Selector, "in": c.In}),
	}
}

func shows(only string, c model.UIControlRow) bool {
	switch only {
	case showNew:
		return c.State == model.UINew
	case showLost:
		return c.Lost
	case showUsed:
		return c.Tests > 0
	case showAll:
		return true
	}
	return c.Tests == 0
}

type viewRow struct {
	model.UICount
	Tests     int               `json:"tests"`
	State     string            `json:"state,omitempty"`
	New       *int              `json:"new"`
	Untested  *int              `json:"untested"`
	Problems  *int              `json:"problems"`
	Untrusted map[string]string `json:"untrusted"`
}

func viewRowOf(v model.UIViewRow) viewRow {
	return viewRow{UICount: v.UICount, Tests: v.Tests, State: v.State, New: v.New, Untested: v.Untested, Problems: v.Problems, Untrusted: present(map[string]string{"view": v.View})}
}

type interfaceArgs struct {
	Repo    string `json:"repo"`
	RunID   int64  `json:"run_id"`
	Attempt int    `json:"run_attempt"`
	Number  int    `json:"number"`
	View    string `json:"view"`
	Show    string `json:"show"`
	Limit   int    `json:"limit"`
}

func getInterfaceCoverage(ctx context.Context, b InterfaceReader, args json.RawMessage) (any, error) {
	var a interfaceArgs
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, true); err != nil {
		return nil, err
	}
	if a.RunID < 0 || a.Attempt < 0 || a.Number < 0 || (a.RunID == 0) == (a.Number == 0) {
		return nil, badArgs("give the run_id of a run or the number of a pull request")
	}
	limit, err := checkLimit(a.Limit, defaultE2ERows, maxE2ERows)
	if err != nil {
		return nil, err
	}
	switch {
	case a.Number > 0:
		return interfaceOfPull(ctx, b, a.Repo, a.Number)
	case a.View != "":
		return interfaceOfView(ctx, b, a, limit)
	}
	c, err := b.InterfaceRun(ctx, a.Repo, a.RunID, a.Attempt)
	if err != nil {
		return nil, err
	}
	if c.Total == nil {
		return nil, Public("the run left no interface files: its tests do not use a collector, or their artifact was not read")
	}
	rows, matched := []controlRow{}, 0
	for _, one := range c.Controls {
		if !shows(a.Show, one) {
			continue
		}
		if matched++; len(rows) < limit {
			rows = append(rows, controlRowOf(one))
		}
	}
	views := slices.Clone(c.Views)
	slices.SortStableFunc(views, func(x, y model.UIViewRow) int { return (y.Controls - y.Used) - (x.Controls - x.Used) })
	least := []viewRow{}
	for _, v := range views[:min(len(views), limit)] {
		least = append(least, viewRowOf(v))
	}
	unopened := []map[string]map[string]string{}
	for _, v := range c.Unopened[:min(len(c.Unopened), limit)] {
		unopened = append(unopened, map[string]map[string]string{"untrusted": present(map[string]string{"view": v.View, "from": strings.Join(v.From[:min(len(v.From), maxInterfacePlaces)], ", ")})})
	}
	return map[string]any{
		"repo": c.Repo, "run_id": c.RunID, "run_attempt": c.RunAttempt, "tests": c.Tests, "total": c.Total, "share": c.Total.Share(), "change": c.Change, "base": c.Base, "no_base": c.NoBase,
		"gaps": c.Gaps, "views": least, "views_total": len(views), "controls": rows, "matched": matched, "truncated": matched > len(rows), "unopened": unopened, "unopened_total": len(c.Unopened),
		"coverage": noteRows(c.Notes), "notice": UntrustedNotice,
	}, nil
}

func interfaceOfView(ctx context.Context, b InterfaceReader, a interfaceArgs, limit int) (any, error) {
	v, err := b.InterfaceView(ctx, a.Repo, a.RunID, a.Attempt, a.View)
	if err != nil {
		return nil, err
	}
	only := a.Show
	if only == "" {
		only = showAll
	}
	rows, matched := []controlRow{}, 0
	for _, c := range v.Controls {
		if !shows(only, c.UIControlRow) {
			continue
		}
		if matched++; len(rows) >= limit {
			continue
		}
		row, titles := controlRowOf(c.UIControlRow), []string{}
		for _, i := range c.UsedBy[:min(len(c.UsedBy), maxInterfaceTests)] {
			row.UsedBy = append(row.UsedBy, v.Tests[i].ID)
			titles = append(titles, clipText(strings.Join(v.Tests[i].TitlePath, " › "), clipRunName))
		}
		if len(titles) > 0 {
			row.Untrusted["used_by"] = strings.Join(titles, "; ")
		}
		rows = append(rows, row)
	}
	return map[string]any{
		"repo": a.Repo, "run_id": a.RunID, "view": viewRowOf(v.Row), "controls": rows, "matched": matched, "truncated": matched > len(rows), "opened_by_tests": len(v.Opened),
		"accessibility_problems": len(v.Problems), "accessibility_checked": v.Checked, "notice": UntrustedNotice,
	}, nil
}

type interfaceChange struct {
	RunID      int64             `json:"run_id"`
	RunAttempt int               `json:"run_attempt"`
	Total      *model.UICount    `json:"total"`
	Base       *model.UIBase     `json:"base"`
	NoBase     string            `json:"no_base,omitempty"`
	Change     *model.UIChange   `json:"change"`
	Problems   *int              `json:"problems"`
	Access     *model.A11yChange `json:"accessibility"`
	Gaps       []string          `json:"gaps"`
	Untrusted  map[string]string `json:"untrusted"`
}

func interfaceOfPull(ctx context.Context, b InterfaceReader, repo string, number int) (any, error) {
	p, err := b.InterfacePull(ctx, repo, number)
	if err != nil {
		return nil, err
	}
	rows := make([]interfaceChange, 0, len(p.Runs))
	for _, r := range p.Runs {
		rows = append(rows, interfaceChange{
			RunID: r.RunID, RunAttempt: r.RunAttempt, Total: r.Total, Base: r.Base, NoBase: r.NoBase, Change: r.Change, Problems: r.Problems, Access: r.Access, Gaps: r.Gaps,
			Untrusted: present(map[string]string{"workflow": r.Workflow}),
		})
	}
	return map[string]any{"repo": p.Repo, "number": p.Number, "sha": p.SHA, "runs": rows, "reading": p.Reading, "notice": UntrustedNotice}, nil
}

type accessRow struct {
	Severity  string            `json:"severity,omitempty"`
	WCAG      []string          `json:"wcag"`
	State     string            `json:"state,omitempty"`
	Review    bool              `json:"review,omitempty"`
	Count     int               `json:"count"`
	Views     int               `json:"views"`
	Tests     int               `json:"tests"`
	Untrusted map[string]string `json:"untrusted"`
}

func criteriaNumbers(list []model.WCAGCriterion) []string {
	out := []string{}
	for _, c := range list {
		out = append(out, c.Number+" "+c.Name+" ("+c.Level+")")
	}
	return out
}

func accessRowOf(p model.A11yProblemRow, rules map[[2]string]model.A11yRuleCount) accessRow {
	rule := rules[[2]string{p.Tool, p.Rule}]
	var views []string
	for _, at := range p.Places[:min(len(p.Places), maxInterfacePlaces)] {
		views = append(views, at.View)
	}
	return accessRow{
		Severity: p.Severity, WCAG: criteriaNumbers(rule.WCAG), State: p.State, Review: p.Review, Count: p.Count, Views: len(p.Places), Tests: p.Tests,
		Untrusted: present(map[string]string{
			"rule": p.Rule, "title": rule.Title, "help_url": rule.HelpURL, "role": p.Role, "name": p.Name, "selector": p.Selector, "message": p.Message, "views": strings.Join(views, ", "),
		}),
	}
}

func getAccessibilityProblems(ctx context.Context, b InterfaceReader, args json.RawMessage) (any, error) {
	var a struct {
		interfaceArgs
		Rule string `json:"rule"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, true); err != nil {
		return nil, err
	}
	if a.RunID <= 0 || a.Attempt < 0 {
		return nil, badArgs("run_id must be a positive number")
	}
	limit, err := checkLimit(a.Limit, defaultE2ERows, maxE2ERows)
	if err != nil {
		return nil, err
	}
	got, err := b.InterfaceAccess(ctx, a.Repo, a.RunID, a.Attempt)
	if err != nil {
		return nil, err
	}
	if got.Total == nil {
		return nil, Public("no accessibility results: the tests of this run saved none, or their artifact was not read")
	}
	rules := map[[2]string]model.A11yRuleCount{}
	for _, r := range got.Rules {
		rules[[2]string{r.Tool, r.ID}] = r
	}
	list := got.Problems
	if a.Show == showFixed {
		list = got.Fixed
	}
	rows, matched := []accessRow{}, 0
	for _, p := range list {
		wanted := p.Review == (a.Show == showReview)
		if a.Show == showNew || a.Show == showKnown {
			wanted = wanted && p.State == a.Show
		}
		if !wanted || (a.Rule != "" && p.Rule != a.Rule) || (a.View != "" && !slices.ContainsFunc(p.Places, func(at model.A11yPlace) bool { return at.View == a.View })) {
			continue
		}
		if matched++; len(rows) < limit {
			rows = append(rows, accessRowOf(p, rules))
		}
	}
	return map[string]any{
		"repo": got.Repo, "run_id": got.RunID, "run_attempt": got.RunAttempt, "total": got.Total, "to_review": got.Review, "views_checked": len(got.Checks), "change": got.Change, "base": got.Base,
		"no_base": got.NoBase, "gaps": got.Gaps, "problems": rows, "matched": matched, "truncated": matched > len(rows), "can_read_text": got.CanReadDetail, "coverage": noteRows(got.Notes),
		"notice": UntrustedNotice,
	}, nil
}

type interfaceRepoRow struct {
	Repo       string            `json:"repo"`
	Runs       int               `json:"runs"`
	RunID      int64             `json:"run_id"`
	RunAttempt int               `json:"run_attempt"`
	At         time.Time         `json:"at"`
	Partial    bool              `json:"partial,omitempty"`
	Total      *model.UICount    `json:"total"`
	First      *model.UICount    `json:"first"`
	Unopened   int               `json:"unopened_views"`
	Problems   map[string]int    `json:"problems"`
	Untrusted  map[string]string `json:"untrusted"`
}

type interfaceStatRow struct {
	Repo      string            `json:"repo"`
	RunID     int64             `json:"run_id"`
	Controls  int               `json:"controls,omitempty"`
	Used      *int              `json:"used,omitempty"`
	Runs      int               `json:"runs,omitempty"`
	Checked   int               `json:"checked_runs,omitempty"`
	Problems  *int              `json:"problems_now,omitempty"`
	Severity  string            `json:"severity,omitempty"`
	WCAG      []string          `json:"wcag,omitempty"`
	Untrusted map[string]string `json:"untrusted"`
}

func listInterfaceCoverage(ctx context.Context, b InterfaceReader, args json.RawMessage) (any, error) {
	var a struct {
		Repo     string `json:"repo"`
		Workflow string `json:"workflow"`
		Ref      string `json:"ref"`
		Since    string `json:"since"`
		Until    string `json:"until"`
		Limit    int    `json:"limit"`
	}
	if err := decode(args, &a); err != nil {
		return nil, err
	}
	if err := checkRepo(a.Repo, false); err != nil {
		return nil, err
	}
	limit, err := checkLimit(a.Limit, defaultE2ERows, maxE2ERows)
	if err != nil {
		return nil, err
	}
	f, err := b.InterfaceFleet(ctx, InterfaceFilter{Repo: a.Repo, Workflow: a.Workflow, Ref: a.Ref, Since: a.Since, Until: a.Until})
	if err != nil {
		return nil, err
	}
	repos, views, rules := []interfaceRepoRow{}, []interfaceStatRow{}, []interfaceStatRow{}
	for _, r := range f.Repos[:min(len(f.Repos), limit)] {
		repos = append(repos, interfaceRepoRow{
			Repo: r.Repo, Runs: r.Runs, RunID: r.Latest.RunID, RunAttempt: r.Latest.RunAttempt, At: r.Latest.At, Partial: r.Latest.Partial, Total: r.Latest.Total, First: r.First,
			Unopened: r.Latest.Unopened, Problems: r.Latest.Problems, Untrusted: present(map[string]string{"workflow": r.Workflow, "branch": r.Latest.Branch}),
		})
	}
	for _, v := range f.Views[:min(len(f.Views), limit)] {
		views = append(views, interfaceStatRow{Repo: v.Repo, RunID: v.RunID, Controls: v.Controls, Used: new(v.Used), Untrusted: present(map[string]string{"workflow": v.Workflow, "view": v.View})})
	}
	for _, r := range f.Rules[:min(len(f.Rules), limit)] {
		rules = append(rules, interfaceStatRow{
			Repo: r.Repo, RunID: r.RunID, Runs: r.Runs, Checked: r.Checked, Problems: new(r.Problems), Severity: r.Severity, WCAG: criteriaNumbers(r.WCAG),
			Untrusted: present(map[string]string{"workflow": r.Workflow, "rule": r.ID, "title": r.Title, "help_url": r.HelpURL}),
		})
	}
	return map[string]any{
		"repos": repos, "repos_total": len(f.Repos), "least_used_views": views, "views_total": len(f.Views), "returning_rules": rules, "rules_total": len(f.Rules), "coverage": f.Coverage, "notice": UntrustedNotice,
	}, nil
}

func init() {
	of := func(more map[string]any) map[string]any {
		more["repo"] = prop("string", "Repository as owner/name.")
		more["run_attempt"] = prop("integer", "Run attempt. Default: the latest.")
		more["limit"] = prop("integer", "Maximum rows of each list, 1 to 50. Default 20.")
		return more
	}
	choice := func(text string, names ...string) map[string]any {
		return map[string]any{"type": "string", "description": text, "enum": names}
	}
	Register(Spec{
		Name: "get_interface_coverage",
		Description: "Tell which controls of the interface (links, buttons, fields) the browser tests of a run used, by view: the share in use, the views with most unused controls, the controls that no test touched, the views no test opened, and against the base branch what is new without a test and what lost its test. " +
			"Set view for the controls of one view with the tests that used them, or number for what the runs of a pull request changed. gaps says why something may be missing; with no base nothing is called new.",
		Schema: objectSchema([]string{"repo"}, of(map[string]any{
			"run_id": prop("integer", "GitHub Actions run id. Give this or number."),
			"number": prop("integer", "Pull request number. Give this or run_id."),
			"view":   prop("string", "One view, spelled as in views, such as /orders/:id."),
			"show":   choice("Which controls to list. Default: untested for a run, all for one view.", showUntested, showNew, showLost, showUsed, showAll),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, getInterfaceCoverage)
	Register(Spec{
		Name:        "get_accessibility_problems",
		Description: "List the accessibility problems that axe or pa11y found on the pages the tests of a run opened, worst first: the rule, its WCAG criteria, the element, on how many views it is, and whether it is new, known or fixed against the base branch. Use it to repair them: selector and message say what to change.",
		Schema: objectSchema([]string{"repo", "run_id"}, of(map[string]any{
			"run_id": prop("integer", "GitHub Actions run id."),
			"rule":   prop("string", "Only problems of this rule, such as button-name."),
			"view":   prop("string", "Only problems on this view."),
			"show":   choice("Which problems to list. Default: all but those that the tool leaves for a person to judge, which are review.", showAll, showNew, showKnown, showFixed, showReview),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassDiagnostics},
	}, getAccessibilityProblems)
	Register(Spec{
		Name:        "list_interface_coverage",
		Description: "Compare repositories over a time range by the share of interface controls that their browser tests use: the newest and the first run of each workflow, the views that tests use least and the accessibility rules that come back in most runs. Reads stored results only.",
		Schema: objectSchema(nil, withWindow(map[string]any{
			"repo":     prop("string", "Repository as owner/name. Default: every repository you can read."),
			"workflow": prop("string", "Only runs of this workflow."),
			"ref":      choice("Which runs. Default: those of the default branch.", model.RefDefault, model.RefPR, model.RefOther),
			"limit":    prop("integer", "Maximum rows of each list, 1 to 50. Default 20."),
		})),
		Annotations: Annotations{ReadOnly: true, DataClass: ClassRunMetadata},
	}, listInterfaceCoverage)
}
