// Package e2ebase finds the run that the browser tests of a run are compared with; the server and the analyze command share the rule.
package e2ebase

import (
	"context"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxReads  = 10
	maxStored = 20
)

// Target is the branch a run is compared with; Class is its ref class, and Pull the pull request of the run, 0 when it has none.
type Target struct {
	Branch string
	Class  string
	Pull   int
}

// Window selects the results on the branch that are older than run. A re-run tests the same code, so what counts is when the run was created.
func (t Target) Window(run model.Run) model.E2EWindow {
	w := model.E2EWindow{Until: run.CreatedAt, RefClass: t.Class}
	if w.Until.IsZero() {
		w.Until = startOf(run)
	}
	if t.Class != model.RefDefault {
		w.Branch = t.Branch
	}
	return w
}

// Finder looks for bases. Read returns the browser tests of a run, Jobs the run with its jobs, and Stored the runs that were read before.
// Stored may be nil, and so may Source, which leaves only the runs that were read before.
type Finder struct {
	Source model.E2EBaseSource
	Read   func(ctx context.Context, run model.Run) (model.E2ERunReport, error)
	Jobs   func(ctx context.Context, run model.Run) (model.Run, error)
	Stored func(ctx context.Context, w model.E2EWindow) ([]model.E2ERunSummary, error)
}

// Target returns the branch that the pull request of run goes into, or else the default branch.
// With an error the default branch still comes back: the pull request is only unknown.
func (f Finder) Target(ctx context.Context, run model.Run, defaultBranch string) (Target, error) {
	t := Target{Branch: defaultBranch, Class: model.RefDefault}
	if f.Source == nil || model.RefClassOf(run, defaultBranch) == model.RefDefault {
		return t, nil
	}
	pull, ok, err := f.Source.PullOfRun(ctx, run)
	if err != nil || !ok {
		return t, err
	}
	return Of(pull, defaultBranch), nil
}

// Of returns the target of a run whose pull request is known.
func Of(pull model.RunPull, defaultBranch string) Target {
	t := Target{Branch: defaultBranch, Class: model.RefDefault, Pull: pull.Number}
	if pull.Base != "" && pull.Base != defaultBranch {
		t.Branch, t.Class = pull.Base, model.RefClass("push", pull.Base, defaultBranch)
	}
	return t
}

// Base is the report one tool is compared with. Without one, Why is a no-base reason and Looked how many earlier runs were looked at.
type Base struct {
	Run    model.Run
	Report model.E2ERunReport
	Tool   model.E2ERun
	Why    string
	Looked int
}

// TestsOf returns every test of a report, to be marked in place.
func TestsOf(rep model.E2ERunReport) []*model.E2ETest {
	var tests []*model.E2ETest
	for i := range rep.Runs {
		for j := range rep.Runs[i].Tests {
			tests = append(tests, &rep.Runs[i].Tests[j])
		}
	}
	return tests
}

// Annotate gives the failed tests of rep their states from the bases alone, for a caller that keeps no history.
func Annotate(run model.Run, rep model.E2ERunReport, to Target, bases map[string]Base) {
	var facts []model.E2ETestFact
	for _, b := range bases {
		facts = append(facts, b.facts(to.Class)...)
	}
	e2estats.Annotate(run.RunRef, TestsOf(rep), facts, nil)
}

func (b Base) facts(class string) []model.E2ETestFact {
	if b.Why != "" {
		return nil
	}
	rec := model.E2ERecord{Ref: b.Run.RunRef, RunNumber: b.Run.Number, Workflow: b.Run.Workflow, Branch: b.Run.Branch, SHA: b.Run.SHA, At: startOf(b.Run)}
	out := make([]model.E2ETestFact, 0, len(b.Tool.Tests))
	for _, t := range b.Tool.Tests {
		name := &model.E2ETestName{ID: t.ID, Spec: t.Spec, Project: t.Project, TitlePath: t.TitlePath}
		out = append(out, model.E2ETestFact{Framework: b.Tool.Framework, RefClass: class, Test: name, Result: rec.Result(t)})
	}
	return out
}

