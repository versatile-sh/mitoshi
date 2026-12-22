package e2estats

import (
	"cmp"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxCauses     = 25
	maxCauseTests = 20
	maxCauseText  = 2000
)

type causes struct {
	run      model.E2ERun
	broken   map[string]model.E2ETest
	attempts map[string][]model.E2EAttempt
	list     []model.E2ECause
}

// Causes returns why the failed and flaky tests of rep broke, each cause with the text of one failure from details, which has the tests with their attempts.
func Causes(rep model.E2ERunReport, details []model.E2ETestDetail) model.E2ECauses {
	all := []model.E2ECause{}
	for _, run := range rep.Runs {
		c := causes{run: run, broken: map[string]model.E2ETest{}, attempts: map[string][]model.E2EAttempt{}}
		for _, t := range run.Tests {
			if t.Outcome == model.E2EFailed || t.Outcome == model.E2EFlaky {
				c.broken[t.ID] = t
			}
		}
		for _, d := range details {
			if _, ok := c.broken[d.Test.ID]; ok && d.Framework == run.Framework {
				c.attempts[d.Test.ID] = d.Attempts
			}
		}
		all = append(all, c.find()...)
	}
	slices.SortStableFunc(all, func(a, b model.E2ECause) int {
		return cmp.Or(cmp.Compare(urgency(a), urgency(b)), cmp.Compare(b.Total, a.Total))
	})
	out := model.E2ECauses{Causes: all[:min(len(all), maxCauses)], Total: len(all)}
	for i := range out.Causes {
		tests := out.Causes[i].Tests
		out.Causes[i].Tests = tests[:min(len(tests), maxCauseTests)]
	}
	return out
}

func (c causes) find() []model.E2ECause {
	told := map[string]bool{}
	for _, g := range c.run.FailureGroups {
		var ids []string
		for _, id := range g.Tests {
			if _, ok := c.broken[id]; ok {
				told[id] = true
				ids = append(ids, id)
			}
		}
		c.add(g.ID, ids, c.textOf(g, ids))
	}
	var silent []string
	for _, t := range c.run.Tests {
		if t.Outcome == model.E2EFailed && !told[t.ID] {
			silent = append(silent, t.ID)
		}
	}
	c.add("", silent, model.E2EError{})
	return c.list
}

func (c *causes) add(id string, ids []string, text model.E2EError) {
	if len(ids) == 0 {
		return
	}
	tests := make([]model.E2ECauseTest, 0, len(ids))
	for _, id := range ids {
		t := c.broken[id]
		tests = append(tests, model.E2ECauseTest{
			E2ETestName: model.E2ETestName{ID: t.ID, Spec: t.Spec, Project: t.Project, TitlePath: t.TitlePath},
			Line:        t.Line, Outcome: t.Outcome, Failure: t.Failure, Broken: t.Broken, Quarantined: t.Quarantine.Holds(),
		})
	}
	slices.SortStableFunc(tests, func(a, b model.E2ECauseTest) int { return cmp.Compare(rankOf(a), rankOf(b)) })
	c.list = append(c.list, model.E2ECause{ID: id, Framework: c.run.Framework, Error: text, Total: len(ids), Tests: tests})
}

func (c causes) textOf(g model.E2EFailureGroup, ids []string) model.E2EError {
	for _, id := range ids {
		for _, a := range c.attempts[id] {
			if a.Fingerprint == g.ID && len(a.Errors) > 0 {
				return model.E2EError{Message: short(a.Errors[0].Message), Stack: short(a.Errors[0].Stack), Snippet: short(a.Errors[0].Snippet), File: a.Errors[0].File, Line: a.Errors[0].Line}
			}
		}
	}
	return model.E2EError{Message: short(g.Message)}
}

func short(text string) string { return textx.Clip(text, maxCauseText) }

func rankOf(t model.E2ECauseTest) int {
	switch {
	case t.Quarantined:
		return 4
	case t.Outcome != model.E2EFailed:
		return 3
	case t.Failure == model.E2EFailureNew:
		return 0
	case t.Failure == model.E2EFailureKnown:
		return 2
	}
	return 1
}

func urgency(c model.E2ECause) int { return min(rankOf(c.Tests[0]), 3) }
