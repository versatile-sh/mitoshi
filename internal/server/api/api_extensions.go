package api

import (
	"context"
	"iter"
	"net/http"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const (
	maxPanelRows  = 200_000
	maxZoneMinute = 14 * 60
)

type panelView struct {
	ID        string   `json:"id"`
	Extension string   `json:"extension"`
	Title     string   `json:"title"`
	On        []string `json:"on"`
	Chart     string   `json:"chart"`
	From      string   `json:"from"`
	Measure   string   `json:"measure"`
	By        []string `json:"by"`
	SinceS    int      `json:"since_s"`
}

// ExtensionsPiece is what an answer that names the panels and links of the extensions is made from, for the readers who are told when it changed.
const ExtensionsPiece = "extensions"

type extensionsView struct {
	Panels []panelView      `json:"panels"`
	Links  []extension.Link `json:"links"`
}

type panelAnswer struct {
	extension.Answer
	Coverage model.StatsCoverage `json:"coverage"`
}

func (s *Handlers) extensions() *extension.Set {
	if s.opt.Extensions == nil {
		return &extension.Set{}
	}
	return s.opt.Extensions()
}

func (s *Handlers) extensionsView() *extensionsView {
	set := s.extensions()
	if len(set.Panels)+len(set.Links) == 0 {
		return nil
	}
	v := &extensionsView{Panels: make([]panelView, 0, len(set.Panels)), Links: append([]extension.Link{}, set.Links...)}
	for _, p := range set.Panels {
		v.Panels = append(v.Panels, panelView{
			ID: p.Name(), Extension: p.Extension, Title: p.Title, On: p.On, Chart: p.Chart, From: p.From, Measure: p.Measure,
			By: append([]string{}, p.By...), SinceS: int(p.Since.Seconds()),
		})
	}
	return v
}

// Panel serves what a panel of an extension draws, over the runs that the caller may read: of every repository, of one, or one run.
func (s *Handlers) Panel(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	q := r.URL.Query()
	on := extension.OnHome
	switch {
	case q.Get("id") != "":
		on = extension.OnRun
	case q.Get("repo") != "":
		on = extension.OnRepository
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	zone, ok := httpx.IntParam(r, "zone_min", 0, -maxZoneMinute, maxZoneMinute)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "invalid zone_min")
		return
	}
	p, ok := s.extensions().Panel(q.Get("panel"), on)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusNotFound, "no extension adds this panel to this page")
		return
	}
	actions := []rbac.Action{rbac.ActionReadRuns}
	if p.From == extension.FromFindings {
		actions = append(actions, rbac.ActionReadAnalysis)
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	var rows iter.Seq[extension.Row]
	var out panelAnswer
	now := s.now()
	if on == extension.OnRun {
		v, ok := s.view(w, r, actions...)
		if !ok {
			return
		}
		rows, out.Coverage = s.rowsOfRun(ctx, p.From, v)
	} else {
		repos, ok := s.listedRepos(w, r, org, actions...)
		if !ok {
			return
		}
		since, until := p.Window(now)
		rows, out.Coverage = s.panelRows(ctx, p.From, repos, since, until)
	}
	n := 0
	out.Answer = p.Answer(func(yield func(extension.Row) bool) {
		for row := range rows {
			if n++; n > maxPanelRows {
				out.Coverage.Truncated = true
				return
			}
			if !yield(row) {
				return
			}
		}
	}, now, time.Duration(zone)*time.Minute)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func eachOf[V any](of []V, rows func(V) iter.Seq[extension.Row]) iter.Seq[extension.Row] {
	return func(yield func(extension.Row) bool) {
		for _, v := range of {
			for row := range rows(v) {
				if !yield(row) {
					return
				}
			}
		}
	}
}

func (s *Handlers) rowsOfRun(ctx context.Context, from string, v model.RunView) (iter.Seq[extension.Row], model.StatsCoverage) {
	c := model.StatsCoverage{RunsConsidered: 1, RunsAnalysed: 1}
	switch from {
	case extension.FromFindings:
		return s.findingRows(v), c
	case extension.FromTests:
		got := runTests{Run: v.Run}
		if src, ok := s.testSource(v.Run.Repo); ok && v.Run.Status == model.StatusCompleted {
			t, err := s.runTestsOf(ctx, src, scanRef{repo: v.Run.Repo, rs: model.RunSummary{RunRef: v.Run.RunRef}}, s.actions().TestArtifactGlobs())
			if err != nil {
				c.RunsAnalysed, c.RunsFailed = 0, 1
			}
			got.Tests = t
		}
		return s.testRows(got), c
	}
	return s.jobRows(s.prices())(v), c
}

func (s *Handlers) panelRows(ctx context.Context, from string, repos []string, since, until time.Time) (iter.Seq[extension.Row], model.StatsCoverage) {
	switch from {
	case extension.FromRuns:
		var refs []scanRef
		for _, repo := range repos {
			for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
				if rs.Status == model.StatusCompleted {
					refs = append(refs, scanRef{repo: repo, rs: rs})
				}
			}
		}
		return func(yield func(extension.Row) bool) {
			for _, ref := range refs {
				if !yield(s.runRow(ref)) {
					return
				}
			}
		}, model.StatsCoverage{RunsConsidered: len(refs), RunsAnalysed: len(refs)}
	case extension.FromFindings:
		views, c, _ := s.analysedRuns(ctx, repos, since, until)
		return eachOf(views, s.findingRows), model.StatsCoverage{
			RunsConsidered: c.RunsConsidered, RunsAnalysed: c.RunsAnalysed, RunsFailed: c.RunsFailed, Truncated: c.Truncated || c.RunsUnread > 0, Pending: c.Pending,
		}
	}
	refs, truncated := s.statsTargets(repos, since, until, "", "")
	if from == extension.FromTests {
		if len(refs) > testsRunsTotal {
			refs, truncated = refs[:testsRunsTotal], true
		}
		runs, failed, pending := s.scanTestsLoaded(ctx, refs)
		return eachOf(runs, s.testRows), coverageOf(refs, len(runs), failed, pending, truncated)
	}
	attempts, read, failed, pending := s.timedRuns(ctx, refs)
	return eachOf(attempts, s.jobRows(s.prices())), coverageOf(refs, read, failed, pending, truncated)
}

