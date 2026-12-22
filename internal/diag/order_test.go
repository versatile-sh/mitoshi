package diag

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type jobOption func(*model.Job)

func needing(needs ...string) jobOption { return func(j *model.Job) { j.Needs = needs } }

func ended(c model.Conclusion) jobOption { return func(j *model.Job) { j.Conclusion = c } }

func grouped(name string) jobOption { return func(j *model.Job) { j.Group = name } }

func broken(steps ...int) jobOption {
	return func(j *model.Job) {
		for n := 1; n <= 12; n++ {
			c := model.ConclusionSuccess
			if slices.Contains(steps, n) {
				c = model.ConclusionFailure
			}
			j.Steps = append(j.Steps, step(n, "step", c))
		}
	}
}

func between(from, to time.Duration) jobOption {
	return func(j *model.Job) {
		done := t0.Add(to)
		j.CreatedAt, j.CompletedAt = t0.Add(from), &done
	}
}

func jobOf(id int64, name string, opts ...jobOption) model.Job {
	j := model.Job{ID: id, Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}
	for _, o := range opts {
		o(&j)
	}
	return j
}

func failureAt(id string, job int64, kind string, step int) model.Failure {
	return model.Failure{ID: id, JobID: job, Kind: kind, StepNumber: step, Title: id}
}

func order(run model.Run, fs ...model.Failure) string {
	var ids []string
	for _, f := range Order(run, fs) {
		ids = append(ids, f.ID)
	}
	return strings.Join(ids, " ")
}

func TestOrderFollowsTheNeedsOfTheJobs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		jobs []model.Job
		fs   []model.Failure
		want string
	}{
		{
			name: "a job that needs a failed job comes after it, whatever its kind",
			jobs: []model.Job{jobOf(1, "deploy", needing("build")), jobOf(2, "build")},
			fs:   []model.Failure{failureAt("missing", 1, model.FailInfra, 1), failureAt("generic", 2, model.FailUnknown, 1)},
			want: "generic missing",
		},
		{
			name: "a chain keeps its order",
			jobs: []model.Job{jobOf(1, "c", needing("b")), jobOf(2, "b", needing("a")), jobOf(3, "a")},
			fs:   []model.Failure{failureAt("c", 1, model.FailTest, 1), failureAt("b", 2, model.FailTest, 1), failureAt("a", 3, model.FailTest, 1)},
			want: "a b c",
		},
		{
			name: "a need is seen through the jobs that were skipped between",
			jobs: []model.Job{jobOf(1, "report", needing("test")), jobOf(2, "test", needing("build"), ended(model.ConclusionSkipped)), jobOf(3, "build")},
			fs:   []model.Failure{failureAt("report", 1, model.FailBuild, 1), failureAt("build", 3, model.FailUnknown, 1)},
			want: "build report",
		},
		{
			name: "a matrix is needed by its id",
			jobs: []model.Job{jobOf(1, "check", needing("test")), jobOf(2, "test (linux, 1)", grouped("test (linux)"))},
			fs:   []model.Failure{failureAt("check", 1, model.FailBuild, 1), failureAt("leg", 2, model.FailLint, 1)},
			want: "leg check",
		},
		{
			name: "needs that name each other end",
			jobs: []model.Job{jobOf(1, "a", needing("b")), jobOf(2, "b", needing("a"))},
			fs:   []model.Failure{failureAt("a", 1, model.FailTest, 1), failureAt("b", 2, model.FailTest, 1)},
			want: "b a",
		},
		{
			name: "without needs a job made after a failure comes after it",
			jobs: []model.Job{jobOf(1, "late", between(5*time.Minute, 6*time.Minute)), jobOf(2, "early", between(0, 5*time.Minute))},
			fs:   []model.Failure{failureAt("late", 1, model.FailBuild, 1), failureAt("early", 2, model.FailUnknown, 1)},
			want: "early late",
		},
		{
			name: "without needs jobs that ran side by side go by their kind",
			jobs: []model.Job{jobOf(1, "unit", between(0, time.Minute)), jobOf(2, "build", between(0, 2*time.Minute))},
			fs:   []model.Failure{failureAt("unit", 1, model.FailUnknown, 1), failureAt("build", 2, model.FailBuild, 1)},
			want: "build unit",
		},
		{
			name: "a step that ran after another one had broken comes after it",
			jobs: []model.Job{jobOf(1, "lint", broken(4, 9))},
			fs:   []model.Failure{failureAt("upload", 1, model.FailInfra, 9), failureAt("lint", 1, model.FailLint, 4)},
			want: "lint upload",
		},
		{
			name: "what broke by itself leads flaky failures, cancelled jobs and gates",
			jobs: []model.Job{jobOf(1, "a"), jobOf(2, "b"), jobOf(3, "c", ended(model.ConclusionCancelled)), jobOf(4, "ci-ok")},
			fs: []model.Failure{
				failureAt("gate", 4, model.FailGate, 1), failureAt("cancelled", 3, model.FailCancelled, 0),
				{ID: "flaky", JobID: 2, Kind: model.FailInfra, Flaky: true}, failureAt("solid", 1, model.FailUnknown, 1),
			},
			want: "solid flaky cancelled gate",
		},
		{
			name: "a failure of several jobs stands where the first of them does",
			jobs: []model.Job{jobOf(1, "deploy", needing("build")), jobOf(2, "build"), jobOf(3, "docs")},
			fs:   []model.Failure{failureAt("build", 2, model.FailLint, 1), {ID: "both", JobID: 1, JobIDs: []int64{1, 3}, Kind: model.FailBuild}},
			want: "both build",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := order(model.Run{Jobs: tc.jobs}, tc.fs...); got != tc.want {
				t.Errorf("order = %q, want %q", got, tc.want)
			}
		})
	}
}

