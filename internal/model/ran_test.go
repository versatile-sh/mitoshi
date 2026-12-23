package model

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

var firstStart = time.Date(2026, 12, 22, 2, 8, 0, 0, time.UTC)

func after(s int) time.Time { return firstStart.Add(time.Duration(s) * time.Second) }

func moment(s int) *time.Time {
	at := after(s)
	return &at
}

func ranJob(id int64, name string, created, started, ended int, conclusion Conclusion) Job {
	return Job{
		ID: id, Name: name, Status: StatusCompleted, Conclusion: conclusion, RunnerName: "GitHub Actions 7",
		CreatedAt: after(created), StartedAt: moment(started), CompletedAt: moment(ended),
	}
}

func idleJob(id int64, name string, created, ended int, conclusion Conclusion) Job {
	return Job{ID: id, Name: name, Status: StatusCompleted, Conclusion: conclusion, CreatedAt: after(created), StartedAt: moment(created), CompletedAt: moment(ended)}
}

func attemptAt(n, started int, conclusion Conclusion, jobs ...Job) Run {
	r := Run{RunRef: RunRef{Repo: "o/r", ID: 7, Attempt: n}, Status: StatusCompleted, Conclusion: conclusion, CreatedAt: firstStart, StartedAt: moment(started), Jobs: jobs}
	r.MarkJobs()
	return r
}

func namesOf(jobs []Job) []string {
	out := []string{}
	for _, j := range jobs {
		out = append(out, j.Name)
	}
	return out
}

func TestAJobIsKeptWhenItEndedBeforeItsAttemptBegan(t *testing.T) {
	t.Parallel()
	const second = 300
	cases := map[string]struct {
		job  Job
		kept bool
	}{
		"it passed in the first attempt":                          {ranJob(1, "build", 302, 20, 40, ConclusionSuccess), true},
		"it failed in the first attempt and nobody ran it again":  {ranJob(1, "build", 302, 20, 40, ConclusionFailure), true},
		"it was skipped in the first attempt":                     {idleJob(1, "deploy", 302, 45, ConclusionSkipped), true},
		"it was stopped with the first attempt":                   {ranJob(1, "build", 302, 20, 290, ConclusionCancelled), true},
		"it ran again":                                            {ranJob(1, "build", 302, 310, 340, ConclusionSuccess), false},
		"it was skipped before and runs for the first time":       {ranJob(1, "deploy", 302, 345, 350, ConclusionSuccess), false},
		"it is skipped now":                                       {idleJob(1, "deploy", 302, 303, ConclusionSkipped), false},
		"it still runs":                                           {Job{ID: 1, Name: "build", Status: StatusInProgress, CreatedAt: after(302), StartedAt: moment(310)}, false},
		"it waits for a machine":                                  {Job{ID: 1, Name: "build", Status: StatusQueued, CreatedAt: after(302)}, false},
		"it ended in the second in which the new attempt started": {ranJob(1, "build", 302, 20, second, ConclusionSuccess), false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := attemptAt(2, second, ConclusionSuccess, c.job).Jobs[0].Kept; got != c.kept {
				t.Errorf("kept = %v in attempt 2, want %v", got, c.kept)
			}
			if first := attemptAt(1, 0, ConclusionSuccess, c.job); first.Jobs[0].Kept {
				t.Error("a first attempt keeps no job")
			}
		})
	}
}

func TestWithoutTheStartOfTheAttemptAKeptJobIsToldByAStartBeforeItsCreation(t *testing.T) {
	t.Parallel()
	r := Run{RunRef: RunRef{Attempt: 2}, Jobs: []Job{
		ranJob(1, "kept", 302, 20, 40, ConclusionSuccess),
		ranJob(2, "again", 302, 310, 340, ConclusionSuccess),
		idleJob(3, "skipped", 302, 45, ConclusionSkipped),
	}}
	r.MarkJobs()
	if got := namesOf(r.Ran()); !slices.Equal(got, []string{"again", "skipped"}) {
		t.Errorf("ran = %v", got)
	}
}

func TestAJobThatNeverGotAMachineDidNotStart(t *testing.T) {
	t.Parallel()
	told := ranJob(4, "from a check", 5, 5, 60, ConclusionSuccess)
	told.RunnerName = ""
	told.StartedAt = moment(6)
	stepped := idleJob(5, "with steps", 5, 60, ConclusionCancelled)
	stepped.Steps = []Step{{Number: 1, Name: "Set up job"}}
	r := attemptAt(1, 0, ConclusionCancelled,
		idleJob(1, "stopped while it waited", 5, 200, ConclusionCancelled), idleJob(2, "skipped", 5, 6, ConclusionSkipped),
		ranJob(3, "ran", 5, 5, 60, ConclusionSuccess), told, stepped)
	for i, started := range []bool{false, false, true, true, true} {
		if j := r.Jobs[i]; (j.StartedAt != nil) != started {
			t.Errorf("%s: started = %v, want %v", j.Name, j.StartedAt, started)
		}
	}
}

