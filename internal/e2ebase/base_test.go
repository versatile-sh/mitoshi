package e2ebase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var at = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

type github struct {
	pull   model.RunPull
	runs   []model.Run
	err    error
	branch string
}

func (g *github) DefaultBranch(context.Context, string) (string, error) { return "main", g.err }
func (g *github) PullOfRun(context.Context, model.Run) (model.RunPull, bool, error) {
	return g.pull, g.pull.Number != 0, g.err
}
func (g *github) RunsBefore(_ context.Context, _ model.Run, branch string) ([]model.Run, error) {
	g.branch = branch
	return g.runs, g.err
}
func (g *github) RunsOf(context.Context, string, string) ([]model.Run, error) { return nil, g.err }
func (g *github) ChangedFiles(context.Context, string, int) ([]string, bool, error) {
	return nil, true, g.err
}

func done(id int64, hoursBefore int, c model.Conclusion) model.Run {
	start := at.Add(-time.Duration(hoursBefore) * time.Hour)
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Number: int(id), Workflow: "e2e", Branch: "main", SHA: fmt.Sprint("sha", id), Event: "push",
		Status: model.StatusCompleted, Conclusion: c, CreatedAt: start, StartedAt: &start,
	}
}

func tool(framework, source string, tests ...model.E2ETest) model.E2ERun {
	return model.E2ERun{Framework: framework, Source: source, Tests: tests, Totals: model.E2ETotals{Tests: len(tests), Flaky: new(int)}}
}

type reports struct {
	of   map[int64]model.E2ERunReport
	read []int64
}

func (r *reports) Read(_ context.Context, run model.Run) (model.E2ERunReport, error) {
	r.read = append(r.read, run.ID)
	rep, ok := r.of[run.ID]
	if !ok {
		return model.E2ERunReport{}, errors.New("no answer")
	}
	return rep, nil
}

func report(tools ...model.E2ERun) model.E2ERunReport {
	return model.E2ERunReport{Repo: "o/r", Runs: tools, Coverage: []model.CoverageNote{}}
}

func TestTheBaseIsTheNewestRunWithTestsOfTheTool(t *testing.T) {
	t.Parallel()
	pw, cy := tool(model.E2EPlaywright, model.E2ESourcePlaywrightBlob), tool(model.E2ECypress, model.E2ESourceCypress)
	src := &github{runs: []model.Run{done(9, 1, "success"), done(8, 2, "success"), done(7, 3, "success"), done(6, 4, "success")}}
	held := &reports{of: map[int64]model.E2ERunReport{9: report(), 8: report(pw), 7: report(cy, pw), 6: report(cy, pw)}}
	got, err := Finder{Source: src, Read: held.Read}.Find(context.Background(), done(10, 0, "failure"), Target{Branch: "main", Class: model.RefDefault}, []model.E2ERun{pw, cy})
	if err != nil {
		t.Fatal(err)
	}
	if got[model.E2EPlaywright].Run.ID != 8 || got[model.E2ECypress].Run.ID != 7 || got[model.E2EPlaywright].Why != "" {
		t.Errorf("bases = %+v", got)
	}
	if !slices.Equal(held.read, []int64{9, 8, 7}) || src.branch != "main" {
		t.Errorf("read %v on %q, the search stops when every tool has a base", held.read, src.branch)
	}
}

func TestARunThatWasReadBeforeCostsNothing(t *testing.T) {
	t.Parallel()
	pw := tool(model.E2EPlaywright, model.E2ESourcePlaywrightBlob)
	stored := func(id int64, hours int, framework string) model.E2ERunSummary {
		return model.E2ERunSummary{RunID: id, RunAttempt: 1, Workflow: "e2e", Branch: "main", Framework: framework, At: at.Add(-time.Duration(hours) * time.Hour)}
	}
	var asked model.E2EWindow
	known := func(_ context.Context, w model.E2EWindow) ([]model.E2ERunSummary, error) {
		asked = w
		return []model.E2ERunSummary{stored(10, 0, model.E2EPlaywright), stored(9, 1, model.E2ECypress), stored(8, 2, model.E2ECypress), stored(8, 2, model.E2EPlaywright)}, nil
	}
	held := &reports{of: map[int64]model.E2ERunReport{8: report(pw)}}
	f := Finder{Source: &github{err: errors.New("offline")}, Read: held.Read, Stored: known}
	got, err := f.Find(context.Background(), done(10, 0, "failure"), Target{Branch: "release", Class: model.RefOther}, []model.E2ERun{pw})
	if b := got[model.E2EPlaywright]; err != nil || b.Run.ID != 8 || !slices.Equal(held.read, []int64{8}) {
		t.Errorf("base = %+v, %v, read %v", b, err, held.read)
	}
	if asked.Branch != "release" || asked.RefClass != model.RefOther || asked.Workflow != "e2e" || !asked.Until.Equal(at) {
		t.Errorf("window = %+v", asked)
	}
	f.Read, f.Stored = nil, func(context.Context, model.E2EWindow) ([]model.E2ERunSummary, error) {
		return []model.E2ERunSummary{stored(9, 1, model.E2ECypress)}, nil
	}
	got, _ = f.Find(context.Background(), done(10, 0, "failure"), Target{Branch: "main", Class: model.RefDefault}, []model.E2ERun{pw})
	if b := got[model.E2EPlaywright]; b.Why != model.E2ENoBaseReport || b.Looked != 1 {
		t.Errorf("a run known to lack the tool = %+v", b)
	}
}

