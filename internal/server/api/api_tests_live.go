package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/testprofile"
)

const (
	profileDefaultRuns = 30
	profileMaxRuns     = 100
	profileMaxRepos    = 50
)

func (s *Handlers) resultStore(repo string) model.TestResultStore {
	st := s.deps.Store
	if sources.IsLocalRepo(repo) && s.deps.LocalStore != nil {
		st = s.deps.LocalStore
	}
	rs, _ := st.(model.TestResultStore)
	return rs
}

func (s *Handlers) liveTests(ref model.RunRef) []model.JobTests {
	if hub, ok := s.deps.Hub.(core.TestHub); ok {
		return hub.RunTests(ref)
	}
	return nil
}

// RunTests serves the per-test state of every job of a run: the live state while a sampler pushes it, the stored results otherwise,
// and for a job with neither the tests its sampler artifact recorded.
func (s *Handlers) RunTests(w http.ResponseWriter, r *http.Request) {
	v, ok := s.viewOfJobs(w, r, httpx.PlainFail, rbac.ActionReadSamples)
	if !ok {
		return
	}
	out := model.RunLiveTests{RunAttempt: v.Run.Attempt, Jobs: []model.JobTests{}}
	have := map[int64]bool{}
	for _, j := range s.liveTests(v.Run.RunRef) {
		have[j.JobID] = true
		out.Jobs = append(out.Jobs, j)
	}
	if rs := s.resultStore(v.Run.Repo); rs != nil {
		if stored, err := rs.RunTestResults(r.Context(), v.Run.RunRef); err == nil {
			for job, list := range stored {
				if !have[job] {
					have[job] = true
					out.Jobs = append(out.Jobs, storedJob(job, list))
				}
			}
		}
	}
	out.Jobs = append(out.Jobs, s.artifactJobs(r.Context(), v, have)...)
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) artifactJobs(ctx context.Context, v model.RunView, have map[int64]bool) []model.JobTests {
	missing := false
	for _, j := range v.Jobs {
		if !have[j.ID] && j.Status == model.StatusCompleted {
			missing = true
			break
		}
	}
	src, ok := s.testSource(v.Run.Repo)
	if !missing || !ok {
		return nil
	}
	actx, cancel := context.WithTimeout(model.WithEnded(model.WithEveryJobTests(ctx), v.Run.CompletedAt), logSearchBudget)
	defer cancel()
	var t model.RunTests
	var err error
	if v.Run.Status == model.StatusCompleted {
		t, err = s.runTestsOf(actx, src, scanRef{repo: v.Run.Repo, rs: model.RunSummary{RunRef: v.Run.RunRef}}, s.actions().TestArtifactGlobs())
	} else {
		t, err = src.RunTests(actx, v.Run.Repo, v.Run.ID, s.actions().TestArtifactGlobs())
	}
	if err != nil {
		s.log.Debug("artifact tests failed", "repo", v.Run.Repo, "run", v.Run.ID, "err", err.Error())
		return nil
	}
	var out []model.JobTests
	for _, j := range v.Jobs {
		cases := t.ByJob[j.ID]
		if have[j.ID] || len(cases) == 0 {
			continue
		}
		j := storedJob(j.ID, resultsOf(cases))
		j.Runner = "artifact"
		out = append(out, j)
	}
	return out
}

func resultsOf(cases []model.TestCase) []model.TestResult {
	list := make([]model.TestResult, 0, len(cases))
	for _, c := range cases {
		out := model.OutcomePass
		switch {
		case c.Failing():
			out = model.OutcomeFail
		case c.Status == model.TestSkipped:
			out = model.OutcomeSkip
		}
		list = append(list, model.TestResult{Seq: int64(len(list) + 1), Pkg: c.Suite, Name: c.Name, Outcome: out, DurationS: c.DurationS})
	}
	slices.SortStableFunc(list, func(a, b model.TestResult) int { return cmp.Compare(a.DurationS, b.DurationS) })
	return list
}

func storedJob(job int64, list []model.TestResult) model.JobTests {
	j := model.JobTests{JobID: job, Runner: "stored", Running: []model.LiveTest{}, Finished: list}
	for _, t := range list {
		if t.Name == "" {
			continue
		}
		if !strings.Contains(t.Name, "/") {
			j.Done++
		}
		if t.Outcome == model.OutcomeFail && !strings.Contains(t.Name, "/") {
			j.Failed++
		}
	}
	j.Total = j.Done
	if len(j.Finished) > model.MaxLiveFinished {
		j.Finished = j.Finished[len(j.Finished)-model.MaxLiveFinished:]
	}
	return j
}

func intParam(r *http.Request, name string, def, max int) int {
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || n <= 0 {
		return def
	}
	return min(n, max)
}

// TestProfile serves the per-test profile of one repository, or of every readable repository of an organization, from the stored results of the latest runs.
func (s *Handlers) TestProfile(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos, ok := s.readableRepos(w, r, org, rbac.ActionReadRuns)
	if !ok {
		return
	}
	runs := intParam(r, "runs", profileDefaultRuns, profileMaxRuns)
	var rows []testprofile.RepoRows
	for _, repo := range repos[:min(len(repos), profileMaxRepos)] {
		rs := s.resultStore(repo)
		if rs == nil {
			continue
		}
		h, err := rs.TestHistory(r.Context(), repo, runs)
		if err != nil {
			s.log.Warn("test history failed", "repo", repo, "err", err.Error())
			continue
		}
		if len(h) > 0 {
			rows = append(rows, testprofile.RepoRows{Repo: repo, Rows: h})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, testprofile.Build(rows, testprofile.Options{Top: intParam(r, "top", testprofile.DefaultTop, 100)}))
}

func (s *Handlers) nameRuns(ctx context.Context, rs model.TestResultStore, repo string, points []model.TestHistoryPoint) {
	provider := sources.ProviderOf(repo, s.deps.LocalStore != nil)
	refs := make([]model.RunRef, len(points))
	for i, p := range points {
		refs[i] = model.RunRef{Provider: provider, Repo: repo, ID: p.RunID, Attempt: p.Attempt}
	}
	names, err := rs.RunNames(ctx, repo, refs)
	if err != nil {
		s.log.Warn("names of runs failed", "repo", repo, "err", err.Error())
		return
	}
	for i, ref := range refs {
		points[i].RunName = names[ref]
	}
}

// TestHistory serves the durations of one test over the latest runs of a repository, oldest first, each run with its name when it is stored.
func (s *Handlers) TestHistory(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	q := r.URL.Query()
	repo, pkg := q.Get("repo"), q.Get("pkg")
	if repo == "" || pkg == "" || len(pkg) > model.MaxTestNameLen || len(q.Get("name")) > model.MaxTestNameLen {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "repo and pkg are required")
		return
	}
	if !s.CanDo(r, repo, rbac.ActionReadRuns) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
		return
	}
	points := []model.TestHistoryPoint{}
	if rs := s.resultStore(repo); rs != nil {
		h, err := rs.TestHistory(r.Context(), repo, intParam(r, "runs", profileMaxRuns, profileMaxRuns))
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadGateway, "history unavailable")
			return
		}
		points = append(points, testprofile.History(h, pkg, q.Get("name"))...)
		s.nameRuns(r.Context(), rs, repo, points)
	}
	httpx.WriteJSON(w, http.StatusOK, points)
}
