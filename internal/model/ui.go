package model

import (
	"context"
	"time"
)

// UISize is a width and a height in CSS pixels.
type UISize [2]int

// UIBox is a left, a top, a width and a height in CSS pixels, from the corner of the page.
type UIBox [4]int

// UICount counts controls and how many of them a test used.
type UICount struct {
	Controls int `json:"controls"`
	Used     int `json:"used"`
}

// Add returns the sum of two counts.
func (c UICount) Add(o UICount) UICount { return UICount{c.Controls + o.Controls, c.Used + o.Used} }

// Share returns the used part of the controls, nil when there are none.
func (c UICount) Share() *float64 {
	if c.Controls == 0 {
		return nil
	}
	return new(float64(c.Used) / float64(c.Controls))
}

// UITest is one test that opened a view; ID is the one it has in the browser test report of the same run. Every text is untrusted.
type UITest struct {
	ID        string   `json:"id"`
	Tool      string   `json:"tool"`
	Spec      string   `json:"spec"`
	Project   string   `json:"project"`
	TitlePath []string `json:"title_path"`
}

// UIPlace is where a control stood on a screen, which is an index of UICoverage.Screens. Look says that it stood there in the one look at the view that
// had the most controls: the boxes of a look fit together, while those of other tests may lie over them.
type UIPlace struct {
	Screen int   `json:"screen"`
	Box    UIBox `json:"box"`
	Look   bool  `json:"look,omitempty"`
}

// UIControl is one link, button, field or other thing a person can reach on a view. ID names it across runs. To is the view that a link opens and
// In the part of the page it is in. Count is how many alike a view has at once, Off says that it was never enabled, Tests are indexes of UICoverage.Tests.
type UIControl struct {
	ID       string    `json:"id"`
	Role     string    `json:"role"`
	Name     string    `json:"name,omitempty"`
	To       string    `json:"to,omitempty"`
	TestID   string    `json:"test_id,omitempty"`
	Selector string    `json:"selector,omitempty"`
	In       string    `json:"in,omitempty"`
	Count    int       `json:"count"`
	Off      bool      `json:"off,omitempty"`
	Places   []UIPlace `json:"places"`
	Tests    []int     `json:"tests"`
}

// UIScreen is one view at one size of the window. Most is how many controls stood on the page in its fullest look, and Page is the size it had then.
type UIScreen struct {
	Screen int    `json:"screen"`
	Page   UISize `json:"page"`
	Most   int    `json:"most,omitempty"`
}

// UIView is one address of the application with the controls that are only there, and those that it has in common with other views.
type UIView struct {
	View     string      `json:"view"`
	Screens  []UIScreen  `json:"screens"`
	Tests    []int       `json:"tests"`
	Controls []UIControl `json:"controls"`
	Shared   []UIShared  `json:"shared"`
}

// UIShared is where a control that several views have stands on one of them. Control is an index of UICoverage.Shared, which has no places itself.
type UIShared struct {
	Control int       `json:"control"`
	Places  []UIPlace `json:"places"`
}

// Count counts the own controls of the view.
func (v UIView) Count() UICount { return countOf(v.Controls) }

func countOf(list []UIControl) UICount {
	n := UICount{Controls: len(list)}
	for _, c := range list {
		if len(c.Tests) > 0 {
			n.Used++
		}
	}
	return n
}

// UIUnopened is a view that no test opened although a link leads to it; From are the views with such a link.
type UIUnopened struct {
	View string   `json:"view"`
	From []string `json:"from"`
}

// UICoverage is which controls the tests of one run used. Shared are the controls of several views that count once for the application: what stands in the
// header, the navigation, the side or the foot, the tabs, and what a person named as shared.
type UICoverage struct {
	Tools    []string     `json:"tools"`
	Screens  []UISize     `json:"screens"`
	Tests    []UITest     `json:"tests"`
	Views    []UIView     `json:"views"`
	Shared   []UIControl  `json:"shared"`
	Unopened []UIUnopened `json:"unopened"`
	Shards   *E2EShards   `json:"shards"`
}

// Count counts every control of the application once.
func (c *UICoverage) Count() UICount {
	n := countOf(c.Shared)
	for _, v := range c.Views {
		n = n.Add(v.Count())
	}
	return n
}

// The severities of an accessibility problem: the first four are the words of axe, the last three those of pa11y.
const (
	A11yCritical = "critical"
	A11ySerious  = "serious"
	A11yModerate = "moderate"
	A11yMinor    = "minor"
	A11yError    = "error"
	A11yWarning  = "warning"
	A11yNotice   = "notice"
)

// WCAGCriterion is one success criterion of the Web Content Accessibility Guidelines, such as 1.4.3, Contrast (Minimum), AA.
type WCAGCriterion struct {
	Number string `json:"number"`
	Name   string `json:"name,omitempty"`
	Level  string `json:"level,omitempty"`
}