func TestANullBaseSaysWhy(t *testing.T) {
	t.Parallel()
	cy := tool(model.E2ECypress, model.E2ESourceCypress)
	expired := report()
	expired.Coverage = []model.CoverageNote{{Reason: model.SkipExpired}}
	two := []model.Run{done(9, 1, "success"), done(8, 2, "success")}
	for name, c := range map[string]struct {
		src    *github
		held   map[int64]model.E2ERunReport
		why    string
		looked int
	}{
		"no earlier run":            {&github{}, nil, model.E2ENoBaseRun, 0},
		"runs without tests":        {&github{runs: two}, map[int64]model.E2ERunReport{9: report(), 8: report()}, model.E2ENoBaseReport, 2},
		"reports that are gone":     {&github{runs: two}, map[int64]model.E2ERunReport{9: expired, 8: report()}, model.E2ENoBaseUnread, 2},
		"runs that cannot be read":  {&github{runs: two}, nil, model.E2ENoBaseUnread, 2},
		"names that cannot match":   {&github{runs: two}, map[int64]model.E2ERunReport{9: report(tool(model.E2ECypress, model.E2ESourceJUnit)), 8: expired}, model.E2ENoBaseFormat, 2},
		"runs that nobody can list": {&github{err: errors.New("offline")}, nil, model.E2ENoBaseUnlisted, 0},
	} {
		held := &reports{of: c.held}
		got, err := Finder{Source: c.src, Read: held.Read}.Find(context.Background(), done(10, 0, "failure"), Target{Branch: "main", Class: model.RefDefault}, []model.E2ERun{cy})
		if b := got[model.E2ECypress]; err != nil || b.Why != c.why || b.Looked != c.looked {
			t.Errorf("%s: %+v %v, want %s after %d", name, b, err, c.why, c.looked)
		}
	}
	held := &reports{}
	var many []model.Run
	for i := range 20 {
		many = append(many, done(int64(100+i), i+1, "success"))
	}
	got, _ := Finder{Source: &github{runs: many}, Read: held.Read}.Find(context.Background(), done(10, 0, ""), Target{Branch: "main"}, []model.E2ERun{cy})
	if len(held.read) != maxReads || got[model.E2ECypress].Looked != maxReads {
		t.Errorf("%d runs read, %+v", len(held.read), got[model.E2ECypress])
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Finder{Source: &github{runs: two}, Read: held.Read}).Find(ctx, done(10, 0, ""), Target{Branch: "main"}, []model.E2ERun{cy}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, a search that was cut short is no answer", err)
	}
}

func TestTargetIsTheBranchThePullRequestGoesInto(t *testing.T) {
	t.Parallel()
	pr, push := done(10, 0, ""), done(10, 0, "")
	pr.Event, pr.Branch = "pull_request", "topic"
	for name, c := range map[string]struct {
		src  *github
		run  model.Run
		want Target
		err  bool
	}{
		"into the default branch": {&github{pull: model.RunPull{Number: 7, Base: "main"}}, pr, Target{"main", model.RefDefault, 7}, false},
		"into another branch":     {&github{pull: model.RunPull{Number: 7, Base: "release"}}, pr, Target{"release", model.RefOther, 7}, false},
		"no pull request":         {&github{}, pr, Target{"main", model.RefDefault, 0}, false},
		"nobody answers":          {&github{err: errors.New("offline")}, pr, Target{"main", model.RefDefault, 0}, true},
		"on the default branch":   {&github{pull: model.RunPull{Number: 7, Base: "release"}}, push, Target{"main", model.RefDefault, 0}, false},
	} {
		got, err := Finder{Source: c.src}.Target(context.Background(), c.run, "main")
		if got != c.want || (err != nil) != c.err {
			t.Errorf("%s: %+v %v, want %+v", name, got, err, c.want)
		}
	}
	if got := Of(model.RunPull{Number: 1, Base: "master"}, ""); got.Class != model.RefDefault || got.Branch != "master" {
		t.Errorf("an unknown default branch = %+v", got)
	}
}

