package diag

import (
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// FlakyInput is what MarkFlaky compares: the failures of one attempt against later attempts of the same run and earlier runs of the same commit.
// AttemptFailures and KnownRuns are optional diagnoses of other attempts and runs that refine the verdict.
type FlakyInput struct {
	Run             model.Run
	Failures        []model.Failure
	Attempts        []model.Run
	AttemptFailures map[int][]model.Failure
	History         []model.Run
	KnownRuns       map[int64][]model.Failure
}

func jobByName(r model.Run, name string) (model.Job, bool) {
	var found model.Job
	ok := false
	for _, j := range r.Jobs {
		if j.Name == name && (!ok || j.ID > found.ID) {
			found, ok = j, true
		}
	}
	return found, ok
}

func jobByID(r model.Run, id int64) (model.Job, bool) {
	for _, j := range r.Jobs {
		if j.ID == id {
			return j, true
		}
	}
	return model.Job{}, false
}

func passedLater(in FlakyInput, name string, f model.Failure) bool {
	for _, a := range in.Attempts {
		if a.ID != in.Run.ID || a.Attempt <= in.Run.Attempt {
			continue
		}
		j, ok := jobByName(a, name)
		if !ok {
			continue
		}
		if j.Conclusion == model.ConclusionSuccess {
			return true
		}
		later, known := in.AttemptFailures[a.Attempt]
		if !known || !isFailed(j.Conclusion) {
			continue
		}
		seen, any := false, false
		for _, lf := range later {
			if lf.JobID != j.ID {
				continue
			}
			any = true
			if Key(lf) == Key(f) {
				seen = true
			}
		}
		if any && !seen {
			return true
		}
	}
	return false
}

func passedOnSameSHA(in FlakyInput, name string) bool {
	if in.Run.SHA == "" {
		return false
	}
	for _, h := range in.History {
		if h.SHA != in.Run.SHA || (h.ID == in.Run.ID && h.Attempt == in.Run.Attempt) {
			continue
		}
		if in.Run.Workflow != "" && h.Workflow != "" && h.Workflow != in.Run.Workflow {
			continue
		}
		if j, ok := jobByName(h, name); ok && j.Conclusion == model.ConclusionSuccess {
			return true
		}
	}
	return false
}

func firstSeen(in FlakyInput, f model.Failure) int64 {
	var first int64
	for id, fs := range in.KnownRuns {
		for _, k := range fs {
			if Key(k) == Key(f) && (first == 0 || id < first) {
				first = id
			}
		}
	}
	return first
}

// MarkFlaky returns the failures with Flaky set when the same job passed in a later attempt of the run or on the same commit in history, and FirstSeenRun when known runs show it earlier.
// A later attempt that failed counts as a pass only when its own failures are given and lack this one.
func MarkFlaky(in FlakyInput) []model.Failure {
	out := make([]model.Failure, len(in.Failures))
	copy(out, in.Failures)
	for i := range out {
		f := &out[i]
		if f.FirstSeenRun == 0 {
			f.FirstSeenRun = firstSeen(in, *f)
		}
		if f.Kind == model.FailCancelled {
			continue
		}
		j, ok := jobByID(in.Run, f.JobID)
		if !ok {
			continue
		}
		if passedLater(in, j.Name, *f) || passedOnSameSHA(in, j.Name) {
			f.Flaky = true
			if !strings.Contains(f.Hint, "flaky") {
				f.Hint += " The job passed when the same commit ran again, so this is flaky: repeat the test until it fails (`-count=20`, or what your test tool has for that), correct the timing or the order it depends on, and put it in quarantine only with an issue."
			}
		}
	}
	return out
}
