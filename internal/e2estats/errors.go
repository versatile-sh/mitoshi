package e2estats

import (
	"cmp"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type sightings struct {
	runs        map[runKey]bool
	first, last time.Time
	run         model.E2EErrorRun
}

func (s *sightings) add(r model.E2ERunSummary) {
	if s.runs == nil {
		s.runs = map[runKey]bool{}
	}
	s.runs[runKey{r.RunID, r.RunAttempt}] = true
	if s.first.IsZero() || r.At.Before(s.first) {
		s.first = r.At
	}
	if s.last.IsZero() || r.At.After(s.last) {
		s.last = r.At
		s.run = model.E2EErrorRun{RunID: r.RunID, RunAttempt: r.RunAttempt, RunNumber: r.RunNumber, Workflow: r.Workflow, Branch: r.Branch, SHA: r.SHA}
	}
}

// Errors groups the failures of the runs of one repository, newest first, by their cause.
func Errors(repo string, runs []model.E2ERunFailures) []model.E2EErrorStat {
	type cause struct {
		stat  model.E2EErrorStat
		seen  sightings
		tests map[string]bool
	}
	index := map[string]*cause{}
	for _, r := range runs {
		for _, g := range r.Groups {
			c := index[g.ID]
			if c == nil {
				c = &cause{stat: model.E2EErrorStat{Repo: repo, ID: g.ID, Rule: g.Rule, Message: g.Message}, tests: map[string]bool{}}
				index[g.ID] = c
			}
			c.seen.add(r.Run)
			c.stat.Count += g.Count
			if g.DurationMS != nil {
				c.stat.DurationMS = ptr(orZero(c.stat.DurationMS) + *g.DurationMS)
			}
			if !slices.Contains(c.stat.Frameworks, r.Run.Framework) {
				c.stat.Frameworks = append(c.stat.Frameworks, r.Run.Framework)
			}
			for _, id := range g.Tests {
				c.tests[id] = true
			}
		}
	}
	out := make([]model.E2EErrorStat, 0, len(index))
	for _, c := range index {
		slices.Sort(c.stat.Frameworks)
		c.stat.Tests, c.stat.Runs = len(c.tests), len(c.seen.runs)
		c.stat.FirstAt, c.stat.LastAt, c.stat.Last = c.seen.first, c.seen.last, c.seen.run
		out = append(out, c.stat)
	}
	SortErrors(out)
	return out
}

// SortErrors puts the most frequent error first, then the one in more runs, then the one seen last.
func SortErrors(list []model.E2EErrorStat) {
	slices.SortFunc(list, func(a, b model.E2EErrorStat) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(b.Runs, a.Runs), b.LastAt.Compare(a.LastAt), cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.ID, b.ID))
	})
}

// ErrorTests lists the tests one error hit in the runs of one repository, newest first; the test it hit in most runs comes first.
func ErrorTests(runs []model.E2ERunFailures, id string) []model.E2EErrorTest {
	type hit struct {
		test model.E2EErrorTest
		seen sightings
	}
	index := map[string]*hit{}
	for _, r := range runs {
		i := slices.IndexFunc(r.Groups, func(g model.E2EFailureGroup) bool { return g.ID == id })
		if i < 0 {
			continue
		}
		names := make(map[string]model.E2ETestName, len(r.Tests))
		for _, t := range r.Tests {
			names[t.ID] = t
		}
		for _, test := range r.Groups[i].Tests {
			h := index[test]
			if h == nil {
				h = &hit{test: model.E2EErrorTest{E2ETestName: model.E2ETestName{ID: test, TitlePath: []string{}}, Framework: r.Run.Framework}}
				index[test] = h
			}
			h.seen.add(r.Run)
			if name, ok := names[test]; ok && len(h.test.TitlePath) == 0 {
				h.test.E2ETestName = name
			}
		}
	}
	out := make([]model.E2EErrorTest, 0, len(index))
	for _, h := range index {
		h.test.Runs, h.test.FirstAt, h.test.LastAt, h.test.Last = len(h.seen.runs), h.seen.first, h.seen.last, h.seen.run
		out = append(out, h.test)
	}
	slices.SortFunc(out, func(a, b model.E2EErrorTest) int {
		return cmp.Or(cmp.Compare(b.Runs, a.Runs), b.LastAt.Compare(a.LastAt), cmp.Compare(a.Spec, b.Spec), slices.Compare(a.TitlePath, b.TitlePath), cmp.Compare(a.Project, b.Project), cmp.Compare(a.ID, b.ID))
	})
	return out
}