func TestAStoppedPartOfTheBaseIsAGap(t *testing.T) {
	t.Parallel()
	passed := model.E2ETest{ID: "a", Outcome: model.E2EPassed}
	cy := tool(model.E2ECypress, model.E2ESourceCypress, passed)
	sharded := tool(model.E2ECypress, model.E2ESourceCypress, passed)
	sharded.Shards = &model.E2EShards{Total: 1, Reported: []int{1}, Missing: []int{}}
	for name, c := range map[string]struct {
		conclusion model.Conclusion
		tool       model.E2ERun
		jobs       []model.Job
		err        error
		want       []string
		asked      int
	}{
		"a job was cancelled":        {"failure", cy, []model.Job{{Conclusion: "failure"}, {Conclusion: "cancelled"}}, nil, []string{model.E2EGapStopped}, 1},
		"every job ran":              {"failure", cy, []model.Job{{Conclusion: "failure"}}, nil, []string{}, 1},
		"nobody knows its jobs":      {"failure", cy, nil, errors.New("offline"), []string{model.SkipFailed}, 1},
		"it succeeded":               {"success", cy, nil, nil, []string{}, 0},
		"its report has every shard": {"failure", sharded, nil, nil, []string{}, 0},
	} {
		asked := 0
		held := &reports{of: map[int64]model.E2ERunReport{9: report(c.tool)}}
		f := Finder{Source: &github{runs: []model.Run{done(9, 1, c.conclusion)}}, Read: held.Read, Jobs: func(_ context.Context, run model.Run) (model.Run, error) {
			asked++
			run.Jobs = c.jobs
			return run, c.err
		}}
		run, to := done(10, 0, "success"), Target{Branch: "main", Class: model.RefDefault}
		bases, err := f.Find(context.Background(), run, to, []model.E2ERun{cy})
		if err != nil {
			t.Fatal(err)
		}
		got := Compare(run, report(cy), to, bases, nil).Runs[0]
		if !slices.Equal(got.Base.Gaps, c.want) || asked != c.asked || (got.Added == nil) != (len(c.want) > 0) {
			t.Errorf("%s: gaps %v added %+v asked %d", name, got.Base.Gaps, got.Added, asked)
		}
	}
}

func TestCompareNamesTheBaseAndThePullRequest(t *testing.T) {
	t.Parallel()
	fails := model.E2ETest{ID: "a", Spec: "a.spec.ts", Outcome: model.E2EFailed, Failure: model.E2EFailureNew}
	passes := model.E2ETest{ID: "a", Spec: "a.spec.ts", Outcome: model.E2EPassed}
	here, before := tool(model.E2EPlaywright, model.E2ESourcePlaywrightBlob, fails), tool(model.E2EPlaywright, model.E2ESourcePlaywrightBlob, passes)
	here.DurationMS, before.DurationMS = new(int64), nil
	run := done(10, 0, "")
	run.Status = model.StatusInProgress
	bases := map[string]Base{model.E2EPlaywright: {Run: done(9, 1, "success"), Report: report(before), Tool: before}}
	got := Compare(run, report(here, tool(model.E2ECypress, model.E2ESourceCypress)), Target{"release", model.RefOther, 7}, bases, &e2estats.Changes{Paths: []string{"e2e/a.spec.ts"}, Whole: true})
	if !got.Running || got.BaseBranch != "release" || got.PullRequest != 7 || got.RunNumber != 10 || len(got.Runs) != 2 {
		t.Errorf("comparison = %+v", got)
	}
	one := got.Runs[0]
	if b := one.Base; b == nil || b.RunID != 9 || b.RunNumber != 9 || b.SHA != "sha9" || !b.At.Equal(at.Add(-time.Hour)) || b.DurationMS != nil || b.Totals.Tests != 1 || b.Gaps == nil {
		t.Errorf("base = %+v", one.Base)
	}
	if one.DurationMS == nil || one.Failed.New.Count != 1 || one.Changed.Count != 1 || one.Removed != nil || !slices.Equal(one.Gaps, []string{model.E2EGapRunning}) {
		t.Errorf("run = %+v", one)
	}
	if got.Runs[1].Base != nil || got.Runs[1].Failed.Fixed != nil {
		t.Errorf("a tool without a base = %+v", got.Runs[1])
	}
	facts := bases[model.E2EPlaywright].facts(model.RefDefault)
	if len(facts) != 1 || facts[0].Result.RunID != 9 || facts[0].Result.Workflow != "e2e" || facts[0].Test.ID != "a" || facts[0].RefClass != model.RefDefault || (Base{Why: "no_run"}).facts("") != nil {
		t.Errorf("facts = %+v", facts)
	}
}

