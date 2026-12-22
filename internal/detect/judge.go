package detect

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const failedProgram = "fix_external_detector"

// Flags reports whether f says that something stands out: PAR002 and a cost within its budget only describe a run, and a program that failed says nothing about it.
func Flags(f model.Finding) bool {
	switch {
	case f.Detector == "PAR002", f.Action.Kind == failedProgram:
		return false
	case f.Detector == "CST001":
		return f.Severity != model.SeverityInfo
	}
	return true
}

// Repeats reports whether d judges a run from its jobs, samples and earlier runs alone, so that it can judge a stored one again.
func Repeats(d model.Detector) bool {
	_, program := d.(*External)
	return !program && len(d.Needs()) > 0
}

// Judge returns what stands out in a run for d; ok is false when the run does not hold what d needs, so that d says nothing about it.
func Judge(in model.Input, d model.Detector) (flagged []model.Finding, ok bool) {
	in.Config, in.Now = Resolve(in.Config), Clock(in)
	if missingInput(in, d) != "" || slices.Contains(d.Needs(), "history") && len(comparableRuns(in)) < regMinHistory {
		return nil, false
	}
	return slices.DeleteFunc(d.Detect(in), func(f model.Finding) bool { return !Flags(f) }), true
}