// A11yTool is a program that checked pages; Version is empty when its result does not say it.
type A11yTool struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// A11yRule is a rule that found something. HelpURL is set only for an address that the maker of the tool documents.
type A11yRule struct {
	ID       string          `json:"id"`
	Tool     string          `json:"tool"`
	Title    string          `json:"title"`
	Severity string          `json:"severity,omitempty"`
	WCAG     []WCAGCriterion `json:"wcag"`
	HelpURL  string          `json:"help_url,omitempty"`
}

// A11yProblem is one rule broken by one element of a view. Rule is an index of A11yScan.Rules and Tests are of A11yScan.Tests. Control is the id of the
// UIControl it is about, if any, Count how many alike were found at once, and Review says that the tool wants a person to judge it.
type A11yProblem struct {
	ID       string `json:"id"`
	Rule     int    `json:"rule"`
	View     string `json:"view"`
	Role     string `json:"role,omitempty"`
	Name     string `json:"name,omitempty"`
	Selector string `json:"selector,omitempty"`
	Message  string `json:"message,omitempty"`
	Control  string `json:"control,omitempty"`
	Severity string `json:"severity,omitempty"`
	Count    int    `json:"count"`
	Review   bool   `json:"review,omitempty"`
	Tests    []int  `json:"tests"`
}

// A11yCheck counts how often one tool checked one view; Failed counts the times it could not.
type A11yCheck struct {
	View   string `json:"view"`
	Tool   string `json:"tool"`
	Checks int    `json:"checks"`
	Failed int    `json:"failed,omitempty"`
}

// A11yScan is what the accessibility tools of one run found.
type A11yScan struct {
	Tools    []A11yTool    `json:"tools"`
	Checks   []A11yCheck   `json:"checks"`
	Rules    []A11yRule    `json:"rules"`
	Problems []A11yProblem `json:"problems"`
	Tests    []UITest      `json:"tests"`
}

// UIReport is everything the tests of one run attempt left about the interface; either part is nil when no artifact had it. Sources are the artifacts
// that had something and Failed is how many tests of the run failed, each of which may have stopped before it used or checked everything.
type UIReport struct {
	Coverage *UICoverage    `json:"coverage"`
	Access   *A11yScan      `json:"accessibility"`
	Notes    []CoverageNote `json:"notes"`
	Sources  []string       `json:"sources"`
	Failed   int            `json:"failed_tests"`
}

// Empty reports whether the run left nothing about its interface.
func (r UIReport) Empty() bool { return r.Coverage == nil && r.Access == nil }

// UIViewCount is one view in a list of runs.
type UIViewCount struct {
	View string `json:"view"`
	UICount
}

// A11yRuleCount is one rule in a list of runs; Problems counts broken elements, each view apart.
type A11yRuleCount struct {
	ID       string          `json:"id"`
	Tool     string          `json:"tool"`
	Title    string          `json:"title"`
	Severity string          `json:"severity,omitempty"`
	WCAG     []WCAGCriterion `json:"wcag,omitempty"`
	HelpURL  string          `json:"help_url,omitempty"`
	Views    int             `json:"views"`
	Problems int             `json:"problems"`
}

// UIRunSummary is one run attempt in the lists. Total is nil without interface files and Problems, which counts by severity, without accessibility results.
// Partial says that a shard, an artifact or a part of one is missing, or that tests failed.
type UIRunSummary struct {
	Repo       string    `json:"repo"`
	RunID      int64     `json:"run_id"`
	RunAttempt int       `json:"run_attempt"`
	RunNumber  int       `json:"run_number,omitempty"`
	Workflow   string    `json:"workflow"`
	Branch     string    `json:"branch"`
	SHA        string    `json:"sha"`
	RefClass   string    `json:"ref_class,omitempty"`
	At         time.Time `json:"at"`
	Partial    bool      `json:"partial,omitempty"`

	Total    *UICount        `json:"total"`
	Views    []UIViewCount   `json:"views"`
	Unopened int             `json:"unopened"`
	Checked  int             `json:"checked"`
	Problems map[string]int  `json:"problems"`
	Review   int             `json:"review,omitempty"`
	Rules    []A11yRuleCount `json:"rules"`
}

// UIRecord is the report of a run attempt with its row in the lists.
type UIRecord struct {
	Ref     RunRef
	Summary UIRunSummary
	Report  UIReport
}

// UISource reads what the tests of a run left about the interface from its artifacts.
type UISource interface {
	UIReport(ctx context.Context, run Run, globs []string) (UIReport, error)
}

// UIStore keeps the reports about the interface; a second write of a run attempt replaces the first.
// UIRuns returns the newest runs of a window, and more says that older ones were left out.
type UIStore interface {
	PutUI(ctx context.Context, rec UIRecord) error
	UIRun(ctx context.Context, ref RunRef) (UIReport, bool, error)
	UIRuns(ctx context.Context, repo string, w E2EWindow) (runs []UIRunSummary, more bool, err error)
	PruneUI(ctx context.Context, before time.Time) (int, error)
}