func TestAnnotateJudgesFromTheBasesAlone(t *testing.T) {
	t.Parallel()
	test := func(id string, o model.E2EOutcome) model.E2ETest { return model.E2ETest{ID: id, Outcome: o} }
	here := report(
		tool(model.E2EPlaywright, "", test("broke", model.E2EFailed), test("was broken", model.E2EFailed), test("fine", model.E2EPassed)),
		tool(model.E2ECypress, "", test("has no past", model.E2EFailed)),
	)
	Annotate(done(10, 0, "failure"), here, Target{Branch: "release", Class: model.RefOther}, map[string]Base{
		model.E2EPlaywright: {Run: done(9, 1, "success"), Tool: tool(model.E2EPlaywright, "", test("broke", model.E2EPassed), test("was broken", model.E2EFailed))},
		model.E2ECypress:    {Why: model.E2ENoBaseRun},
	})
	var got []string
	for _, one := range TestsOf(here) {
		got = append(got, one.Failure)
	}
	if !slices.Equal(got, []string{model.E2EFailureNew, model.E2EFailureKnown, "", model.E2EFailureUnknown}) {
		t.Errorf("states = %q", got)
	}
}

func TestAJobThatDiedLeavesNoRemovedTests(t *testing.T) {
	t.Parallel()
	in := func(project string) model.E2ETest {
		return model.E2ETest{ID: project, Project: project, Outcome: model.E2EPassed}
	}
	both, one := tool(model.E2EPlaywright, model.E2ESourcePlaywrightBlob, in("chromium"), in("firefox")), tool(model.E2EPlaywright, model.E2ESourcePlaywrightBlob, in("chromium"))
	cy := tool(model.E2ECypress, model.E2ESourceCypress, in("electron"))
	bases := map[string]Base{model.E2EPlaywright: {Run: done(9, 1, "success"), Report: report(cy, both), Tool: both}}
	for name, c := range map[string]struct {
		how  model.Conclusion
		gaps []string
		lost bool
	}{"every job succeeded": {"success", []string{}, false}, "a job failed": {"failure", []string{model.E2EGapProject}, true}} {
		got := Compare(done(10, 0, c.how), report(one), Target{Branch: "main"}, bases, nil)
		pw := got.Runs[0]
		if !slices.Equal(pw.Gaps, c.gaps) || (pw.Removed == nil) != c.lost || (!c.lost && pw.Removed.Count != 1) {
			t.Errorf("%s: gaps %v removed %+v", name, pw.Gaps, pw.Removed)
		}
		if (len(got.Runs) == 2) != c.lost {
			t.Errorf("%s: %d tools", name, len(got.Runs))
			continue
		}
		if c.lost {
			if gone := got.Runs[1]; gone.Framework != model.E2ECypress || !slices.Equal(gone.Gaps, []string{model.E2EGapReport}) || gone.Base == nil || gone.Base.Totals.Tests != 1 || len(gone.Lists()) != 0 {
				t.Errorf("%s: the tool without a report = %+v", name, gone)
			}
		}
	}
	going := done(10, 0, "")
	going.Status, going.Jobs = model.StatusInProgress, []model.Job{{Conclusion: model.ConclusionFailure}}
	if got := Compare(going, report(one), Target{Branch: "main"}, bases, nil); len(got.Runs) != 1 || !slices.Equal(got.Runs[0].Gaps, []string{model.E2EGapRunning}) {
		t.Errorf("a run that is not over = %+v", got.Runs)
	}
}
