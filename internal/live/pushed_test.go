package live

import (
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func steps(statuses ...model.Status) []model.Step {
	out := make([]model.Step, 0, len(statuses))
	for i, s := range statuses {
		out = append(out, model.Step{Number: i + 1, Status: s})
	}
	return out
}

func TestAJobOfAnEventKeepsWhatTheEventDoesNotSay(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	held := []model.Job{{ID: 1, Name: "first"}, {
		ID: 2, Name: "test", Status: model.StatusInProgress, CreatedAt: at, Labels: []string{"ubuntu-latest"}, OS: "linux", RunnerName: "r1", RunnerGroup: "g",
		TimeoutMinutes: 20, Needs: []string{"first"}, Steps: steps(model.StatusCompleted, model.StatusInProgress),
	}}
	got := mergeJob(held, model.Job{ID: 2, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess})
	want := held[1]
	want.Status, want.Conclusion = model.StatusCompleted, model.ConclusionSuccess
	if len(got) != 2 || !sameJobs(model.Run{Jobs: got}, model.Run{Jobs: []model.Job{held[0], want}}) {
		t.Fatalf("jobs = %+v\nwant %+v", got, want)
	}
	if held[1].Status != model.StatusInProgress {
		t.Fatal("the jobs that were held are changed in place")
	}
	if got := mergeJob(held, model.Job{ID: 3, Name: "new"}); len(got) != 3 || len(held) != 2 {
		t.Fatalf("a job nobody knew: %+v", got)
	}
}

func TestAnEventThatArrivesLateTakesNothingBack(t *testing.T) {
	t.Parallel()
	const (
		waits = model.StatusQueued
		runs  = model.StatusInProgress
		over  = model.StatusCompleted
	)
	for name, tc := range map[string]struct {
		held, in  model.Job
		status    model.Status
		stepsOver int
	}{
		"a start after the end":            {model.Job{Status: over, Steps: steps(over, over)}, model.Job{Status: runs, Steps: steps(over, runs)}, over, 2},
		"a wait after the start":           {model.Job{Status: runs, Steps: steps(over, runs)}, model.Job{Status: waits}, runs, 1},
		"fewer steps of a job that runs":   {model.Job{Status: runs, Steps: steps(over, over, runs)}, model.Job{Status: runs, Steps: steps(over, runs, waits)}, runs, 2},
		"more steps of a job that runs":    {model.Job{Status: runs, Steps: steps(over, runs, waits)}, model.Job{Status: runs, Steps: steps(over, over, runs)}, runs, 2},
		"the end with fewer steps":         {model.Job{Status: runs, Steps: steps(over, over, runs)}, model.Job{Status: over, Steps: steps(over)}, over, 1},
		"the end without steps":            {model.Job{Status: runs, Steps: steps(over, over, runs)}, model.Job{Status: over}, over, 2},
		"a job that waited and still does": {model.Job{Status: waits}, model.Job{Status: model.StatusWaiting}, model.StatusWaiting, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := laterJob(tc.held, tc.in)
			if done, _ := stepsDone(got); got.Status != tc.status || done != tc.stepsOver {
				t.Errorf("job = %q with %d steps over, want %q with %d", got.Status, done, tc.status, tc.stepsOver)
			}
		})
	}
}

func TestWhatAReadFindsGoesOnWithWhatEventsTold(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	job := func(id int64, s model.Status) model.Job { return model.Job{ID: id, Status: s} }
	run := func(attempt int, updated time.Duration, s model.Status, jobs ...model.Job) model.Run {
		return model.Run{RunRef: model.RunRef{ID: 7, Attempt: attempt}, Status: s, UpdatedAt: at.Add(updated), Jobs: jobs}
	}
	const (
		waits = model.StatusQueued
		runs  = model.StatusInProgress
		over  = model.StatusCompleted
	)
	for name, tc := range map[string]struct {
		read, told model.Run
		status     model.Status
		jobs       []model.Status
	}{
		"nothing was told":              {run(1, 0, runs, job(1, runs)), run(1, 0, runs), runs, []model.Status{runs}},
		"a job is over since":           {run(1, 0, runs, job(1, runs)), run(1, 0, runs, job(1, over)), runs, []model.Status{over}},
		"the read is further":           {run(1, 0, runs, job(1, over)), run(1, 0, runs, job(1, runs)), runs, []model.Status{over}},
		"a job the read did not list":   {run(1, 0, runs, job(1, over)), run(1, 0, runs, job(1, over), job(2, waits)), runs, []model.Status{over, waits}},
		"the run is over since":         {run(1, 0, runs, job(1, over)), run(1, time.Minute, over, job(1, over)), over, []model.Status{over}},
		"the run was over before":       {run(1, time.Minute, over, job(1, over)), run(1, 0, runs, job(1, over)), over, []model.Status{over}},
		"another attempt was told":      {run(2, 0, runs, job(9, waits)), run(1, time.Hour, over, job(1, over)), runs, []model.Status{waits}},
		"the run started, by its state": {run(1, 0, waits, job(1, waits)), run(1, 0, runs, job(1, waits)), runs, []model.Status{waits}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := forward(tc.read, tc.told)
			var jobs []model.Status
			for _, j := range got.Jobs {
				jobs = append(jobs, j.Status)
			}
			if got.Status != tc.status || got.Attempt != tc.read.Attempt || !slices.Equal(jobs, tc.jobs) {
				t.Errorf("run = %q attempt %d with jobs %q, want %q with %q", got.Status, got.Attempt, jobs, tc.status, tc.jobs)
			}
		})
	}
}