func coverageOf(refs []scanRef, analysed, failed, pending int, truncated bool) model.StatsCoverage {
	return model.StatsCoverage{RunsConsidered: len(refs), RunsAnalysed: analysed, RunsFailed: failed, Truncated: truncated, Pending: pending}
}

func (s *Handlers) prices() cost.Table {
	if ac := s.actions(); ac != nil {
		return cost.New(ac.Prices())
	}
	return cost.New(nil)
}

func broke(c model.Conclusion) bool {
	return c == model.ConclusionFailure || c == model.ConclusionTimedOut
}

func (s *Handlers) runRow(ref scanRef) extension.Row {
	rs := ref.rs
	row := extension.Row{
		At: rs.CreatedAt, Passed: rs.Conclusion == model.ConclusionSuccess, Failed: broke(rs.Conclusion),
		Text: map[string]string{
			"repo": ref.repo, "workflow": rs.Workflow, "branch": rs.Branch, "event": rs.Event, "ref": s.RefOf(ref.repo, rs),
			"actor": rs.Actor, "conclusion": string(rs.Conclusion),
		},
		Number: map[string]float64{"duration": rs.DurationS},
	}
	if rs.QueueS > 0 {
		row.Number["queue"] = rs.QueueS
	}
	if rs.CostUSD != nil {
		row.Number["cost"] = *rs.CostUSD
	}
	return row
}

func (s *Handlers) textOf(run model.Run, more ...string) map[string]string {
	out := map[string]string{
		"repo": run.Repo, "workflow": run.Workflow, "branch": run.Branch, "event": run.Event, "ref": model.RefClassOf(run, s.deps.Branches.Get(run.Repo)),
	}
	for i := 0; i+1 < len(more); i += 2 {
		out[more[i]] = more[i+1]
	}
	return out
}

func (s *Handlers) jobRows(prices cost.Table) func(v model.RunView) iter.Seq[extension.Row] {
	return func(v model.RunView) iter.Seq[extension.Row] {
		return func(yield func(extension.Row) bool) {
			for _, j := range v.Ran() {
				if j.Status != model.StatusCompleted || j.Conclusion == model.ConclusionSkipped {
					continue
				}
				row := extension.Row{
					At: v.Run.CreatedAt, Passed: j.Conclusion == model.ConclusionSuccess, Failed: broke(j.Conclusion), Number: map[string]float64{},
					Text: s.textOf(v.Run, "job", model.JobKey(j.Job), "runner", cost.Class(j.Job), "conclusion", string(j.Conclusion)),
				}
				if j.StartedAt != nil {
					row.Number["duration"], row.Number["cost"] = j.DurationS, prices.Job(j.Job, v.At)
					if !j.CreatedAt.After(*j.StartedAt) {
						row.Number["queue"] = j.QueueS
					}
				}
				if !yield(row) {
					return
				}
			}
		}
	}
}

func (s *Handlers) findingRows(v model.RunView) iter.Seq[extension.Row] {
	return func(yield func(extension.Row) bool) {
		for _, f := range v.Analysis.Findings {
			if !yield(extension.Row{At: v.Run.CreatedAt, Text: s.textOf(v.Run, "detector", f.Detector, "severity", f.Severity)}) {
				return
			}
		}
	}
}

func (s *Handlers) testRows(t runTests) iter.Seq[extension.Row] {
	return func(yield func(extension.Row) bool) {
		for _, c := range t.Tests.Cases {
			row := extension.Row{
				At: t.Run.CreatedAt, Passed: c.Status == model.TestPassed, Failed: c.Failing(), Flaky: c.Flaky, Number: map[string]float64{},
				Text: s.textOf(t.Run, "test", c.Name, "suite", c.Suite, "file", c.File, "status", string(c.Status)),
			}
			if c.Status != model.TestSkipped && !c.Cached {
				row.Number["duration"] = c.DurationS
			}
			if !yield(row) {
				return
			}
		}
	}
}
