package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/flaky"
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

	readers string
}

type testScan struct {
	runs       []runTests
	considered int
	failed     int
	pending    int
	truncated  bool
	globs      []string
	repos      []string
}

func (t testScan) coverage(rep model.TestsCoverage) model.TestsCoverage {
	rep.RunsConsidered = t.considered
	rep.RunsFailed = t.failed
	rep.Pending = t.pending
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
	repos, ok := s.readableRepos(w, r, org, rbac.ActionReadRuns)
	if !ok {
		return testScan{}, false
	}
	refs, truncated := s.statsTargets(repos, since, until, ref, workflow, false)
	refs, cut := shareRefs(refs, testsRunsTotal)
	truncated = truncated || len(cut) > 0
	globs := s.actions().TestArtifactGlobs()
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	results, failed, pending := s.scanTestsLoaded(actx, refs)
	return testScan{runs: results, considered: len(refs), failed: failed, pending: pending, truncated: truncated, globs: globs, repos: repos}, true
}

// Tests serves the test report of recent runs; quarantined tests are listed apart and leave the failing list.
func (s *Handlers) Tests(w http.ResponseWriter, r *http.Request) {
	scan, ok := s.scanRequest(w, r)
	if !ok {
		return
	}
	rep := buildTests(narrowTests(scan.runs, r.URL.Query().Get("test")), s.quarantinedTests(r.Context(), scan.repos))
	rep.VTC = summarizeVTC(scan.runs)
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

func (s *Handlers) scanOne(ctx context.Context, ref scanRef) (runTests, error) {
	run := model.Run{RunRef: ref.rs.RunRef, Workflow: ref.rs.Workflow}
	src, ok := s.testSource(ref.repo)
	if !ok {
		return runTests{Run: run, Tests: model.RunTests{Cases: []model.TestCase{}}, readers: s.extensions().Digest()}, nil
	}
	if got, err := s.loader.one(ctx, ref); err == nil {
		run = got.Run
	}
	readers := s.extensions().Digest()
	t, err := s.runTestsOf(ctx, src, ref, s.actions().TestArtifactGlobs())
	if err != nil {
		return runTests{}, err
	}
	return runTests{Run: run, Tests: t, readers: readers}, nil
}

func (s *Handlers) scanTestsLoaded(ctx context.Context, refs []scanRef) (out []runTests, failed, pending int) {
	readers := s.extensions().Digest()
	s.testLoader.drop(func(t runTests) bool { return t.readers != readers })
	return s.testLoader.gather(ctx, refs, s.lightWait)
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
			if got, err := s.loader.one(ctx, refs[i]); err == nil {
				run = got.Run
			}
			t, err := s.runTestsOf(ctx, src, refs[i], globs)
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

type testStatKey struct{ repo, workflow, suite, project, name, file string }

type testAcc struct {
	stat      model.TestStat
	durations []float64
	bySHA     map[string]*flaky.Tally
}

func addSkipped(c *model.TestsCoverage, t model.RunTests) {
	if len(t.Skipped) == 0 {
		return
	}
	if t.Artifacts == 0 {
		c.RunsUnread++
	}
	for _, n := range t.Skipped {
		i := slices.IndexFunc(c.Skipped, func(o model.CoverageNote) bool { return o.Reason == n.Reason })
		if i < 0 {
			c.Skipped = append(c.Skipped, model.CoverageNote{Reason: n.Reason})
			i = len(c.Skipped) - 1
		}
		c.Skipped[i].Count += max(n.Count, 1)
	}
}

// buildTests builds the test report of the given runs; tests that quarantined reports leave the failing and flaky lists and are listed apart.
func buildTests(runs []runTests, quarantined func(model.TestStat) bool) model.TestsReport {
	accs := map[testStatKey]*testAcc{}
	rep := model.TestsReport{Slowest: []model.TestStat{}, Failing: []model.TestStat{}, Flaky: []model.TestStat{}, Quarantined: []model.TestStat{}}
	for _, rt := range runs {
		rep.Coverage.RunsScanned++
		if rt.Tests.Artifacts == 0 {
			rep.Coverage.RunsWithoutReports++
			addSkipped(&rep.Coverage, rt.Tests)
			continue
		}
		rep.Coverage.RunsWithReports++
		addSkipped(&rep.Coverage, rt.Tests)
		uploads := flaky.UploadsOf(rt.Run, rt.Tests.Cases)
		for _, c := range rt.Tests.Cases {
			rep.Coverage.Cases++
			k := testStatKey{rt.Run.Repo, rt.Run.Workflow, c.Suite, c.Project, c.Name, c.File}
			a := accs[k]
			if a == nil {
				a = &testAcc{stat: model.TestStat{Repo: k.repo, Workflow: k.workflow, Suite: k.suite, Project: k.project, Name: k.name, File: k.file}, bySHA: map[string]*flaky.Tally{}}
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
			if c.Cached {
				a.stat.Cached++
			}
			a.stat.Retries += c.Retries
			a.stat.VTC = a.stat.VTC || c.Source == model.SourceVTC
			if c.Status != model.TestSkipped && !c.Cached {
				a.durations = append(a.durations, c.DurationS)
			}
			if rt.Run.SHA != "" && c.Status != model.TestSkipped && !c.Flaky {
				if a.bySHA[rt.Run.SHA] == nil {
					a.bySHA[rt.Run.SHA] = &flaky.Tally{}
				}
				artifact, execution := uploads.Of(c)
				a.bySHA[rt.Run.SHA].Add(rt.Run.ID, artifact, execution, c.Failing())
			}
		}
	}
	all := make([]model.TestStat, 0, len(accs))
	for _, a := range accs {
		for _, seen := range a.bySHA {
			if seen.Mixed() {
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
		return cmp.Or(order(a, b), strings.Compare(a.Repo+"\x00"+a.Workflow+"\x00"+a.Suite+"\x00"+a.Name+"\x00"+a.File+"\x00"+a.Project, b.Repo+"\x00"+b.Workflow+"\x00"+b.Suite+"\x00"+b.Name+"\x00"+b.File+"\x00"+b.Project))
	})
	if len(out) > testsTopN {
		out = out[:testsTopN]
	}
	return out
}

func (s *Handlers) runTestsOf(ctx context.Context, src sources.TestReportSource, ref scanRef, globs []string) (model.RunTests, error) {
	key := ref.repo + "#" + strconv.FormatInt(ref.rs.ID, 10) + "#" + strings.Join(globs, ",") + "#" + s.extensions().Digest()
	if model.EveryJobTests(ctx) {
		key += "#every#" + strconv.Itoa(ref.rs.Attempt)
	}
	if t, ok := s.testCache.Get(key); ok {
		return t, nil
	}
	t, err := src.RunTests(ctx, ref.repo, ref.rs.ID, globs)
	if err == nil {
		s.testCache.Put(key, t)
	}
	return t, err
}
