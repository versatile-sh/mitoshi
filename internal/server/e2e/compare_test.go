package e2e

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type hub struct {
	source
	trunk    string
	trunkErr error
	pull     model.RunPull
	pullErr  error
	runs     []model.Run
	files    []string
	takes    time.Duration

	mu    sync.Mutex
	asked map[string]int
}

func (h *hub) question(ctx context.Context, name string) error {
	h.mu.Lock()
	if h.asked == nil {
		h.asked = map[string]int{}
	}
	h.asked[name]++
	h.mu.Unlock()
	if h.takes == 0 {
		return nil
	}
	select {
	case <-time.After(h.takes):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *hub) times(name string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.asked[name]
}

func (h *hub) DefaultBranch(ctx context.Context, _ string) (string, error) {
	return cmp.Or(h.trunk, "main"), cmp.Or(h.trunkErr, h.question(ctx, "default branch"))
}

func (h *hub) PullOfRun(ctx context.Context, _ model.Run) (model.RunPull, bool, error) {
	return h.pull, h.pull.Number != 0, cmp.Or(h.pullErr, h.question(ctx, "pull request"))
}

func (h *hub) RunsBefore(ctx context.Context, run model.Run, branch string) ([]model.Run, error) {
	return slices.DeleteFunc(slices.Clone(h.runs), func(r model.Run) bool {
		return r.Branch != branch || r.Workflow != run.Workflow || !r.CreatedAt.Before(run.CreatedAt)
	}), h.question(ctx, "runs before")
}

func (h *hub) RunsOf(ctx context.Context, _, sha string) ([]model.Run, error) {
	return slices.DeleteFunc(slices.Clone(h.runs), func(r model.Run) bool { return r.SHA != sha }), h.question(ctx, "runs of a commit")
}

func (h *hub) ChangedFiles(ctx context.Context, _ string, _ int) ([]string, bool, error) {
	return h.files, true, h.question(ctx, "files")
}

func (h *hub) GetRun(ctx context.Context, _ string, id int64, _ int) (model.Run, error) {
	i := slices.IndexFunc(h.runs, func(r model.Run) bool { return r.ID == id })
	if i < 0 {
		return model.Run{}, errors.New("no such run")
	}
	return h.runs[i], h.question(ctx, fmt.Sprint("jobs of ", id))
}

var noon = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func runOn(id int64, workflow, event, branch string, hour int) model.Run {
	at := noon.Add(time.Duration(hour) * time.Hour)
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Number: int(id), Workflow: workflow, Event: event, Branch: branch,
		SHA: fmt.Sprint("sha", id), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, StartedAt: &at,
	}
}

func outcomes(by map[int64]map[string]model.E2EOutcome) func(model.Run) (model.E2ERecord, error) {
	return func(run model.Run) (model.E2ERecord, error) {
		rec := model.E2ERecord{Ref: run.RunRef, RunNumber: run.Number, Workflow: run.Workflow, Branch: run.Branch, SHA: run.SHA, At: run.CreatedAt, Coverage: []model.CoverageNote{}}
		if len(by[run.ID]) == 0 {
			return rec, nil
		}
		one := model.E2ERunRecord{Run: model.E2ERun{Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightBlob, Totals: model.E2ETotals{Tests: len(by[run.ID]), Flaky: new(int)}}}
		for _, id := range []string{"a", "b", "c"} {
			if o := by[run.ID][id]; o != "" {
				t := model.E2ETest{ID: id, Spec: id + ".spec.ts", TitlePath: []string{id}, Outcome: o, Retries: new(int)}
				one.Run.Tests, one.Tests = append(one.Run.Tests, t), append(one.Tests, model.E2ETestRecord{Test: t})
			}
		}
		rec.Runs = []model.E2ERunRecord{one}
		return rec, nil
	}
}

func marks(rep model.E2ERunReport) (out string) {
	for _, r := range rep.Runs {
		for _, t := range r.Tests {
			if t.Failure != "" {
				out += t.ID + " " + t.Failure + ", "
			}
		}
	}
	return out
}

func listed(c model.E2EComparison) (out string) {
	for _, r := range c.Runs {
		for _, l := range []struct {
			name string
			list *model.E2EDelta
		}{{model.E2EFailureNew, r.Failed.New}, {model.E2EFailureKnown, r.Failed.Known}, {model.E2EFailureUnknown, r.Failed.Unknown}} {
			if l.list != nil {
				for _, t := range l.list.Tests {
					out += t.ID + " " + l.name + ", "
				}
			}
		}
	}
	return out
}