func startOf(run model.Run) time.Time {
	if run.StartedAt != nil {
		return *run.StartedAt
	}
	return run.CreatedAt
}

type candidate struct {
	run   model.Run
	tools []string
}

func (f Finder) candidates(ctx context.Context, run model.Run, to Target) (list []candidate, listed bool, err error) {
	place := func(r model.Run) int {
		return slices.IndexFunc(list, func(c candidate) bool { return c.run.ID == r.ID && c.run.Attempt == r.Attempt })
	}
	if f.Stored != nil {
		w := to.Window(run)
		w.Workflow, w.Runs = run.Workflow, maxStored
		known, err := f.Stored(ctx, w)
		if err != nil {
			return nil, false, err
		}
		for _, s := range known {
			at := s.At
			r := model.Run{
				RunRef: model.RunRef{Provider: run.Provider, Repo: run.Repo, ID: s.RunID, Attempt: s.RunAttempt}, Number: s.RunNumber, Workflow: s.Workflow,
				WorkflowPath: run.WorkflowPath, Branch: s.Branch, SHA: s.SHA, Status: model.StatusCompleted, CreatedAt: at, StartedAt: &at,
			}
			if i := place(r); i >= 0 {
				list[i].tools = append(list[i].tools, s.Framework)
			} else if r.ID != run.ID {
				list = append(list, candidate{r, []string{s.Framework}})
			}
		}
	}
	if f.Source != nil && to.Branch != "" {
		runs, err := f.Source.RunsBefore(ctx, run, to.Branch)
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		listed = err == nil
		for _, r := range runs {
			if i := place(r); i >= 0 {
				list[i].run = r
			} else {
				list = append(list, candidate{run: r})
			}
		}
	}
	slices.SortStableFunc(list, func(a, b candidate) int { return startOf(b.run).Compare(startOf(a.run)) })
	return list, listed, nil
}

// Inspect returns run with its jobs and rep when only the jobs can tell whether every part of the tools ran.
// When they cannot be read, the report that comes back says that something may be missing.
func (f Finder) Inspect(ctx context.Context, run model.Run, rep model.E2ERunReport, tools ...model.E2ERun) (model.Run, model.E2ERunReport) {
	plain := run.Status != model.StatusCompleted || run.Conclusion == model.ConclusionSuccess || len(run.Jobs) > 0
	if plain || f.Jobs == nil || !slices.ContainsFunc(tools, func(t model.E2ERun) bool { return !e2estats.AllShards(t) }) {
		return run, rep
	}
	full, err := f.Jobs(ctx, run)
	if err != nil {
		rep.Coverage = append(slices.Clone(rep.Coverage), model.CoverageNote{Reason: model.SkipFailed})
		return run, rep
	}
	run.Conclusion, run.Jobs = full.Conclusion, full.Jobs
	return run, rep
}

type search struct {
	tool                 model.E2ERun
	base                 Base
	found, unread, other bool
}

func (s *search) in(c candidate) bool {
	return c.tools == nil || slices.Contains(c.tools, s.tool.Framework)
}

func (s *search) see(c candidate, rep model.E2ERunReport, err error) {
	s.base.Looked++
	i := slices.IndexFunc(rep.Runs, func(r model.E2ERun) bool { return r.Framework == s.tool.Framework })
	switch {
	case !s.in(c):
	case err != nil:
		s.unread = true
	case i < 0:
		s.unread = s.unread || slices.ContainsFunc(rep.Coverage, func(n model.CoverageNote) bool { return e2estats.Hides(n, s.tool.Framework) })
	case !e2estats.Comparable(s.tool, rep.Runs[i]):
		s.other = true
	default:
		s.found, s.base = true, Base{Run: c.run, Report: rep, Tool: rep.Runs[i]}
	}
}

func (s *search) why(listed bool) string {
	switch {
	case s.other:
		return model.E2ENoBaseFormat
	case s.unread:
		return model.E2ENoBaseUnread
	case s.base.Looked > 0:
		return model.E2ENoBaseReport
	case !listed:
		return model.E2ENoBaseUnlisted
	}
	return model.E2ENoBaseRun
}

