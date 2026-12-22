package api

import (
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func uiSum(problems map[string]int) string {
	if problems == nil {
		return ""
	}
	n := 0
	for _, v := range problems {
		n += v
	}
	return strconv.Itoa(n)
}

func uiCriteria(list []model.WCAGCriterion) string {
	var out []string
	for _, c := range list {
		out = append(out, c.Number)
	}
	return csvList(out)
}

func uiCells(total *model.UICount) (controls, used, share string) {
	if total == nil {
		return "", "", ""
	}
	return strconv.Itoa(total.Controls), strconv.Itoa(total.Used), csvKnown(total.Share())
}

var uiRunCSV = []csvColumn[model.UIRunSummary]{
	{"repo", func(r model.UIRunSummary) string { return r.Repo }},
	{"run_id", func(r model.UIRunSummary) string { return csvID(r.RunID) }},
	{"run_attempt", func(r model.UIRunSummary) string { return strconv.Itoa(r.RunAttempt) }},
	{"run_number", func(r model.UIRunSummary) string { return csvNumber(r.RunNumber) }},
	{"workflow", func(r model.UIRunSummary) string { return r.Workflow }},
	{"branch", func(r model.UIRunSummary) string { return r.Branch }},
	{"sha", func(r model.UIRunSummary) string { return r.SHA }},
	{"ref_class", func(r model.UIRunSummary) string { return r.RefClass }},
	{"at", func(r model.UIRunSummary) string { return csvTime(r.At) }},
	{"partial", func(r model.UIRunSummary) string { return strconv.FormatBool(r.Partial) }},
	{"controls", func(r model.UIRunSummary) string { controls, _, _ := uiCells(r.Total); return controls }},
	{"used", func(r model.UIRunSummary) string { _, used, _ := uiCells(r.Total); return used }},
	{"share", func(r model.UIRunSummary) string { _, _, share := uiCells(r.Total); return share }},
	{"unopened_views", func(r model.UIRunSummary) string {
		if r.Total == nil {
			return ""
		}
		return strconv.Itoa(r.Unopened)
	}},
	{"checked_views", func(r model.UIRunSummary) string {
		if r.Problems == nil {
			return ""
		}
		return strconv.Itoa(r.Checked)
	}},
	{"problems", func(r model.UIRunSummary) string { return uiSum(r.Problems) }},
	{"critical", func(r model.UIRunSummary) string { return uiSeverity(r.Problems, model.A11yCritical) }},
	{"serious", func(r model.UIRunSummary) string { return uiSeverity(r.Problems, model.A11ySerious) }},
}

func uiSeverity(problems map[string]int, severity string) string {
	if problems == nil {
		return ""
	}
	return strconv.Itoa(problems[severity])
}

var uiViewCSV = []csvColumn[model.UIViewStat]{
	{"repo", func(v model.UIViewStat) string { return v.Repo }},
	{"workflow", func(v model.UIViewStat) string { return v.Workflow }},
	{"run_id", func(v model.UIViewStat) string { return csvID(v.RunID) }},
	{"run_attempt", func(v model.UIViewStat) string { return strconv.Itoa(v.RunAttempt) }},
	{"view", func(v model.UIViewStat) string { return v.View }},
	{"controls", func(v model.UIViewStat) string { return strconv.Itoa(v.Controls) }},
	{"used", func(v model.UIViewStat) string { return strconv.Itoa(v.Used) }},
	{"share", func(v model.UIViewStat) string { return csvKnown(v.Share()) }},
}

var uiRuleCSV = []csvColumn[model.A11yRuleStat]{
	{"repo", func(r model.A11yRuleStat) string { return r.Repo }},
	{"workflow", func(r model.A11yRuleStat) string { return r.Workflow }},
	{"rule", func(r model.A11yRuleStat) string { return r.ID }},
	{"tool", func(r model.A11yRuleStat) string { return r.Tool }},
	{"title", func(r model.A11yRuleStat) string { return r.Title }},
	{"severity", func(r model.A11yRuleStat) string { return r.Severity }},
	{"wcag", func(r model.A11yRuleStat) string { return uiCriteria(r.WCAG) }},
	{"runs", func(r model.A11yRuleStat) string { return strconv.Itoa(r.Runs) }},
	{"checked_runs", func(r model.A11yRuleStat) string { return strconv.Itoa(r.Checked) }},
	{"problems_now", func(r model.A11yRuleStat) string { return strconv.Itoa(r.Problems) }},
	{"views_now", func(r model.A11yRuleStat) string { return strconv.Itoa(r.Views) }},
	{"last_run_id", func(r model.A11yRuleStat) string { return csvID(r.RunID) }},
	{"last_run_attempt", func(r model.A11yRuleStat) string { return strconv.Itoa(r.RunAttempt) }},
	{"help_url", func(r model.A11yRuleStat) string { return r.HelpURL }},
}

func uiControlCSV(run model.RunRef) []csvColumn[model.UIControlRow] {
	return append([]csvColumn[model.UIControlRow]{
		csvSame[model.UIControlRow]("repo", run.Repo), csvSame[model.UIControlRow]("run_id", csvID(run.ID)), csvSame[model.UIControlRow]("run_attempt", strconv.Itoa(run.Attempt)),
	}, uiControlColumns...)
}

var uiControlColumns = []csvColumn[model.UIControlRow]{
	{"view", func(c model.UIControlRow) string { return c.View }},
	{"shared_by_views", func(c model.UIControlRow) string { return csvNumber(c.Views) }},
	{"control", func(c model.UIControlRow) string { return c.ID }},
	{"role", func(c model.UIControlRow) string { return c.Role }},
	{"name", func(c model.UIControlRow) string { return c.Name }},
	{"to", func(c model.UIControlRow) string { return c.To }},
	{"test_id", func(c model.UIControlRow) string { return c.TestID }},
	{"selector", func(c model.UIControlRow) string { return c.Selector }},
	{"in", func(c model.UIControlRow) string { return c.In }},
	{"count", func(c model.UIControlRow) string { return strconv.Itoa(c.Count) }},
	{"disabled", func(c model.UIControlRow) string { return strconv.FormatBool(c.Off) }},
	{"tests", func(c model.UIControlRow) string { return strconv.Itoa(c.Tests) }},
	{"state", func(c model.UIControlRow) string { return c.State }},
	{"lost_its_test", func(c model.UIControlRow) string { return strconv.FormatBool(c.Lost) }},
}

type uiProblemPlace struct {
	row   model.A11yProblemRow
	place model.A11yPlace
	state string
}

func uiProblemPlaces(run model.A11yRun) []uiProblemPlace {
	var out []uiProblemPlace
	for _, p := range run.Problems {
		for _, at := range p.Places {
			out = append(out, uiProblemPlace{p, at, at.State})
		}
	}
	for _, p := range run.Fixed {
		for _, at := range p.Places {
			out = append(out, uiProblemPlace{p, at, "fixed"})
		}
	}
	return out
}

func uiProblemCSV(run model.RunRef, rules []model.A11yRuleCount) []csvColumn[uiProblemPlace] {
	rule := func(p uiProblemPlace) model.A11yRuleCount {
		i := slices.IndexFunc(rules, func(r model.A11yRuleCount) bool { return r.ID == p.row.Rule && r.Tool == p.row.Tool })
		if i < 0 {
			return model.A11yRuleCount{}
		}
		return rules[i]
	}
	return []csvColumn[uiProblemPlace]{
		csvSame[uiProblemPlace]("repo", run.Repo), csvSame[uiProblemPlace]("run_id", csvID(run.ID)), csvSame[uiProblemPlace]("run_attempt", strconv.Itoa(run.Attempt)),
		{"rule", func(p uiProblemPlace) string { return p.row.Rule }},
		{"tool", func(p uiProblemPlace) string { return p.row.Tool }},
		{"title", func(p uiProblemPlace) string { return rule(p).Title }},
		{"severity", func(p uiProblemPlace) string { return p.row.Severity }},
		{"wcag", func(p uiProblemPlace) string { return uiCriteria(rule(p).WCAG) }},
		{"problem", func(p uiProblemPlace) string { return p.row.ID }},
		{"view", func(p uiProblemPlace) string { return p.place.View }},
		{"role", func(p uiProblemPlace) string { return p.row.Role }},
		{"name", func(p uiProblemPlace) string { return p.row.Name }},
		{"selector", func(p uiProblemPlace) string { return p.row.Selector }},
		{"count", func(p uiProblemPlace) string { return strconv.Itoa(p.row.Count) }},
		{"to_review", func(p uiProblemPlace) string { return strconv.FormatBool(p.row.Review) }},
		{"state", func(p uiProblemPlace) string { return p.state }},
		{"message", func(p uiProblemPlace) string { return strings.TrimSpace(p.row.Message) }},
		{"help_url", func(p uiProblemPlace) string { return rule(p).HelpURL }},
	}
}
