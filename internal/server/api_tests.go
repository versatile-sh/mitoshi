package server

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	testsRunsTotal = 40
	testsTopN      = 20
)

type testReportSource interface {
	RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error)
}

func (s *Server) testSource(repo string) (testReportSource, bool) {
	src := s.deps.Source
	if m, ok := src.(sourceMux); ok {
		src = m.pick(repo)
	}
	t, ok := src.(testReportSource)
	return t, ok
}

func (m sourceMux) RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error) {
	t, ok := m.pick(repo).(testReportSource)
	if !ok {
		return model.RunTests{Cases: []model.TestCase{}}, nil
	}
	return t.RunTests(ctx, repo, runID, globs)
}

func (r *rotating) RunTests(ctx context.Context, repo string, runID int64, globs []string) (model.RunTests, error) {
	src, _, err := r.get(ctx)
	if err != nil {
		return model.RunTests{}, err
	}
	return src.RunTests(ctx, repo, runID, globs)
}

type runTests struct {
	run   model.Run
	tests model.RunTests
}

func (s *Server) handleTests(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	ref, workflow := q.Get("ref"), q.Get("workflow")
	if ref != "" && !model.ValidRefClass(ref) {
		writeProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return
	}
	var repos []string
	if one := q.Get("repo"); one != "" {
		if !s.canDo(r, one, ActionReadRuns) {
			writeProblem(w, r, http.StatusNotFound, "not found")
			return
		}
		repos = []string{one}
	} else {
		for _, repo := range s.configReposIn(org) {
			if s.canDo(r, repo, ActionReadRuns) {
				repos = append(repos, repo)
			}
		}
	}
	refs, truncated := s.statsTargets(repos, since, until, ref, workflow)
	if len(refs) > testsRunsTotal {
		refs, truncated = refs[:testsRunsTotal], true
	}
	globs := s.opt.Actions.TestArtifactGlobs()
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	results, failed := s.scanTests(actx, refs, globs)
	rep := buildTests(results)
	rep.Coverage.RunsConsidered = len(refs)
	rep.Coverage.RunsFailed = failed
	rep.Coverage.Truncated = truncated
	rep.Coverage.Globs = globs
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) scanTests(ctx context.Context, refs []scanRef, globs []string) (out []runTests, failed int) {
	results := make([]*runTests, len(refs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, findingsWorkers)
	for i := range refs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			run := model.Run{RunRef: refs[i].rs.RunRef, Workflow: refs[i].rs.Workflow}
			src, ok := s.testSource(refs[i].repo)
			if !ok {
				results[i] = &runTests{run: run, tests: model.RunTests{Cases: []model.TestCase{}}}
				return
			}
			if v, err := s.deps.Hub.View(ctx, refs[i].repo, refs[i].rs.ID, refs[i].rs.Attempt); err == nil {
				run = v.Run
			}
			t, err := src.RunTests(ctx, refs[i].repo, refs[i].rs.ID, globs)
			if err != nil {
				return
			}
			results[i] = &runTests{run: run, tests: t}
		}()
	}
	wg.Wait()
	for _, r := range results {
		if r == nil {
			failed++
			continue
		}
		out = append(out, *r)
	}
	return out, failed
}

type testStatKey struct{ repo, workflow, suite, name, file string }

type testAcc struct {
	stat      model.TestStat
	durations []float64
	bySHA     map[string][2]bool
}

func buildTests(runs []runTests) model.TestsReport {
	accs := map[testStatKey]*testAcc{}
	rep := model.TestsReport{Slowest: []model.TestStat{}, Failing: []model.TestStat{}, Flaky: []model.TestStat{}}
	for _, rt := range runs {
		rep.Coverage.RunsScanned++
		if rt.tests.Artifacts == 0 {
			rep.Coverage.RunsWithoutReports++
			continue
		}
		rep.Coverage.RunsWithReports++
		for _, c := range rt.tests.Cases {
			rep.Coverage.Cases++
			k := testStatKey{rt.run.Repo, rt.run.Workflow, c.Suite, c.Name, c.File}
			a := accs[k]
			if a == nil {
				a = &testAcc{stat: model.TestStat{Repo: k.repo, Workflow: k.workflow, Suite: k.suite, Name: k.name, File: k.file}, bySHA: map[string][2]bool{}}
				accs[k] = a
			}
			a.stat.Runs++
			switch {
			case c.Failing():
				a.stat.Failed++
			case c.Status == model.TestSkipped:
				a.stat.Skipped++
			}
			if c.Flaky {
				a.stat.Flaky++
			}
			if c.Status != model.TestSkipped {
				a.durations = append(a.durations, c.DurationS)
			}
			if rt.run.SHA != "" && c.Status != model.TestSkipped && !c.Flaky {
				seen := a.bySHA[rt.run.SHA]
				if c.Failing() {
					seen[0] = true
				} else {
					seen[1] = true
				}
				a.bySHA[rt.run.SHA] = seen
			}
		}
	}
	all := make([]model.TestStat, 0, len(accs))
	for _, a := range accs {
		for _, seen := range a.bySHA {
			if seen[0] && seen[1] {
				a.stat.Flaky++
			}
		}
		a.stat.P50S = percentileOf(a.durations, 50)
		a.stat.P95S = percentileOf(a.durations, 95)
		all = append(all, a.stat)
	}
	rep.Slowest = topTests(all, func(t model.TestStat) bool { return len(t.Name) > 0 && t.Runs > t.Skipped }, func(a, b model.TestStat) int {
		return cmp.Compare(b.P95S, a.P95S)
	})
	rep.Failing = topTests(all, func(t model.TestStat) bool { return t.Failed > 0 }, func(a, b model.TestStat) int {
		return cmp.Or(cmp.Compare(b.Failed, a.Failed), cmp.Compare(float64(b.Failed)/float64(b.Runs), float64(a.Failed)/float64(a.Runs)))
	})
	rep.Flaky = topTests(all, func(t model.TestStat) bool { return t.Flaky > 0 }, func(a, b model.TestStat) int {
		return cmp.Compare(b.Flaky, a.Flaky)
	})
	return rep
}

func topTests(all []model.TestStat, keep func(model.TestStat) bool, order func(a, b model.TestStat) int) []model.TestStat {
	out := []model.TestStat{}
	for _, t := range all {
		if keep(t) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b model.TestStat) int {
		return cmp.Or(order(a, b), strings.Compare(a.Repo+"\x00"+a.Workflow+"\x00"+a.Suite+"\x00"+a.Name+"\x00"+a.File, b.Repo+"\x00"+b.Workflow+"\x00"+b.Suite+"\x00"+b.Name+"\x00"+b.File))
	})
	if len(out) > testsTopN {
		out = out[:testsTopN]
	}
	return out
}
