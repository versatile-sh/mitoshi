package uicover

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/a11y"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type workflowRuns struct {
	repo, workflow string
	runs           []model.UIRunSummary
}

func byWorkflow(runs []model.UIRunSummary) []workflowRuns {
	var out []workflowRuns
	for _, r := range runs {
		i := slices.IndexFunc(out, func(w workflowRuns) bool {
			return strings.EqualFold(w.repo, r.Repo) && strings.EqualFold(w.workflow, r.Workflow)
		})
		if i < 0 {
			i = len(out)
			out = append(out, workflowRuns{repo: r.Repo, workflow: r.Workflow})
		}
		out[i].runs = append(out[i].runs, r)
	}
	for _, w := range out {
		slices.SortStableFunc(w.runs, func(a, b model.UIRunSummary) int {
			return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.RunID, a.RunID), cmp.Compare(b.RunAttempt, a.RunAttempt))
		})
	}
	slices.SortFunc(out, func(a, b workflowRuns) int {
		return cmp.Or(cmp.Compare(a.repo, b.repo), cmp.Compare(a.workflow, b.workflow))
	})
	return out
}

func whole(runs []model.UIRunSummary) []model.UIRunSummary {
	var out []model.UIRunSummary
	for _, r := range runs {
		if !r.Partial {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return runs
	}
	return out
}

func (w workflowRuns) trend() []model.UITrendPoint {
	var out []model.UITrendPoint
	day := func(r model.UIRunSummary) string { return r.At.UTC().Format(time.DateOnly) }
	for i := 0; i < len(w.runs); {
		next := i + 1
		for next < len(w.runs) && day(w.runs[next]) == day(w.runs[i]) {
			next++
		}
		r := whole(w.runs[i:next])[0]
		p := model.UITrendPoint{Day: day(r), Repo: w.repo, Workflow: w.workflow, RunID: r.RunID, RunAttempt: r.RunAttempt, Partial: r.Partial}
		if r.Total != nil {
			p.Share = r.Total.Share()
		}
		if r.Problems != nil {
			p.Problems = new(sum(r.Problems))
		}
		out = append(out, p)
		i = next
	}
	return out
}

func (w workflowRuns) rules() []model.A11yRuleStat {
	type key struct{ tool, id string }
	at, checked := map[key]int{}, 0
	var out []model.A11yRuleStat
	first := true
	for _, r := range w.runs {
		if r.Problems == nil {
			continue
		}
		checked++
		for _, c := range r.Rules {
			if c.Problems == 0 {
				continue
			}
			i, seen := at[key{c.Tool, c.ID}]
			if !seen {
				i = len(out)
				at[key{c.Tool, c.ID}] = i
				now := c
				if !first {
					now.Problems, now.Views = 0, 0
				}
				out = append(out, model.A11yRuleStat{Repo: w.repo, Workflow: w.workflow, RunID: r.RunID, RunAttempt: r.RunAttempt, RunNumber: r.RunNumber, At: r.At, A11yRuleCount: now})
			}
			out[i].Runs++
		}
		first = false
	}
	for i := range out {
		out[i].Checked = checked
	}
	return out
}

// Fleet puts runs together: the newest state of each workflow, its days, the views that are used least and the rules that come back most.
func Fleet(runs []model.UIRunSummary) model.UIFleet {
	out := model.UIFleet{Repos: []model.UIFleetRepo{}, Trend: []model.UITrendPoint{}, Views: []model.UIViewStat{}, Rules: []model.A11yRuleStat{}}
	for _, r := range runs {
		if out.Coverage.Runs++; r.Partial {
			out.Coverage.Partial++
		}
	}
	for _, w := range byWorkflow(runs) {
		best := whole(w.runs)
		latest := best[0]
		row := model.UIFleetRepo{Repo: w.repo, Workflow: w.workflow, Runs: len(w.runs), Latest: &latest}
		for _, r := range best[1:] {
			if r.Total != nil {
				row.First = r.Total
			}
		}
		for _, v := range latest.Views {
			if v.Controls > 0 {
				out.Views = append(out.Views, model.UIViewStat{
					Repo: w.repo, Workflow: w.workflow, RunID: latest.RunID, RunAttempt: latest.RunAttempt, RunNumber: latest.RunNumber, At: latest.At, UIViewCount: v,
				})
			}
		}
		latest.Views, latest.Rules = []model.UIViewCount{}, []model.A11yRuleCount{}
		out.Repos = append(out.Repos, row)
		out.Trend = append(out.Trend, w.trend()...)
		out.Rules = append(out.Rules, w.rules()...)
	}
	return sorted(out)
}

// Together joins the fleets of several repositories; note says how they were read.
func Together(parts []model.UIFleet, note model.UIFleetNote) model.UIFleet {
	out := model.UIFleet{Repos: []model.UIFleetRepo{}, Trend: []model.UITrendPoint{}, Views: []model.UIViewStat{}, Rules: []model.A11yRuleStat{}, Coverage: note}
	for _, p := range parts {
		out.Repos, out.Trend = append(out.Repos, p.Repos...), append(out.Trend, p.Trend...)
		out.Views, out.Rules = append(out.Views, p.Views...), append(out.Rules, p.Rules...)
		out.Coverage.Runs += p.Coverage.Runs
		out.Coverage.Partial += p.Coverage.Partial
		out.Coverage.Truncated = out.Coverage.Truncated || p.Coverage.Truncated
	}
	out.Coverage.Views, out.Coverage.Rules = len(out.Views), len(out.Rules)
	for _, v := range out.Views {
		if v.Used == 0 {
			out.Coverage.Untouched++
		}
	}
	return sorted(out)
}

func sorted(out model.UIFleet) model.UIFleet {
	slices.SortStableFunc(out.Repos, func(a, b model.UIFleetRepo) int {
		return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Workflow, b.Workflow))
	})
	slices.SortStableFunc(out.Trend, func(a, b model.UITrendPoint) int { return cmp.Compare(a.Day, b.Day) })
	slices.SortStableFunc(out.Views, func(a, b model.UIViewStat) int {
		return cmp.Or(cmp.Compare(*a.Share(), *b.Share()), cmp.Compare(b.Controls, a.Controls), cmp.Compare(a.View, b.View))
	})
	slices.SortStableFunc(out.Rules, func(a, b model.A11yRuleStat) int {
		return cmp.Or(cmp.Compare(b.Runs, a.Runs), cmp.Compare(b.Problems, a.Problems), cmp.Compare(a11y.Rank(a.Severity), a11y.Rank(b.Severity)), cmp.Compare(a.ID, b.ID))
	})
	return out
}
