package model

import (
	"context"
	"slices"
	"sync"
	"time"
)

const mostEarlier = 10

// Before names the attempts before this one, oldest first; of a run that was started very often only the last ten.
func (r RunRef) Before() []RunRef {
	var out []RunRef
	for n := max(1, r.Attempt-mostEarlier); n < r.Attempt; n++ {
		b := r
		b.Attempt = n
		out = append(out, b)
	}
	return out
}

// AttemptsBefore reads the attempts before r from src at the same time, oldest first; one that cannot be read is left out.
func AttemptsBefore(ctx context.Context, src Source, r RunRef) []Run {
	refs := r.Before()
	read := make([]Run, len(refs))
	var wg sync.WaitGroup
	for i, ref := range refs {
		wg.Go(func() {
			if got, err := src.GetRun(ctx, ref.Repo, ref.ID, ref.Attempt); err == nil && got.Attempt == ref.Attempt {
				read[i] = got
			}
		})
	}
	wg.Wait()
	return slices.DeleteFunc(read, func(r Run) bool { return r.Attempt == 0 })
}

// MarkJobs sets Kept on the jobs that only an earlier attempt ran and takes the start from those that never got a machine; it reports whether a figure of the run changes by that.
// GitHub lists every job of a run again in each attempt: a job that ended before its attempt began did not run in it.
func (r *Run) MarkJobs() bool {
	changed := false
	for i := range r.Jobs {
		j := &r.Jobs[i]
		if kept := r.keeps(*j); kept != j.Kept {
			j.Kept, changed = kept, true
		}
		if j.neverHadMachine() {
			j.StartedAt, changed = nil, changed || j.Conclusion != ConclusionSkipped
		}
	}
	return changed
}

func (r Run) keeps(j Job) bool {
	switch {
	case r.Attempt < 2 || j.CompletedAt == nil:
		return false
	case r.StartedAt != nil && !r.StartedAt.IsZero():
		return j.CompletedAt.Before(*r.StartedAt)
	}
	return j.RunnerName != "" && j.StartedAt != nil && j.StartedAt.Before(j.CreatedAt)
}

func (j Job) neverHadMachine() bool {
	return j.Status == StatusCompleted && j.StartedAt != nil && j.StartedAt.Equal(j.CreatedAt) && j.RunnerName == "" && len(j.Steps) == 0
}

func without[T any](all []T, kept func(T) bool) []T {
	if !slices.ContainsFunc(all, kept) {
		return all
	}
	return slices.DeleteFunc(slices.Clone(all), kept)
}

// Ran is the jobs of the attempt itself, without those that only an earlier one ran.
func (r Run) Ran() []Job { return without(r.Jobs, func(j Job) bool { return j.Kept }) }

// Partial reports whether this attempt ran only some of the jobs of the run, so that its duration is not how long the run takes.
func (r Run) Partial() bool { return slices.ContainsFunc(r.Jobs, func(j Job) bool { return j.Kept }) }

// Ran is the jobs of the attempt itself, without those that only an earlier one ran.
func (v RunView) Ran() []JobView { return without(v.Jobs, func(j JobView) bool { return j.Kept }) }

// Attempts is the attempts of the run that are known, oldest first, each with the jobs it ran itself.
// The jobs that are listed again and that none of them ran stand first, in an attempt 0 without a conclusion.
func (r Run) Attempts() []Run {
	if r.Attempt < 2 && len(r.Earlier) == 0 {
		return []Run{r}
	}
	known := append(slices.Clone(r.Earlier), r)
	told := map[execution]bool{}
	for _, a := range known {
		for _, j := range a.Ran() {
			told[executionOf(j)] = true
		}
	}
	missing := r
	missing.Attempt, missing.Conclusion, missing.StartedAt, missing.CompletedAt, missing.Earlier, missing.Jobs = 0, "", nil, nil, nil, nil
	for i := range known {
		for _, j := range known[i].Jobs {
			if key := executionOf(j); j.Kept && !told[key] {
				told[key], j.Kept = true, false
				missing.Jobs = append(missing.Jobs, j)
			}
		}
		known[i].Jobs, known[i].Earlier = known[i].Ran(), nil
	}
	if len(missing.Jobs) == 0 {
		return known
	}
	return slices.Insert(known, 0, missing)
}

// Executions lists each job as often as it ran in the attempts that are known: a job that ran once is there once, whichever attempts list it.
func (r Run) Executions() []Job {
	attempts := r.Attempts()
	if len(attempts) == 1 {
		return attempts[0].Jobs
	}
	var out []Job
	for _, a := range attempts {
		out = append(out, a.Jobs...)
	}
	return out
}

type execution struct {
	name string
	end  time.Time
}

func executionOf(j Job) execution {
	e := execution{name: j.Name}
	if j.CompletedAt != nil {
		e.end = j.CompletedAt.UTC()
	}
	return e
}
