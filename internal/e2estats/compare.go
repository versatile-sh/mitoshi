package e2estats

import (
	"cmp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// CompareRows is the most tests one list of a comparison carries; its count is always the whole one.
const CompareRows = 100

// Side is the report of one tool in one run of a comparison; Gaps says why tests may be missing from it.
type Side struct {
	Run  model.E2ERun
	Gaps []string
}

// Changes are the files a pull request changes; Whole is false when the list was cut.
type Changes struct {
	Paths []string
	Whole bool
}

var keepsTests = []string{model.SkipDuplicateTest, model.SkipJUnitOnly, model.SkipOtherAttempt, model.SkipOtherNames}

// Hides reports whether a coverage note means that tests of one tool may be missing from a report. A reason that is not known to be harmless does.
func Hides(n model.CoverageNote, framework string) bool {
	return (n.Framework == "" || n.Framework == framework) && !slices.Contains(keepsTests, n.Reason)
}

// AllShards reports whether the report itself proves that every shard of the tool is in.
func AllShards(tool model.E2ERun) bool { return tool.Shards != nil && len(tool.Shards.Missing) == 0 }

// Gaps names what may hide tests of one tool: the run is not over, a job or the tool was stopped, a shard left nothing, an artifact was not read.
func Gaps(run model.Run, rep model.E2ERunReport, tool model.E2ERun) []string {
	out := []string{}
	if run.Status != model.StatusCompleted {
		out = append(out, model.E2EGapRunning)
	}
	cut := tool.Status == model.E2EAttemptTimedOut || tool.Status == model.E2EAttemptInterrupted
	if cut || (!AllShards(tool) && ended(run, model.ConclusionCancelled, model.ConclusionTimedOut)) {
		out = append(out, model.E2EGapStopped)
	}
	if tool.Errors > 0 {
		out = append(out, model.E2EGapErrors)
	}
	for _, n := range rep.Coverage {
		if Hides(n, tool.Framework) && !slices.Contains(out, n.Reason) {
			out = append(out, n.Reason)
		}
	}
	return out
}

func ended(run model.Run, how ...model.Conclusion) bool {
	return slices.Contains(how, run.Conclusion) || slices.ContainsFunc(run.Jobs, func(j model.Job) bool { return slices.Contains(how, j.Conclusion) })
}

// Broke reports whether the run is over and a job of it did not succeed, so a report that is not there may have been lost with that job.
func Broke(run model.Run) bool {
	return run.Status == model.StatusCompleted && ended(run, model.ConclusionFailure, model.ConclusionCancelled, model.ConclusionTimedOut)
}

// LacksProject reports whether a project that base has left no test at all in here.
func LacksProject(here, base model.E2ERun) bool {
	mine := map[string]bool{}
	for _, t := range here.Tests {
		mine[t.Project] = true
	}
	return slices.ContainsFunc(base.Tests, func(t model.E2ETest) bool { return !mine[t.Project] })
}

// Comparable reports whether the tests of two reports have the same identity. A JUnit file of Cypress joins the titles of a test into one text,
// and the reports of other tools in two formats have to share half of the tests of the smaller one.
func Comparable(a, b model.E2ERun) bool {
	if a.Framework == model.E2ECypress {
		return (a.Source == model.E2ESourceJUnit) == (b.Source == model.E2ESourceJUnit)
	}
	if a.Source == b.Source || model.StackOf(a.Framework).Browser {
		return true
	}
	if len(a.Tests) > len(b.Tests) {
		a, b = b, a
	}
	names, same := make(map[string]bool, len(b.Tests)), 0
	for _, t := range b.Tests {
		names[t.ID] = true
	}
	for _, t := range a.Tests {
		if names[t.ID] {
			same++
		}
	}
	return 2*same >= len(a.Tests)
}

func newDelta(partial bool) *model.E2EDelta {
	return &model.E2EDelta{Partial: partial, Tests: []model.E2EComparedTest{}}
}

func addTo(d *model.E2EDelta, t model.E2EComparedTest) {
	if d == nil {
		return
	}
	if d.Count++; len(d.Tests) < CompareRows {
		d.Tests = append(d.Tests, t)
	}
}

func (c *Changes) endings() map[string]bool {
	out := map[string]bool{}
	if c == nil {
		return out
	}
	for _, p := range c.Paths {
		for more := true; more; _, p, more = strings.Cut(p, "/") {
			out[p] = true
		}
	}
	return out
}

func inRepo(spec string) string {
	for strings.HasPrefix(spec, "../") {
		spec = spec[len("../"):]
	}
	return spec
}

func firstErrors(run model.E2ERun) map[string]string {
	out := map[string]string{}
	for _, g := range run.FailureGroups {
		for _, id := range g.Tests {
			if out[id] == "" {
				out[id], _, _ = strings.Cut(cmp.Or(g.Others[id], g.Message), "\n")
			}
		}
	}
	return out
}

type split struct{ fresh, known, unknown, aside *model.E2EDelta }

func newSplit(partial bool) split {
	return split{newDelta(partial), newDelta(partial), newDelta(partial), newDelta(partial)}
}

func (s split) add(state string, t model.E2EComparedTest) {
	switch {
	case t.Quarantine.Holds():
		addTo(s.aside, t)
	case state == model.E2EFailureNew:
		addTo(s.fresh, t)
	case state == model.E2EFailureKnown:
		addTo(s.known, t)
	default:
		addTo(s.unknown, t)
	}
}

func (s split) judged(whole bool) split {
	if s.aside.Count == 0 {
		s.aside = nil
	}
	if !whole && s.unknown.Count > 0 && s.fresh.Count+s.known.Count == 0 {
		return split{unknown: s.unknown, aside: s.aside}
	}
	return s
}

type comparison struct {
	out           model.E2EToolComparison
	before        map[string]model.E2ETest
	whole         bool
	touched       map[string]bool
	errs          map[string]string
	failed, flaky split
}

func (c *comparison) row(t model.E2ETest) model.E2EComparedTest {
	return model.E2EComparedTest{ID: t.ID, Spec: t.Spec, Project: t.Project, TitlePath: t.TitlePath, SpecChanged: c.touched[inRepo(t.Spec)], Quarantine: t.Quarantine}
}

func (c *comparison) here(t model.E2ETest) {
	old, had := c.before[t.ID]
	row := c.row(t)
	row.Outcome, row.DurationMS, row.BaseOutcome, row.BaseDurationMS = t.Outcome, t.DurationMS, old.Outcome, old.DurationMS
	row.Failure, row.Broken, row.FlakyReasons, row.Error, row.Added, row.FromAttempt = t.Failure, t.Broken, t.FlakyReasons, c.errs[t.ID], !had && c.whole, t.FromAttempt
	if row.Added {
		addTo(c.out.Added, row)
	}
	if row.SpecChanged {
		addTo(c.out.Changed, row)
	}
	switch {
	case t.Outcome == model.E2EFailed:
		c.failed.add(t.Failure, row)
	case t.Outcome == model.E2EFlaky:
		state := model.E2EFailureUnknown
		if old.Outcome == model.E2EFlaky {
			state = model.E2EFailureKnown
		} else if had && ran(old.Outcome) && old.Retries != nil {
			state = model.E2EFailureNew
		}
		c.flaky.add(state, row)
	case t.Outcome == model.E2EPassed && old.Outcome == model.E2EFailed:
		addTo(c.out.Failed.Fixed, row)
	case t.Outcome == model.E2EPassed && old.Outcome == model.E2EFlaky && t.Retries != nil:
		addTo(c.out.Flaky.Gone, row)
	}
}

func (c *comparison) onlyBefore(t model.E2ETest) {
	row := c.row(t)
	row.BaseOutcome, row.BaseDurationMS = t.Outcome, t.DurationMS
	addTo(c.out.Removed, row)
}

func (c *comparison) with(base Side, cut bool) {
	c.whole = len(base.Gaps) == 0
	for _, t := range base.Run.Tests {
		c.before[t.ID] = t
	}
	c.out.Failed.Fixed = newDelta(cut || !c.whole)
	if c.out.Totals.Flaky != nil && base.Run.Totals.Flaky != nil {
		c.out.Flaky.Gone = newDelta(cut || !c.whole)
	}
	if c.whole {
		c.out.Added = newDelta(cut)
	}
	if !cut {
		c.out.Removed = newDelta(!c.whole)
	}
}

// SuiteTime returns how long the whole suite took; nil when an earlier attempt of the run did a part of it.
func SuiteTime(run model.E2ERun) *int64 {
	if len(run.Carried) > 0 {
		return nil
	}
	return run.DurationMS
}

// Compare says what one tool did in here against base, which is nil when there is none; changed is nil when the run has no pull request.
// The state of a failed test is the one Annotate gave it, so the two never disagree, and what a report cannot tell is nil and not zero.
func Compare(here Side, base *Side, changed *Changes) model.E2EToolComparison {
	run, cut := here.Run, len(here.Gaps) > 0
	c := comparison{
		out:    model.E2EToolComparison{Framework: run.Framework, Gaps: here.Gaps, DurationMS: SuiteTime(run), Totals: run.Totals},
		before: map[string]model.E2ETest{}, touched: changed.endings(), errs: firstErrors(run), failed: newSplit(cut), flaky: newSplit(cut),
	}
	if changed != nil {
		c.out.Changed = newDelta(cut || !changed.Whole)
	}
	if base != nil {
		c.with(*base, cut)
	}
	seen := map[string]bool{}
	for _, t := range run.Tests {
		seen[t.ID] = true
		c.here(t)
	}
	if base != nil {
		for _, t := range base.Run.Tests {
			if !seen[t.ID] {
				c.onlyBefore(t)
			}
		}
	}
	failed := c.failed.judged(c.whole)
	c.out.Failed.New, c.out.Failed.Known, c.out.Failed.Unknown, c.out.Failed.Quarantined = failed.fresh, failed.known, failed.unknown, failed.aside
	if run.Totals.Flaky == nil {
		return c.out
	}
	flaky := c.flaky.judged(c.whole)
	if c.out.Flaky.Gone == nil {
		flaky = split{unknown: flaky.unknown, aside: flaky.aside}
	}
	c.out.Flaky.New, c.out.Flaky.Known, c.out.Flaky.Unknown, c.out.Flaky.Quarantined = flaky.fresh, flaky.known, flaky.unknown, flaky.aside
	return c.out
}