func TestMarkingJobsTellsWhetherAFigureChanged(t *testing.T) {
	t.Parallel()
	kept, stopped, skipped := ranJob(1, "a", 302, 20, 40, ConclusionSuccess), idleJob(2, "b", 302, 400, ConclusionCancelled), idleJob(3, "c", 302, 303, ConclusionSkipped)
	for name, c := range map[string]struct {
		jobs []Job
		want bool
	}{
		"a job of an earlier attempt": {[]Job{kept}, true},
		"a job that never ran":        {[]Job{stopped}, true},
		"a skipped job":               {[]Job{skipped}, false},
		"a job that ran":              {[]Job{ranJob(4, "d", 302, 310, 330, ConclusionSuccess)}, false},
	} {
		r := Run{RunRef: RunRef{Attempt: 2}, StartedAt: moment(300), Jobs: c.jobs}
		if got := r.MarkJobs(); got != c.want {
			t.Errorf("%s: changed = %v, want %v", name, got, c.want)
		}
		if r.MarkJobs() {
			t.Errorf("%s: marking twice changes something", name)
		}
	}
}

func TestEveryExecutionOfAJobIsThereOnce(t *testing.T) {
	t.Parallel()
	first := attemptAt(1, 0, ConclusionFailure,
		ranJob(1, "build", 2, 10, 60, ConclusionSuccess), ranJob(2, "test", 2, 60, 200, ConclusionFailure), idleJob(3, "deploy", 200, 201, ConclusionSkipped))
	second := attemptAt(2, 300, ConclusionFailure,
		ranJob(11, "build", 302, 10, 60, ConclusionSuccess), ranJob(12, "test", 302, 310, 450, ConclusionFailure), idleJob(13, "deploy", 450, 451, ConclusionSkipped))
	third := attemptAt(3, 600, ConclusionSuccess,
		ranJob(21, "build", 602, 10, 60, ConclusionSuccess), ranJob(22, "test", 602, 610, 740, ConclusionSuccess), ranJob(23, "deploy", 740, 745, 760, ConclusionSuccess))
	told := func(r Run) (out []string) {
		for _, a := range r.Attempts() {
			out = append(out, fmt.Sprintf("%d%s %v", a.Attempt, a.Conclusion, namesOf(a.Jobs)))
		}
		return out
	}
	with := func(r Run, earlier ...Run) Run {
		r.Earlier = earlier
		return r
	}
	for name, c := range map[string]struct {
		run  Run
		want []string
		jobs int
	}{
		"one attempt": {first, []string{"1failure [build test deploy]"}, 3},
		"all attempts are known": {with(third, first, second), []string{
			"1failure [build test deploy]", "2failure [test deploy]", "3success [test deploy]",
		}, 7},
		"the first attempt is not known": {with(third, second), []string{"0 [build]", "2failure [test deploy]", "3success [test deploy]"}, 5},
		"no earlier attempt is known":    {third, []string{"0 [build]", "3success [test deploy]"}, 3},
	} {
		if got := told(c.run); !slices.Equal(got, c.want) {
			t.Errorf("%s: attempts = %q, want %q", name, got, c.want)
		}
		if got := c.run.Executions(); len(got) != c.jobs || slices.ContainsFunc(got, func(j Job) bool { return j.Kept }) {
			t.Errorf("%s: executions = %v", name, namesOf(got))
		}
	}
	if len(third.Jobs) != 3 || !third.Jobs[0].Kept {
		t.Error("asking for the attempts changed the run")
	}
}

func TestTheAttemptsBeforeAreNamedOldestFirst(t *testing.T) {
	t.Parallel()
	for attempt, want := range map[int][]int{0: nil, 1: nil, 3: {1, 2}, 14: {4, 5, 6, 7, 8, 9, 10, 11, 12, 13}} {
		var got []int
		for _, ref := range (RunRef{Repo: "o/r", ID: 7, Attempt: attempt}).Before() {
			got = append(got, ref.Attempt)
			if ref.Repo != "o/r" || ref.ID != 7 {
				t.Errorf("before attempt %d: %+v is another run", attempt, ref)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("before attempt %d: %v, want %v", attempt, got, want)
		}
	}
}

type attemptSource struct {
	Source
	broken int
}

func (s attemptSource) GetRun(_ context.Context, repo string, id int64, attempt int) (Run, error) {
	if attempt == s.broken {
		return Run{}, errors.New("gone")
	}
	return Run{RunRef: RunRef{Repo: repo, ID: id, Attempt: attempt}}, nil
}

func TestAnAttemptThatCannotBeReadIsLeftOut(t *testing.T) {
	t.Parallel()
	var got []int
	for _, r := range AttemptsBefore(t.Context(), attemptSource{broken: 2}, RunRef{Repo: "o/r", ID: 7, Attempt: 4}) {
		got = append(got, r.Attempt)
	}
	if !slices.Equal(got, []int{1, 3}) {
		t.Errorf("attempts = %v, want 1 and 3", got)
	}
}