func shardedRun() (model.Run, []model.Failure) {
	gate := "The plan and every shard succeeded"
	check := func(id int64, name string, needs ...string) model.Job {
		j := jobOf(id, name, needing(needs...), broken(2, 9))
		j.Steps[1].Name = gate
		return j
	}
	run := model.Run{Jobs: []model.Job{
		jobOf(1, "plan", ended(model.ConclusionSuccess)),
		jobOf(2, "test (1)", grouped("test"), needing("plan"), ended(model.ConclusionCancelled)),
		jobOf(3, "race (2)", grouped("race"), needing("plan"), ended(model.ConclusionCancelled)),
		jobOf(4, "windows (0)", grouped("windows"), needing("plan")),
		check(5, "test-check", "plan", "test"),
		check(6, "race-check", "plan", "race"),
		check(7, "windows-check", "plan", "windows"),
	}}
	generic := func(job int64) model.Failure {
		return model.Failure{ID: "g" + string(rune('0'+job)), JobID: job, StepNumber: 2, Kind: model.FailUnknown, Title: "Step \"" + gate + "\" failed with exit code 1"}
	}
	missing := func(job int64) model.Failure {
		return model.Failure{ID: "m" + string(rune('0'+job)), JobID: job, StepNumber: 9, Kind: model.FailDependency, Tool: "shell", Title: "Command not found: vtc"}
	}
	return run, []model.Failure{
		missing(5), generic(5), missing(6), generic(6), missing(7), generic(7),
		{ID: "shard", JobID: 4, StepNumber: 7, Kind: model.FailUnknown, Title: "Step \"Run shard 0\" failed with exit code 1"},
		{ID: "slow", JobID: 2, StepNumber: 8, Kind: model.FailTimeout, Title: "Job exceeded its time limit"},
		{ID: "slow race", JobID: 3, StepNumber: 7, Kind: model.FailTimeout, Title: "Job exceeded its time limit"},
	}
}

func TestRefineStartsWithTheRootAndLinksWhatCameAfterIt(t *testing.T) {
	t.Parallel()
	run, raw := shardedRun()
	got := Refine(RefineInput{Run: run, Failures: raw})
	var titles []string
	for _, f := range got {
		titles = append(titles, f.Title)
	}
	want := []string{
		"Job exceeded its time limit", "Job exceeded its time limit", "Step \"Run shard 0\" failed with exit code 1",
		"Command not found: vtc", "Gate failed because test, race, windows failed",
	}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles = %q", titles)
	}
	roots := []string{"slow", "slow race", "shard"}
	for _, f := range got[3:] {
		up := slices.Clone(f.Upstream)
		slices.Sort(up)
		slices.Sort(roots)
		if !slices.Equal(up, roots) {
			t.Errorf("%q came after %q, want %q", f.Title, f.Upstream, roots)
		}
	}
	for _, f := range got[:3] {
		if f.Upstream != nil {
			t.Errorf("root %q came after %q", f.Title, f.Upstream)
		}
	}
}

func TestRefineLinksALaterStepToTheOneThatBroke(t *testing.T) {
	t.Parallel()
	run := model.Run{Jobs: []model.Job{jobOf(1, "lint", broken(4, 9))}}
	got := Refine(RefineInput{Run: run, Failures: []model.Failure{failureAt("upload", 1, model.FailInfra, 9), failureAt("lint", 1, model.FailLint, 4)}})
	if len(got) != 2 || got[0].ID != "lint" || got[0].Upstream != nil || !slices.Equal(got[1].Upstream, []string{"lint"}) {
		t.Fatalf("got %+v", got)
	}
}

func TestRefineDoesNotBlameAJobTheGateDoesNotNeed(t *testing.T) {
	t.Parallel()
	docs, ok, g := mergeJob(1, "docs"), mergeJob(2, "build"), gateJob(3, "ci-ok", "build")
	ok.Conclusion = model.ConclusionSuccess
	raw := append(diagnoseFixture(t, docs, "exit127.log"), diagnoseFixture(t, g, "gate.log")...)
	for _, f := range Refine(RefineInput{Run: model.Run{Jobs: []model.Job{docs, ok, g}}, Failures: raw}) {
		if f.Kind == model.FailGate || f.Upstream != nil {
			t.Errorf("the gate blames %q: %q", f.Upstream, f.Title)
		}
	}
}
