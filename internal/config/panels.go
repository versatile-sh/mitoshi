package config

import (
	"regexp"
	"slices"
)

// Panel is one tile of the dashboard layout, Span twelfths of its row wide, or with Stack rows of tiles in the place of one.
// Height is what its row takes of the dashboard, or of the stack it stands in, in percent. Hidden is only for readers, see For.
type Panel struct {
	ID     string  `json:"id,omitempty"`
	Type   string  `json:"type,omitempty"`
	Repo   string  `json:"repo,omitempty"`
	Span   int     `json:"span"`
	Height int     `json:"height,omitempty"`
	Stack  []Panel `json:"stack,omitempty"`
	Hidden bool    `json:"hidden,omitempty"`
}

// Dashboard is the panel layout the UI renders on the overview.
type Dashboard struct {
	Panels []Panel `json:"panels"`
}

// For returns the layout for somebody who may read only the readable repositories.
// A panel about another one is Hidden there and does not name it.
func (d Dashboard) For(readable func(repo string) bool) Dashboard {
	return Dashboard{Panels: panelsFor(d.Panels, readable)}
}

func panelsFor(panels []Panel, readable func(repo string) bool) []Panel {
	seen := slices.Clone(panels)
	for i, p := range seen {
		seen[i].Stack = panelsFor(p.Stack, readable)
		if p.Repo != "" && !readable(p.Repo) {
			seen[i].Repo, seen[i].Hidden = "", true
		}
	}
	return seen
}

// PanelTypes are the panel types the UI knows: the six names of the first version, then every panel of the gallery.
var PanelTypes = []string{
	"runs", "trend", "repos", "prs", "findings", "stat",
	"failure-rate", "run-count", "branch-health", "time-to-green", "failed-today", "success-week", "trends-runs",
	"trends-success", "runs-trend", "failure-trend", "trends-results", "trends-success-rate", "attention",
	"by-workflow", "recent-runs", "failures-count", "failures-red", "failures-flaky", "failures-over-time",
	"failures-most", "failures-causes", "duration", "trends-p50", "trends-p95", "duration-trend",
	"trends-duration", "duration-spread", "slow-repos", "slowest", "trends-changes", "trends-compared", "wait",
	"in-flight", "wait-trend", "busy-hours", "queue-hours", "queue-load", "queue-labels", "queue-repos", "cost",
	"cost-month", "cost-total", "cost-per-pull", "cost-lost", "cost-days", "cost-forecast", "cost-budgets",
	"cost-repositories", "cost-workflows", "cost-runners", "cost-why-lost", "cost-jobs", "delivery-frequency",
	"delivery-lead", "delivery-failure", "delivery-restore", "delivery-deploys", "delivery-lead-time",
	"delivery-repositories", "delivery-list", "results-runs", "results-tests", "results-time", "results-rates",
	"results-size", "interface-trend", "flaky", "flaky-quarantined", "profile-slowest", "profile-variable",
	"profile-regressions", "profile-failing", "profile-packages", "results-failing", "results-flaky",
	"results-slowest", "results-suites", "results-errors", "interface-newest", "interface-views",
	"interface-rules", "insights-time", "insights-money", "insights-count", "insights-repos",
	"insights-by-detector", "insights-by-repository", "tuning-time", "insights", "tuning-next", "tuning-waste",
	"tuning-runners", "tuning-usage", "pr-count", "repo-health", "open-prs",
}

const (
	maxPanels      = 50
	maxPanelSplits = 6
	panelColumns   = 12
)

var (
	panelID    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	addedPanel = regexp.MustCompile(`^[a-z][a-z0-9-]{0,40}:[a-z0-9][a-z0-9_-]{0,63}$`)
	repoName   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
)

func (d *decoder) dashboard(p pair, c *Config) {
	f := d.fields(p.val, "dashboard", "panels")
	pp, ok := f["panels"]
	if !ok {
		return
	}
	seen := map[string]bool{}
	panels := d.panels(pp, "dashboard.panels", seen)
	switch {
	case len(seen) > maxPanels:
		d.fail(pp.line, "dashboard.panels holds %d panels, the limit is %d", len(seen), maxPanels)
	case panelSplits(panels) > maxPanelSplits:
		d.fail(pp.line, "dashboard.panels goes too deep: at most %d rows and stacks stand inside each other", maxPanelSplits)
	default:
		c.Dashboard.Panels = panels
	}
}

