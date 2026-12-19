package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const testsRunsTotal = 40

const testsTopN = 20

func (s *Handlers) testSource(repo string) (sources.TestReportSource, bool) {
	src := s.deps.Source
	if m, ok := src.(sources.Mux); ok {
		src = m.Pick(repo)
	}
	t, ok := src.(sources.TestReportSource)
	return t, ok
}

// runTests holds the tests of one run.
type runTests struct {
	Run   model.Run
	Tests model.RunTests
}

func (s *Handlers) readableRepos(w http.ResponseWriter, r *http.Request, org string) ([]string, bool) {
	if one := r.URL.Query().Get("repo"); one != "" {
		if !s.CanDo(r, one, rbac.ActionReadRuns) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
			return nil, false
		}
		return []string{one}, true
	}
	var repos []string
	for _, repo := range s.ConfigReposIn(org) {
		if s.CanDo(r, repo, rbac.ActionReadRuns) {
			repos = append(repos, repo)
		}
	}
	return repos, true
}

type testScan struct {
	runs       []runTests
	considered int
	failed     int
	truncated  bool
	globs      []string
	repos      []string
}

func (t testScan) coverage(rep model.TestsCoverage) model.TestsCoverage {
	rep.RunsConsidered = t.considered
	rep.RunsFailed = t.failed
	rep.Truncated = t.truncated
	rep.Globs = t.globs
	return rep
}

func (s *Handlers) scanRequest(w http.ResponseWriter, r *http.Request) (testScan, bool) {
	if !s.requireLinked(w, r) {
		return testScan{}, false
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return testScan{}, false
	}
	org, ok := orgParam(w, r)
	if !ok {
		return testScan{}, false
	}
	q := r.URL.Query()
	ref, workflow := q.Get("ref"), q.Get("workflow")
	if ref != "" && !model.ValidRefClass(ref) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "ref must be default, pr or other")
		return testScan{}, false
	}
	repos, ok := s.readableRepos(w, r, org)
	if !ok {
		return testScan{}, false
	}
	refs, truncated := s.statsTargets(repos, since, until, ref, workflow, false)
	if len(refs) > testsRunsTotal {
		refs, truncated = refs[:testsRunsTotal], true
	}
	globs := s.opt.Actions.TestArtifactGlobs()
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	results, failed := s.scanTests(actx, refs, globs)
	return testScan{runs: results, considered: len(refs), failed: failed, truncated: truncated, globs: globs, repos: repos}, true
}

// Tests serves the test report of recent runs; quarantined tests are listed apart and leave the failing list.
func (s *Handlers) Tests(w http.ResponseWriter, r *http.Request) {
	scan, ok := s.scanRequest(w, r)
	if !ok {
		return
	}
	rep := buildTests(scan.runs, s.quarantinedTests(r.Context(), scan.repos))
	rep.Coverage = scan.coverage(rep.Coverage)
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func (s *Handlers) quarantinedTests(ctx context.Context, repos []string) func(model.TestStat) bool {
	set := map[string]bool{}
	for _, repo := range repos {
		for _, e := range s.quarantineOf(ctx, repo) {
			set[strings.ToLower(repo)+"\x00"+e.Key()] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	return func(t model.TestStat) bool { return set[strings.ToLower(t.Repo)+"\x00"+t.Suite+"\x00"+t.Name] }
}

func (s *Handlers) scanTests(ctx context.Context, refs []scanRef, globs []string) (out []runTests, failed int) {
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
				results[i] = &runTests{Run: run, Tests: model.RunTests{Cases: []model.TestCase{}}}
				return
			}
			if v, err := s.deps.Hub.View(ctx, refs[i].repo, refs[i].rs.ID, refs[i].rs.Attempt); err == nil {
				run = v.Run
			}
			t, err := src.RunTests(ctx, refs[i].repo, refs[i].rs.ID, globs)
			if err != nil {
				return
			}
			results[i] = &runTests{Run: run, Tests: t}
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

// buildTests builds the test report of the given runs; tests that quarantined reports leave the failing and flaky lists and are listed apart.
func buildTests(runs []runTests, quarantined func(model.TestStat) bool) model.TestsReport {
	accs := map[testStatKey]*testAcc{}
	rep := model.TestsReport{Slowest: []model.TestStat{}, Failing: []model.TestStat{}, Flaky: []model.TestStat{}, Quarantined: []model.TestStat{}}
	for _, rt := range runs {
		rep.Coverage.RunsScanned++
		if rt.Tests.Artifacts == 0 {
			rep.Coverage.RunsWithoutReports++
			continue
		}
		rep.Coverage.RunsWithReports++
		for _, c := range rt.Tests.Cases {
			rep.Coverage.Cases++
			k := testStatKey{rt.Run.Repo, rt.Run.Workflow, c.Suite, c.Name, c.File}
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
			if rt.Run.SHA != "" && c.Status != model.TestSkipped && !c.Flaky {
				seen := a.bySHA[rt.Run.SHA]
				if c.Failing() {
					seen[0] = true
				} else {
					seen[1] = true
				}
				a.bySHA[rt.Run.SHA] = seen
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
	live := all
	if quarantined != nil {
		live = all[:0:0]
		var apart []model.TestStat
		for _, t := range all {
			if quarantined(t) && (t.Failed > 0 || t.Flaky > 0) {
				apart = append(apart, t)
				continue
			}
			live = append(live, t)
		}
		rep.Quarantined = topTests(apart, func(model.TestStat) bool { return true }, func(a, b model.TestStat) int {
			return cmp.Or(cmp.Compare(b.Failed, a.Failed), cmp.Compare(b.Flaky, a.Flaky))
		})
	}
	rep.Slowest = topTests(all, func(t model.TestStat) bool { return len(t.Name) > 0 && t.Runs > t.Skipped }, func(a, b model.TestStat) int {
		return cmp.Compare(b.P95S, a.P95S)
	})
	rep.Failing = topTests(live, func(t model.TestStat) bool { return t.Failed > 0 }, func(a, b model.TestStat) int {
		return cmp.Or(cmp.Compare(b.Failed, a.Failed), cmp.Compare(float64(b.Failed)/float64(b.Runs), float64(a.Failed)/float64(a.Runs)))
	})
	rep.Flaky = topTests(live, func(t model.TestStat) bool { return t.Flaky > 0 }, func(a, b model.TestStat) int {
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
