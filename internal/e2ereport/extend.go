package e2ereport

import (
	"cmp"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Extend adds what the reader of an extension found in the file called part, as a report of a tool with the name of that extension.
func (a *Artifact) Extend(part string, cases []model.TestCase) {
	if len(cases) == 0 {
		return
	}
	out := &Report{Framework: line(strings.TrimPrefix(cases[0].Source, model.SourceExtension)), Source: model.E2ESourceExtension, Part: part}
	u := newUnit(out, newRoom())
	for _, c := range cases {
		u.add(extendedCase(c))
	}
	u.finish()
	for _, n := range out.Notes {
		a.note(n.Reason, n.Count)
	}
	out.Notes = nil
	if len(out.Tests) > 0 {
		a.Reports = append(a.Reports, out)
	}
}

func extendedCase(c model.TestCase) unitCase {
	file := slashes(c.File)
	u := unitCase{spec: cmp.Or(strings.TrimPrefix(file, workspaceOf(file)), c.Suite), project: c.Project, status: model.E2EAttemptPassed}
	if file != "" && c.Suite != "" && slashes(c.Suite) != file {
		u.titles = strings.Split(c.Suite, titleSep)
	}
	u.titles = append(u.titles, strings.Split(c.Name, titleSep)...)
	if c.DurationS > 0 {
		u.took = ptr(millis(c.DurationS * 1000))
	}
	switch {
	case c.Failing():
		u.status, u.faults = model.E2EAttemptFailed, faults(unitFault(c.Message))
	case c.Status == model.TestSkipped:
		u.status = model.E2EAttemptSkipped
	case c.Flaky:
		u.before = []unitTry{{}}
	}
	return u
}