func (d *decoder) panels(p pair, ctx string, seen map[string]bool) []Panel {
	items, ok := d.list(p, ctx)
	if !ok {
		return nil
	}
	var panels []Panel
	for _, it := range items {
		if panel, ok := d.panel(it, seen); ok {
			panels = append(panels, panel)
		}
	}
	return panels
}

func (d *decoder) panel(it *node, seen map[string]bool) (Panel, bool) {
	f := d.fields(it, "a panel", "id", "type", "repo", "span", "height", "stack")
	before := len(d.errs)
	panel := Panel{Span: panelColumns}
	d.panelText(f, "id", &panel.ID)
	d.panelText(f, "type", &panel.Type)
	d.panelText(f, "repo", &panel.Repo)
	d.panelNumber(f, "span", &panel.Span)
	d.panelNumber(f, "height", &panel.Height)
	name := "panel " + panel.ID
	stack, stacked := f["stack"]
	if panel.ID == "" {
		name = "a panel"
	}
	if stacked {
		name = "a stack"
		panel.Stack = d.panels(stack, name, seen)
	}
	if len(d.errs) > before {
		return panel, false
	}
	_, tall := f["height"]
	switch {
	case stacked && (panel.ID != "" || panel.Type != "" || panel.Repo != ""):
		d.fail(it.line, "a stack takes the place of a panel, so it has no id, type or repo of its own")
	case stacked && len(panel.Stack) == 0:
		d.fail(it.line, "a stack needs at least one panel")
	case !stacked:
		d.isPanel(it.line, name, panel, seen)
	}
	if panel.Span < 1 || panel.Span > panelColumns {
		d.fail(it.line, "%s: span must be between 1 and %d, got %d", name, panelColumns, panel.Span)
	}
	if tall && (panel.Height < 1 || panel.Height > 100) {
		d.fail(it.line, "%s: height must be between 1 and 100, got %d", name, panel.Height)
	}
	if len(d.errs) > before {
		return panel, false
	}
	if !stacked {
		seen[panel.ID] = true
	}
	return panel, true
}

func (d *decoder) panelText(f map[string]pair, key string, into *string) {
	if p, ok := f[key]; ok {
		*into, _ = d.text(p, "panel "+key)
	}
}

func (d *decoder) panelNumber(f map[string]pair, key string, into *int) {
	if p, ok := f[key]; ok {
		*into, _ = d.integer(p, "panel "+key)
	}
}

func (d *decoder) isPanel(line int, name string, p Panel, seen map[string]bool) {
	switch {
	case p.ID == "":
		d.fail(line, "a panel needs an id, a short name of its own")
	case !panelID.MatchString(p.ID):
		d.fail(line, "panel id %q must be lower-case letters, digits, dashes or underscores, at most 40, and begin with a letter or a digit", p.ID)
	case seen[p.ID]:
		d.fail(line, "panel id %q is used twice", p.ID)
	}
	if !slices.Contains(PanelTypes, p.Type) && !addedPanel.MatchString(p.Type) {
		d.fail(line, "%s: type %q is no panel of the gallery%s", name, p.Type, orNear(p.Type, PanelTypes, "docs/CONFIG.md"))
	}
	if p.Repo != "" && !repoName.MatchString(p.Repo) {
		d.fail(line, "%s: repo must look like owner/name, got %q", name, p.Repo)
	}
}

func panelSplits(panels []Panel) int {
	rows := panelRows(panels)
	deepest := 0
	for _, row := range rows {
		here := 0
		for _, p := range row {
			here = max(here, panelSplits(p.Stack))
		}
		if len(row) > 1 {
			here++
		}
		deepest = max(deepest, here)
	}
	if len(rows) > 1 {
		deepest++
	}
	return deepest
}

func panelRows(panels []Panel) [][]Panel {
	var rows [][]Panel
	used := panelColumns
	for _, p := range panels {
		if used+p.Span > panelColumns {
			rows = append(rows, nil)
			used = 0
		}
		used += p.Span
		rows[len(rows)-1] = append(rows[len(rows)-1], p)
	}
	return rows
}