// Find returns the base of each tool, by the name of the tool: the newest earlier run of the same workflow on the branch that has tests of it.
// At most 10 runs that nobody read before are read. The error is the one of ctx or of the store; a run that cannot be read is only passed over.
func (f Finder) Find(ctx context.Context, run model.Run, to Target, tools []model.E2ERun) (map[string]Base, error) {
	out := map[string]Base{}
	if len(tools) == 0 {
		return out, nil
	}
	list, listed, err := f.candidates(ctx, run, to)
	if err != nil {
		return nil, err
	}
	searches := make([]search, len(tools))
	for i, t := range tools {
		searches[i].tool = t
	}
	reads := 0
	for _, c := range list {
		wanted := slices.ContainsFunc(searches, func(s search) bool { return !s.found && s.in(c) })
		if c.tools == nil {
			if reads++; reads > maxReads || !wanted {
				continue
			}
		}
		var rep model.E2ERunReport
		var err error
		if wanted {
			rep, err = f.Read(ctx, c.run)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		for i := range searches {
			if !searches[i].found {
				searches[i].see(c, rep, err)
			}
		}
	}
	for _, s := range searches {
		if s.found {
			s.base.Run, s.base.Report = f.Inspect(ctx, s.base.Run, s.base.Report, s.base.Tool)
		} else {
			s.base.Why = s.why(listed)
		}
		out[s.tool.Framework] = s.base
	}
	return out, ctx.Err()
}

func (b Base) summary() *model.E2EBase {
	return &model.E2EBase{
		RunID: b.Run.ID, RunAttempt: b.Run.Attempt, RunNumber: b.Run.Number, SHA: b.Run.SHA, At: startOf(b.Run), DurationMS: e2estats.SuiteTime(b.Tool), Totals: b.Tool.Totals,
		Gaps: e2estats.Gaps(b.Run, b.Report, b.Tool),
	}
}

func lost(rep model.E2ERunReport, bases map[string]Base) (out []Base) {
	seen := map[string]bool{}
	for _, tool := range rep.Runs {
		seen[tool.Framework] = true
	}
	for _, tool := range rep.Runs {
		b := bases[tool.Framework]
		for _, other := range b.Report.Runs {
			if !seen[other.Framework] {
				seen[other.Framework] = true
				out = append(out, Base{Run: b.Run, Report: b.Report, Tool: other})
			}
		}
	}
	return out
}

// Compare puts the comparison of a run together. The failure states of rep must come from the results that bases or Window select.
// A nil changed means that the run has no pull request or that its files are unknown.
func Compare(run model.Run, rep model.E2ERunReport, to Target, bases map[string]Base, changed *e2estats.Changes) model.E2EComparison {
	out := model.E2EComparison{
		Repo: rep.Repo, RunID: rep.RunID, RunAttempt: rep.RunAttempt, RunNumber: run.Number, Workflow: run.Workflow, Running: run.Status != model.StatusCompleted,
		BaseBranch: to.Branch, PullRequest: to.Pull, Runs: []model.E2EToolComparison{}, Coverage: rep.Coverage,
	}
	for _, tool := range rep.Runs {
		here := e2estats.Side{Run: tool, Gaps: e2estats.Gaps(run, rep, tool)}
		b := bases[tool.Framework]
		if b.Why != "" || b.Run.ID == 0 {
			c := e2estats.Compare(here, nil, changed)
			c.NoBase, c.Looked = b.Why, b.Looked
			out.Runs = append(out.Runs, c)
			continue
		}
		if e2estats.Broke(run) && e2estats.LacksProject(tool, b.Tool) {
			here.Gaps = append(here.Gaps, model.E2EGapProject)
		}
		before := b.summary()
		c := e2estats.Compare(here, &e2estats.Side{Run: b.Tool, Gaps: before.Gaps}, changed)
		c.Base = before
		out.Runs = append(out.Runs, c)
	}
	if e2estats.Broke(run) {
		for _, b := range lost(rep, bases) {
			out.Runs = append(out.Runs, model.E2EToolComparison{Framework: b.Tool.Framework, Base: b.summary(), Gaps: []string{model.E2EGapReport}})
		}
	}
	return out
}
