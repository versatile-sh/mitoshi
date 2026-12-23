package model

import "time"

// What a control or a problem is against the base: UIUnknown means that the base cannot tell.
const (
	UINew     = "new"
	UIKnown   = "known"
	UIUnknown = "unknown"
)

// The reasons that make the interface report of a run incomplete, besides those of its coverage notes: it is not over, or tests failed and may have stopped early.
const (
	UIGapRunning = "still_running"
	UIGapFailed  = "failed_tests"
)

// UIBase is the run that a report about the interface is compared with; Total and Problems are nil when it has no such files.
type UIBase struct {
	RunID      int64     `json:"run_id"`
	RunAttempt int       `json:"run_attempt"`
	RunNumber  int       `json:"run_number,omitempty"`
	SHA        string    `json:"sha"`
	At         time.Time `json:"at"`
	Partial    bool      `json:"partial,omitempty"`
	Total      *UICount  `json:"total,omitempty"`
	Problems   *int      `json:"problems,omitempty"`
}

// UIControlRow is one control in a list. View is empty for a control that several views share, which On names the first of; Tests is how many tests used it,
// State is new or known, and Lost says that a test used it in the base and none does here.
type UIControlRow struct {
	ID       string `json:"id"`
	View     string `json:"view,omitempty"`
	Views    int    `json:"views,omitempty"`
	On       string `json:"on,omitempty"`
	Role     string `json:"role"`
	Name     string `json:"name,omitempty"`
	To       string `json:"to,omitempty"`
	TestID   string `json:"test_id,omitempty"`
	Selector string `json:"selector,omitempty"`
	In       string `json:"in,omitempty"`
	Count    int    `json:"count"`
	Off      bool   `json:"off,omitempty"`
	Tests    int    `json:"tests"`
	State    string `json:"state,omitempty"`
	Lost     bool   `json:"lost,omitempty"`
}

// UIViewRow is one view in the list of a run; New counts its controls that the base lacks, Untested those of them that no test used.
type UIViewRow struct {
	View string `json:"view"`
	UICount
	Tests    int    `json:"tests"`
	State    string `json:"state,omitempty"`
	New      *int   `json:"new"`
	Untested *int   `json:"untested"`
	Problems *int   `json:"problems"`
}

// UIChange counts what a run changed: New controls, those of them without a test, and controls that lost their last test.
type UIChange struct {
	New      int `json:"new"`
	Untested int `json:"untested"`
	Lost     int `json:"lost"`
}

// UIRunCoverage is the answer of GET /api/run/interface. Total is nil when the run has no interface files. Base is nil when there is nothing to compare
// with, which NoBase explains, and then Change is nil too. Listed controls are the first MaxUIRows of Total and Gaps names what may hide some.
type UIRunCoverage struct {
	Repo       string         `json:"repo"`
	RunID      int64          `json:"run_id"`
	RunAttempt int            `json:"run_attempt"`
	Tools      []string       `json:"tools"`
	Tests      int            `json:"tests"`
	Total      *UICount       `json:"total"`
	Shared     UICount        `json:"shared"`
	Views      []UIViewRow    `json:"views"`
	Controls   []UIControlRow `json:"controls"`
	Unopened   []UIUnopened   `json:"unopened"`
	Shards     *E2EShards     `json:"shards"`
	Base       *UIBase        `json:"base"`
	NoBase     string         `json:"no_base,omitempty"`
	Change     *UIChange      `json:"change"`
	Gaps       []string       `json:"gaps"`
	Notes      []CoverageNote `json:"notes"`
	Sources    []string       `json:"sources"`
}

// MaxUIRows is how many controls or problems an answer lists; the CSV has every one.
const MaxUIRows = 2000

// UIMapControl is one control of a view with its place on every screen, the tests that used it as indexes of UIViewMap.Tests, and its problems as
// indexes of UIViewMap.Problems. Shared says that it stands on several views.
type UIMapControl struct {
	UIControlRow
	Shared   bool      `json:"shared,omitempty"`
	Places   []UIPlace `json:"places"`
	UsedBy   []int     `json:"used_by"`
	Problems []int     `json:"problems"`
}

// UIMapScreen is one size of the window that the view was seen at, with the size of the whole page.
type UIMapScreen struct {
	Screen   int    `json:"screen"`
	Viewport UISize `json:"viewport"`
	Page     UISize `json:"page"`
}

// UIViewMap is the answer of GET /api/run/interface/view: the controls of one view with their places; Opened are the tests that saw the view.
type UIViewMap struct {
	View     string           `json:"view"`
	Row      UIViewRow        `json:"row"`
	Screens  []UIMapScreen    `json:"screens"`
	Controls []UIMapControl   `json:"controls"`
	Tests    []UITest         `json:"tests"`
	Opened   []int            `json:"opened"`
	Problems []A11yProblemRow `json:"problems"`
	Checked  bool             `json:"checked"`
}

// A11yPlace is one view that a problem is on. Control is the id of the control it is about, and State is new, known or unknown against the base.
type A11yPlace struct {
	View    string `json:"view"`
	Control string `json:"control,omitempty"`
	State   string `json:"state,omitempty"`
}

// A11yProblemRow is one problem in a list, with its rule spelled out: a rule about an element, however many views have that element. It is new when it is
// new on one of them. Tests is how many tests met it.
type A11yProblemRow struct {
	ID       string      `json:"id"`
	Rule     string      `json:"rule"`
	Tool     string      `json:"tool"`
	Severity string      `json:"severity,omitempty"`
	Role     string      `json:"role,omitempty"`
	Name     string      `json:"name,omitempty"`
	Selector string      `json:"selector,omitempty"`
	Message  string      `json:"message,omitempty"`
	Count    int         `json:"count"`
	Review   bool        `json:"review,omitempty"`
	Tests    int         `json:"tests"`
	State    string      `json:"state,omitempty"`
	Places   []A11yPlace `json:"places"`
}