func TestTheComparisonAndTheFailureStatesAgree(t *testing.T) {
	t.Parallel()
	const f, p = model.E2EFailed, model.E2EPassed
	all := func(o model.E2EOutcome) map[string]model.E2EOutcome {
		return map[string]model.E2EOutcome{"a": o}
	}
	here := map[string]model.E2EOutcome{"a": f}
	for name, c := range map[string]struct {
		pull   model.RunPull
		runs   []model.Run
		of     map[int64]map[string]model.E2EOutcome
		first  []int64
		want   string
		branch string
		base   int64
	}{
		"it passed on the default branch": {
			model.RunPull{Number: 7, Base: "main"}, []model.Run{runOn(1, "e2e", "push", "main", 1)},
			map[int64]map[string]model.E2EOutcome{1: all(p)}, nil, "a new, ", "main", 1,
		},
		"it failed there too": {
			model.RunPull{}, []model.Run{runOn(1, "e2e", "push", "main", 1), runOn(2, "e2e", "push", "main", 2)},
			map[int64]map[string]model.E2EOutcome{1: all(p), 2: all(f)}, nil, "a known, ", "main", 2,
		},
		"another workflow runs the same test later": {
			model.RunPull{}, []model.Run{runOn(1, "e2e", "push", "main", 1), runOn(2, "nightly", "schedule", "main", 2)},
			map[int64]map[string]model.E2EOutcome{1: all(p), 2: all(f)}, []int64{2}, "a new, ", "main", 1,
		},
		"only another workflow ever ran it": {
			model.RunPull{}, []model.Run{runOn(1, "e2e", "push", "main", 1), runOn(2, "nightly", "schedule", "main", 2)},
			map[int64]map[string]model.E2EOutcome{1: {"b": p}, 2: all(f)}, []int64{2}, "a known, ", "main", 1,
		},
		"the pull request goes into a release branch": {
			model.RunPull{Number: 7, Base: "release"}, []model.Run{runOn(1, "e2e", "push", "release", 1), runOn(2, "e2e", "push", "main", 2)},
			map[int64]map[string]model.E2EOutcome{1: all(f), 2: all(p)}, []int64{2}, "a known, ", "release", 1,
		},
		"it was skipped in the base and failed before": {
			model.RunPull{}, []model.Run{runOn(1, "e2e", "push", "main", 1), runOn(2, "e2e", "push", "main", 2)},
			map[int64]map[string]model.E2EOutcome{1: all(f), 2: all(model.E2ESkipped)}, []int64{1}, "a known, ", "main", 2,
		},
		"the default branch has other tests only": {
			model.RunPull{}, []model.Run{runOn(1, "e2e", "push", "main", 1)},
			map[int64]map[string]model.E2EOutcome{1: {"b": p}}, nil, "a unknown, ", "main", 1,
		},
		"nothing came before": {model.RunPull{}, nil, nil, nil, "a unknown, ", "main", 0},
	} {
		src := &hub{pull: c.pull, runs: c.runs}
		run := runOn(9, "e2e", "pull_request", "topic", 5)
		of := map[int64]map[string]model.E2EOutcome{9: here}
		for id, tests := range c.of {
			of[id] = tests
		}
		src.rec = outcomes(of)
		s, _ := setup(t, &src.source, nil)
		s.cfg.Source = src
		for _, id := range c.first {
			past, _ := src.GetRun(t.Context(), "o/r", id, 1)
			if _, err := s.Report(t.Context(), past); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.Compare(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := s.Report(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		if listed(got) != c.want || marks(rep) != c.want {
			t.Errorf("%s: the comparison says %q, the tests %q, want %q", name, listed(got), marks(rep), c.want)
		}
		against := c.branch
		if len(c.runs) == 0 {
			against = ""
		}
		if rep.BaseBranch != against {
			t.Errorf("%s: the tests are compared with %q, want %q", name, rep.BaseBranch, against)
		}
		if got.BaseBranch != c.branch || got.PullRequest != c.pull.Number || (c.base == 0) != (got.Runs[0].Base == nil) || (c.base != 0 && got.Runs[0].Base.RunID != c.base) {
			t.Errorf("%s: comparison = %+v, base %+v", name, got, got.Runs[0].Base)
		}
		if c.pull.Number == 0 && got.Runs[0].Changed != nil {
			t.Errorf("%s: a run of no pull request has changed specs", name)
		}
	}
}

func TestTheComparisonHasTheQuarantinedFailuresApart(t *testing.T) {
	t.Parallel()
	src := &hub{runs: []model.Run{runOn(1, "e2e", "push", "main", 1)}}
	src.rec = outcomes(map[int64]map[string]model.E2EOutcome{
		1: {"a": model.E2EPassed, "b": model.E2EPassed}, 9: {"a": model.E2EFailed, "b": model.E2EFailed},
	})
	s, st := setup(t, &src.source, nil)
	s.cfg.Source = src
	if _, err := st.(model.QuarantineStore).PutQuarantine(t.Context(), model.QuarantineEntry{Repo: "o/r", Suite: "b.spec.ts", Name: "b", Actor: "alice"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Compare(t.Context(), runOn(9, "e2e", "pull_request", "topic", 5))
	if err != nil {
		t.Fatal(err)
	}
	if aside := got.Runs[0].Failed.Quarantined; listed(got) != "a new, " || aside == nil || aside.Count != 1 || aside.Tests[0].ID != "b" || aside.Tests[0].Quarantine.Actor != "alice" {
		t.Errorf("the lists say %q, and apart %+v", listed(got), aside)
	}
}

func TestATestIsBrokenOnTheBranchThePullRequestGoesInto(t *testing.T) {
	t.Parallel()
	for base, want := range map[string]bool{"release": true, "main": false} {
		src := &hub{pull: model.RunPull{Number: 7, Base: base}}
		of := map[int64]map[string]model.E2EOutcome{9: {"a": model.E2EFailed}}
		for i, o := range []model.E2EOutcome{model.E2EPassed, model.E2EFailed, model.E2EFailed} {
			id := int64(i + 1)
			src.runs = append(src.runs, runOn(id, "e2e", "push", "release", i), runOn(id+3, "e2e", "push", "main", i))
			of[id], of[id+3] = map[string]model.E2EOutcome{"a": o}, map[string]model.E2EOutcome{"a": model.E2EPassed}
		}
		src.rec = outcomes(of)
		s, _ := setup(t, &src.source, nil)
		s.cfg.Source = src
		for _, past := range src.runs {
			if _, err := s.Report(t.Context(), past); err != nil {
				t.Fatal(err)
			}
		}
		rep, err := s.Report(t.Context(), runOn(9, "e2e", "pull_request", "topic", 5))
		if err != nil || rep.Runs[0].Tests[0].Broken != want {
			t.Errorf("into %s: report = %+v, %v, want broken %v", base, rep, err, want)
		}
	}
}

func TestAPullRequestNobodyCouldLookUpIsAskedForAgain(t *testing.T) {
	t.Parallel()
	src := &hub{pullErr: errors.New("offline"), files: []string{"e2e/a.spec.ts"}, runs: []model.Run{runOn(1, "e2e", "push", "release", 1), runOn(2, "e2e", "push", "main", 2)}}
	src.rec = outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": model.E2EFailed}, 2: {"a": model.E2EPassed}, 9: {"a": model.E2EFailed}})
	s, _ := setup(t, &src.source, nil)
	s.cfg.Source = src
	run := runOn(9, "e2e", "pull_request", "topic", 5)
	if got, err := s.Compare(t.Context(), run); err != nil || got.BaseBranch != "main" || got.PullRequest != 0 || listed(got) != "a new, " {
		t.Errorf("without an answer = %+v, %v", got, err)
	}
	src.pullErr, src.pull = nil, model.RunPull{Number: 7, Base: "release"}
	for range 2 {
		got, err := s.Compare(t.Context(), run)
		if err != nil || got.BaseBranch != "release" || got.PullRequest != 7 || listed(got) != "a known, " || got.Runs[0].Changed.Count != 1 {
			t.Errorf("with an answer = %+v, %v", got, err)
		}
	}
	if n := src.times("pull request"); n != 2 {
		t.Errorf("asked %d times, want once for each comparison until there is an answer", n)
	}
}

func TestASlowAnswerIsKeptForTheNextRequest(t *testing.T) {
	t.Parallel()
	base, run := runOn(1, "e2e", "push", "release", 1), runOn(9, "e2e", "pull_request", "topic", 5)
	base.Conclusion, run.Conclusion = model.ConclusionFailure, model.ConclusionFailure
	src := &hub{runs: []model.Run{base, run}, files: []string{"a.spec.ts"}, takes: 30 * time.Millisecond}
	src.rec = outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": model.E2EPassed}, 9: {"a": model.E2EFailed}})
	s, _ := setup(t, &src.source, nil)
	s.cfg.Source = src
	ask := func() (model.E2EPullReport, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		return s.Pull(ctx, model.PRSummary{Repo: "o/r", Number: 7, Base: "release", HeadSHA: "sha9"})
	}
	got, err := ask()
	for range 100 {
		if err == nil && got.Reading+got.Looking == 0 {
			break
		}
		got, err = ask()
	}
	if err != nil || len(got.Runs) != 1 || listed(got.Runs[0]) != "a new, " || got.Runs[0].Runs[0].Changed.Count != 1 {
		t.Fatalf("after many short requests = %+v, %v", got, err)
	}
	for _, name := range []string{"runs of a commit", "default branch", "runs before", "jobs of 1", "jobs of 9", "files"} {
		if n := src.times(name); n != 1 {
			t.Errorf("%s: asked %d times, want once", name, n)
		}
	}
}

func TestASlowBaseAnswersNotReady(t *testing.T) {
	t.Parallel()
	src := &hub{runs: []model.Run{runOn(1, "e2e", "push", "main", 1)}}
	src.rec = outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": model.E2EPassed}, 9: {"a": model.E2EFailed}})
	s, _ := setup(t, &src.source, nil)
	s.cfg.Source = src
	run := runOn(9, "e2e", "pull_request", "topic", 5)
	if _, err := s.Report(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	src.hold = make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.Compare(ctx, run); !errors.Is(err, ErrReading) {
		t.Errorf("err = %v", err)
	}
	close(src.hold)
	if got, err := s.Compare(t.Context(), run); err != nil || listed(got) != "a new, " {
		t.Errorf("comparison = %+v, %v", got, err)
	}
}

func TestAGuessedDefaultBranchIsNotKept(t *testing.T) {
	t.Parallel()
	src := &hub{trunk: "develop", trunkErr: errors.New("offline"), pull: model.RunPull{Number: 7, Base: "develop"}}
	src.runs = []model.Run{runOn(1, "e2e", "push", "develop", 1), runOn(9, "e2e", "pull_request", "topic", 5)}
	src.rec = outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": model.E2EPassed}, 9: {"a": model.E2EFailed}})
	s, _ := setup(t, &src.source, nil)
	s.cfg.Source = src
	if _, err := s.Pull(t.Context(), model.PRSummary{Repo: "o/r", Number: 7, Base: "develop", HeadSHA: "sha9"}); err != nil {
		t.Fatal(err)
	}
	src.trunkErr = nil
	if got, err := s.Compare(t.Context(), src.runs[1]); err != nil || got.BaseBranch != "develop" || listed(got) != "a new, " {
		t.Errorf("comparison = %+v, %v", got, err)
	}
}

func TestARunOfTheDefaultBranchKeepsItsBaseInAPullRequest(t *testing.T) {
	t.Parallel()
	src := &hub{runs: []model.Run{runOn(1, "e2e", "push", "main", 1), runOn(9, "e2e", "push", "main", 5)}}
	src.rec = outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": model.E2EPassed}, 9: {"a": model.E2EFailed}})
	s, _ := setup(t, &src.source, nil)
	s.cfg.Source = src
	got, err := s.Pull(t.Context(), model.PRSummary{Repo: "o/r", Number: 7, Base: "release", HeadSHA: "sha9"})
	if err != nil || len(got.Runs) != 1 || got.Runs[0].BaseBranch != "main" || got.Runs[0].PullRequest != 0 || got.Runs[0].Runs[0].Base.RunID != 1 {
		t.Errorf("report = %+v, %v", got, err)
	}
}

func TestACancelledJobHidesTests(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		inBase bool
		run    model.Conclusion
		jobs   []model.Conclusion
	}{
		{true, model.ConclusionFailure, []model.Conclusion{model.ConclusionFailure, model.ConclusionCancelled}},
		{false, model.ConclusionFailure, []model.Conclusion{model.ConclusionFailure, model.ConclusionCancelled}},
		{true, model.ConclusionCancelled, []model.Conclusion{model.ConclusionSuccess}},
		{false, model.ConclusionCancelled, []model.Conclusion{model.ConclusionSuccess}},
	} {
		inBase := c.inBase
		base, run := runOn(1, "e2e", "push", "main", 1), runOn(9, "e2e", "pull_request", "topic", 5)
		hurt := &run
		if inBase {
			hurt = &base
		}
		hurt.Conclusion = c.run
		src := &hub{runs: []model.Run{base}}
		src.rec = outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": model.E2EPassed}, 9: {"a": model.E2EPassed, "b": model.E2EPassed}})
		s, _ := setup(t, &src.source, nil)
		full := *hurt
		for _, how := range c.jobs {
			full.Jobs = append(full.Jobs, model.Job{Conclusion: how})
		}
		s.cfg.Source = jobsOf{src, full}
		got, err := s.Compare(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		one, stopped := got.Runs[0], []string{model.E2EGapStopped}
		if (one.Added == nil) != inBase || (one.Removed == nil) == inBase || slices.Equal(one.Gaps, stopped) == inBase || slices.Equal(one.Base.Gaps, stopped) != inBase {
			t.Errorf("%+v: added %v removed %v gaps %v, of the base %v", c, one.Added, one.Removed, one.Gaps, one.Base.Gaps)
		}
	}
}

type jobsOf struct {
	*hub
	run model.Run
}

func (j jobsOf) GetRun(context.Context, string, int64, int) (model.Run, error) { return j.run, nil }

func (s *Service) beingRead() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.reading)
}

func TestAPullRequestShowsEachWorkflowWithBrowserTests(t *testing.T) {
	t.Parallel()
	at := func(run model.Run, sha string) model.Run {
		run.SHA = sha
		return run
	}
	going := at(runOn(23, "smoke", "pull_request", "topic", 5), "head")
	going.Status, going.Conclusion = model.StatusInProgress, ""
	skipped := at(runOn(24, "e2e skipped", "pull_request", "topic", 5), "head")
	skipped.Conclusion = model.ConclusionSkipped
	src := &hub{runs: []model.Run{
		runOn(1, "e2e", "push", "release", 1), runOn(2, "smoke", "push", "main", 1),
		at(runOn(20, "e2e", "push", "topic", 4), "head"), at(runOn(21, "e2e", "pull_request", "topic", 5), "head"), at(runOn(22, "lint", "pull_request", "topic", 5), "head"), going, skipped,
	}}
	src.rec = outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": model.E2EFailed}, 2: {"a": model.E2EPassed}, 20: {"a": model.E2EFailed}, 21: {"a": model.E2EPassed}})
	s, _ := setup(t, &src.source, nil)
	s.cfg.Source = src
	if _, err := s.Report(t.Context(), src.runs[1]); err != nil {
		t.Fatal(err)
	}
	got, err := s.Pull(t.Context(), model.PRSummary{Repo: "o/r", Number: 7, Base: "release", HeadSHA: "head"})
	if err != nil || len(got.Runs) != 2 || got.Reading+got.Looking+got.NotRead != 0 || got.SHA != "head" || got.Number != 7 {
		t.Fatalf("report = %+v, %v", got, err)
	}
	e2e, smoke := got.Runs[0], got.Runs[1]
	if e2e.RunID != 21 || e2e.BaseBranch != "release" || e2e.Runs[0].Failed.Fixed.Count != 1 {
		t.Errorf("the newest run of a workflow = %+v", e2e)
	}
	if smoke.RunID != 23 || !smoke.Running || len(smoke.Runs) != 0 {
		t.Errorf("a workflow that is still going = %+v", smoke)
	}
	if src.times("pull request") != 0 {
		t.Error("the pull request is known, nobody has to look for it")
	}

	for conclusion, listed := range map[model.Conclusion]int{model.ConclusionFailure: 1, model.ConclusionSuccess: 0} {
		died := at(runOn(25, "smoke", "pull_request", "topic", 7), string(conclusion))
		died.Conclusion = conclusion
		src.runs = append(src.runs, died)
		if got, err = s.Pull(t.Context(), model.PRSummary{Repo: "o/r", Number: 7, Base: "main", HeadSHA: string(conclusion)}); err != nil || len(got.Runs) != listed {
			t.Errorf("a known workflow that ended in %s without a report = %+v, %v", conclusion, got.Runs, err)
		}
	}

	src.hold = make(chan struct{})
	defer close(src.hold)
	src.runs = append(src.runs, at(runOn(30, "smoke", "pull_request", "topic", 6), "next"), at(runOn(31, "unit", "pull_request", "topic", 6), "next"), at(skipped, "next"))
	for i := range 10 {
		src.runs = append(src.runs, at(runOn(int64(40+i), fmt.Sprint("job ", i), "pull_request", "topic", 6), "next"))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	go func() {
		for ctx.Err() == nil && s.beingRead() < 1+guesses {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	if got, err = s.Pull(ctx, model.PRSummary{Repo: "o/r", Number: 7, Base: "main", HeadSHA: "next"}); err != nil || got.Reading != 1 || got.Looking != guesses || got.NotRead != 11-guesses || len(got.Runs) != 0 {
		t.Errorf("while the reports are read = %+v, %v", got, err)
	}
}