// A11yChange counts what a run changed; problems that a person has to judge are in none of the numbers.
type A11yChange struct {
	New     int `json:"new"`
	Known   int `json:"known"`
	Unknown int `json:"unknown"`
	Fixed   int `json:"fixed"`
}

// A11yRun is the answer of GET /api/run/a11y, with Base, Change and Gaps as in UIRunCoverage. Total counts problems by severity, each once, and is nil
// without results; Review counts those for a person to judge, Fixed are of the base, and without CanReadDetail no problem has its message.
type A11yRun struct {
	Repo       string           `json:"repo"`
	RunID      int64            `json:"run_id"`
	RunAttempt int              `json:"run_attempt"`
	Tools      []A11yTool       `json:"tools"`
	BaseTools  []A11yTool       `json:"base_tools"`
	Total      map[string]int   `json:"total"`
	Review     int              `json:"review"`
	Checks     []A11yCheck      `json:"checks"`
	Rules      []A11yRuleCount  `json:"rules"`
	Problems   []A11yProblemRow `json:"problems"`
	Fixed      []A11yProblemRow `json:"fixed"`
	Base       *UIBase          `json:"base"`
	NoBase     string           `json:"no_base,omitempty"`
	Change     *A11yChange      `json:"change"`
	Gaps       []string         `json:"gaps"`
	Notes      []CoverageNote   `json:"notes"`
	Sources    []string         `json:"sources"`

	CanReadDetail bool `json:"can_read_detail"`
}

// UIPullRun is what one run of a pull request changed on the interface; a part is nil when the run left no such files.
type UIPullRun struct {
	RunID      int64       `json:"run_id"`
	RunAttempt int         `json:"run_attempt"`
	Workflow   string      `json:"workflow"`
	Total      *UICount    `json:"total"`
	Base       *UIBase     `json:"base"`
	NoBase     string      `json:"no_base,omitempty"`
	Change     *UIChange   `json:"change"`
	Problems   *int        `json:"problems"`
	Access     *A11yChange `json:"accessibility"`
	Gaps       []string    `json:"gaps"`
}

// UIPull is the answer of GET /api/pr/interface; Reading counts runs whose files are still being read.
type UIPull struct {
	Repo    string      `json:"repo"`
	Number  int         `json:"number"`
	SHA     string      `json:"sha"`
	Runs    []UIPullRun `json:"runs"`
	Reading int         `json:"reading"`
}

// UIFleetRepo is one workflow of a repository over the window: its newest run and its first one. Partial runs are used only when there is no other.
type UIFleetRepo struct {
	Repo     string        `json:"repo"`
	Workflow string        `json:"workflow"`
	Runs     int           `json:"runs"`
	Latest   *UIRunSummary `json:"latest"`
	First    *UICount      `json:"first"`
}

// UITrendPoint is the last run of one day of a workflow; Share is nil without interface files, Problems without accessibility results.
type UITrendPoint struct {
	Day        string   `json:"day"`
	Repo       string   `json:"repo"`
	Workflow   string   `json:"workflow"`
	RunID      int64    `json:"run_id"`
	RunAttempt int      `json:"run_attempt"`
	Share      *float64 `json:"share"`
	Problems   *int     `json:"problems"`
	Partial    bool     `json:"partial,omitempty"`
}

// UIViewStat is a view of the newest run of a workflow.
type UIViewStat struct {
	Repo       string    `json:"repo"`
	Workflow   string    `json:"workflow"`
	RunID      int64     `json:"run_id"`
	RunAttempt int       `json:"run_attempt"`
	RunNumber  int       `json:"run_number"`
	At         time.Time `json:"at"`
	UIViewCount
}

// A11yRuleStat is a rule over the runs of a workflow in the window: in how many of the Checked runs it found something. The counts of the rule are those
// of the newest run, 0 when it found nothing there.
type A11yRuleStat struct {
	Repo       string    `json:"repo"`
	Workflow   string    `json:"workflow"`
	RunID      int64     `json:"run_id"`
	RunAttempt int       `json:"run_attempt"`
	RunNumber  int       `json:"run_number"`
	At         time.Time `json:"at"`
	Runs       int       `json:"runs"`
	Checked    int       `json:"checked"`
	A11yRuleCount
}

// UIFleet is the answer of GET /api/interface, about the runs on the default branches unless another kind of branch was asked for.
type UIFleet struct {
	Repos    []UIFleetRepo  `json:"repos"`
	Trend    []UITrendPoint `json:"trend"`
	Views    []UIViewStat   `json:"views"`
	Rules    []A11yRuleStat `json:"rules"`
	Coverage UIFleetNote    `json:"coverage"`
}

// UIFleetNote says what a fleet answer was computed over: Partial counts runs that may lack something, and Truncated means that older runs of the
// window were left out. Views, Untouched (those without a used control) and Rules count the whole lists, of which the answer has the first rows.
type UIFleetNote struct {
	Repos         int  `json:"repos"`
	Runs          int  `json:"runs"`
	Partial       int  `json:"runs_partial"`
	Truncated     bool `json:"truncated"`
	RunsPerRepo   int  `json:"runs_per_repo"`
	StoredHistory bool `json:"stored_history"`
	Views         int  `json:"views"`
	Untouched     int  `json:"views_untouched"`
	Rules         int  `json:"rules"`
}
