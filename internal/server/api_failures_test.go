package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var failNow = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type heldHub struct {
	*fakeHub
	mu    sync.Mutex
	held  map[string]model.RunView
	asked []string
	gate  chan struct{}
	with  string
}

func heldKey(repo string, id int64) string { return fmt.Sprintf("%s#%d", repo, id) }

func newHeldHub() *heldHub {
	return &heldHub{fakeHub: newFakeHub(), held: map[string]model.RunView{}}
}

func (h *heldHub) Held(repo string, id int64, _ int) (model.RunView, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	v, ok := h.held[heldKey(repo, id)]
	return v, ok
}

func (h *heldHub) View(_ context.Context, repo string, id int64, _ int) (model.RunView, error) {
	if h.gate != nil {
		<-h.gate
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = append(h.asked, heldKey(repo, id))
	v := failedView(repo, id, "test", failure("FAIL001", "TestLate failed", "TestLate"))
	v.Analysis.Config = h.with
	return v, nil
}

func (h *heldHub) add(repo string, id int64, conclusion model.Conclusion, view *model.RunView) {
	h.runs[repo] = append(h.runs[repo], model.RunSummary{
		RunRef: model.RunRef{Repo: repo, ID: id, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: conclusion,
		CreatedAt: failNow.Add(-time.Duration(1000-id) * time.Hour / 10),
	})
	if view != nil {
		h.held[heldKey(repo, id)] = *view
	}
}

func failure(detector, title, test string) model.Finding {
	f := model.Finding{
		Detector: detector, Target: "test/f:0a1b2c3d4e5f", JobID: 11, Title: title, Severity: model.SeverityHigh, Confidence: "high",
		Action: model.Action{Text: "Fix it.", Params: map[string]any{"tool": "go test"}}, Untrusted: map[string]string{"job": "test", "message": "want 1, got 2"},
	}
	if test != "" {
		f.Untrusted["test"] = test
	}
	return f
}

func failedView(repo string, id int64, step string, findings ...model.Finding) model.RunView {
	return model.RunView{
		Run: model.Run{
			RunRef: model.RunRef{Repo: repo, ID: id, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
			CreatedAt: failNow.Add(-time.Duration(1000-id) * time.Hour / 10),
			Jobs: []model.Job{
				{ID: 10, Name: "lint", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess},
				{ID: 11, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, Steps: []model.Step{
					{Number: 1, Name: "Set up job", Conclusion: model.ConclusionSuccess}, {Number: 2, Name: step, Conclusion: model.ConclusionFailure},
				}},
			},
		},
		Analysis: model.Analysis{Engine: "test", Findings: findings},
	}
}

func failServer(t *testing.T, hub *heldHub) http.Handler {
	t.Helper()
	repos := make([]string, 0, len(hub.runs))
	for repo := range hub.runs {
		repos = append(repos, repo)
	}
	slices.Sort(repos)
	return New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return failNow }}, Options{Repos: repos}).Handler()
}

func failuresOf(t *testing.T, h http.Handler, query string) model.FailuresReport {
	t.Helper()
	rec := do(h, http.MethodGet, "/api/failures"+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep model.FailuresReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func titles(rep model.FailuresReport) []string {
	out := make([]string, 0, len(rep.Causes))
	for _, c := range rep.Causes {
		out = append(out, strings.TrimPrefix(c.Repo+" ", " ")+c.Title)
	}
	slices.Sort(out)
	return out
}

func TestFailuresNameACauseOnceForEveryRunItHits(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	for id := int64(1); id <= 3; id++ {
		f := failure("FAIL001", "TestRefund failed", "TestRefund")
		f.Target = fmt.Sprintf("test/f:%012x", id)
		v := failedView("o/a", id, "Run tests", f)
		hub.add("o/a", id, model.ConclusionFailure, &v)
	}
	same := failedView("o/b", 4, "Run tests", failure("FAIL001", "TestRefund failed", "TestRefund"), failure("FAIL005", "npm failed: ECONNRESET", ""))
	hub.add("o/b", 4, model.ConclusionFailure, &same)
	net := failedView("o/c", 5, "Install", failure("FAIL005", "npm failed: ECONNRESET", ""))
	hub.add("o/c", 5, model.ConclusionTimedOut, &net)
	rep := failuresOf(t, failServer(t, hub), "")
	want := []string{"npm failed: ECONNRESET", "o/a TestRefund failed", "o/b TestRefund failed"}
	if got := titles(rep); !slices.Equal(got, want) {
		t.Fatalf("causes = %q, want %q", got, want)
	}
	if rep.Coverage != (model.FailuresCoverage{Failed: 5, Read: 5}) {
		t.Errorf("coverage = %+v", rep.Coverage)
	}
	if len(rep.Runs) != 5 || rep.Runs[0].ID != 5 || rep.Runs[4].ID != 1 {
		t.Fatalf("runs are not newest first: %+v", rep.Runs)
	}
	hits := map[int]int{}
	for _, run := range rep.Runs {
		for _, h := range run.Hits {
			hits[h.Cause]++
			if !slices.Equal(h.Jobs, []string{"test"}) {
				t.Errorf("jobs of a hit = %q, want test", h.Jobs)
			}
		}
	}
	for i, c := range rep.Causes {
		if c.Title == "npm failed: ECONNRESET" && (hits[i] != 2 || c.Kind != model.FailDependency) {
			t.Errorf("the network error hits %d runs as %q, want 2 as dependency", hits[i], c.Kind)
		}
	}
	if job := rep.Runs[0].Jobs; len(job) != 1 || job[0].Name != "test" || job[0].Step != "Install" {
		t.Errorf("failed jobs = %+v, want the failed job with its failed step", job)
	}
	if len(hub.asked) != 0 {
		t.Errorf("the page read %q, want nothing", hub.asked)
	}
}

func TestAJobThatOnlyReportsOthersIsNoFailedJobOfTheRun(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	both := failedView("o/a", 1, "Run make")
	both.Run.Jobs = append(both.Run.Jobs, model.Job{ID: 12, Name: "All checks", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure})
	both.Diagnosis = &model.Diagnosis{Failures: []model.Failure{
		{JobID: 11, Kind: model.FailTest, Title: "TestA failed", Test: "TestA"}, {JobID: 12, Kind: model.FailGate, Title: "Red only because test failed"},
	}}
	hub.add("o/a", 1, model.ConclusionFailure, &both)
	alone := failedView("o/a", 2, "Run make")
	alone.Diagnosis = &model.Diagnosis{Failures: []model.Failure{{JobID: 11, Kind: model.FailGate, Title: "Red only because build failed"}}}
	hub.add("o/a", 2, model.ConclusionFailure, &alone)
	for _, run := range failuresOf(t, failServer(t, hub), "").Runs {
		if len(run.Jobs) != 1 || run.Jobs[0].Name != "test" {
			t.Errorf("run %d: failed jobs = %+v, want only test", run.ID, run.Jobs)
		}
	}
}

func TestFailuresNameTheRuleOfALinter(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	v := failedView("o/a", 1, "Lint")
	v.Diagnosis = &model.Diagnosis{Failures: []model.Failure{
		{JobID: 11, Kind: model.FailLint, Tool: "go vet", Rule: "doc-comment", Title: "doc-comment: doc comment on unexported jobs", File: "jobs.go"},
		{JobID: 11, Kind: model.FailBuild, Tool: "go build", Title: "undefined: jobs", File: "main.go"},
	}}
	hub.add("o/a", 1, model.ConclusionFailure, &v)
	rules := map[string]string{}
	for _, c := range failuresOf(t, failServer(t, hub), "").Causes {
		rules[c.File] = c.Rule
	}
	if want := map[string]string{"jobs.go": "doc-comment", "main.go": ""}; !maps.Equal(rules, want) {
		t.Errorf("rules = %q, want %q", rules, want)
	}
}

func TestFailuresKeepEveryPlaceOfARule(t *testing.T) {
	t.Parallel()
	const places, others = 30, 20
	hub := newHeldHub()
	v := failedView("o/a", 1, "Lint")
	v.Diagnosis = &model.Diagnosis{}
	for i := range places {
		v.Diagnosis.Failures = append(v.Diagnosis.Failures, model.Failure{
			JobID: 11, Kind: model.FailLint, Tool: "go vet", Rule: "clock-seam", Title: "clock-seam: time.Now", File: fmt.Sprintf("f%d.go", i/2), Line: i + 1,
		})
	}
	for i := range others {
		v.Diagnosis.Failures = append(v.Diagnosis.Failures, model.Failure{JobID: 11, Kind: model.FailBuild, Tool: "go build", Title: fmt.Sprintf("undefined: v%d", i)})
	}
	hub.add("o/a", 1, model.ConclusionFailure, &v)
	rep := failuresOf(t, failServer(t, hub), "")
	lines, rest := 0, 0
	for _, hit := range rep.Runs[0].Hits {
		if rep.Causes[hit.Cause].Rule == "" {
			rest++
		}
		lines += len(hit.Lines)
	}
	if lines != places || rest != 11 {
		t.Errorf("%d places of the rule and %d other causes, want %d and 11", lines, rest, places)
	}
}

func TestFailuresSayWhatTheLogDoesNotExplain(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	silent := failedView("o/a", 1, "Run make")
	hub.add("o/a", 1, model.ConclusionFailure, &silent)
	late := failedView("o/a", 2, "Run make")
	late.Run.Jobs[1].Conclusion = model.ConclusionTimedOut
	hub.add("o/a", 2, model.ConclusionTimedOut, &late)
	live := failedView("o/a", 3, "Run make")
	live.Diagnosis = &model.Diagnosis{Failures: []model.Failure{
		{JobID: 11, Kind: model.FailTest, Title: "TestA failed", Test: "TestA", Flaky: true, Message: strings.Repeat("é", 400)},
		{JobID: 10, Kind: model.FailGate, Title: "Red only because test failed"},
	}}
	hub.add("o/a", 3, model.ConclusionFailure, &live)
	rep := failuresOf(t, failServer(t, hub), "")
	byRun := map[int64]model.FailureCause{}
	for _, run := range rep.Runs {
		if len(run.Hits) != 1 {
			t.Fatalf("run %d has %d causes, want 1", run.ID, len(run.Hits))
		}
		byRun[run.ID] = rep.Causes[run.Hits[0].Cause]
	}
	if c := byRun[1]; c.Kind != model.FailUnknown || c.Title != `Step "Run make" failed` || c.Repo != "o/a" {
		t.Errorf("silent run = %+v", c)
	}
	if c := byRun[2]; c.Kind != model.FailTimeout || c.Repo != "" {
		t.Errorf("timed out run = %+v", c)
	}
	if c := byRun[3]; c.Title != "TestA failed" || len(c.Message) > 210 || !strings.HasSuffix(c.Message, "…") {
		t.Errorf("diagnosed run = %+v", c)
	}
	if hit := rep.Runs[0].Hits[0]; !hit.Flaky {
		t.Errorf("the flaky test is not marked: %+v", hit)
	}
}

func TestFailuresCountTheRunsNobodyRead(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	v := failedView("o/a", 9, "Run tests", failure("FAIL001", "TestA failed", "TestA"))
	hub.add("o/a", 9, model.ConclusionFailure, &v)
	hub.add("o/a", 8, model.ConclusionFailure, nil)
	hub.add("o/a", 7, model.ConclusionSuccess, nil)
	hub.add("o/a", 6, model.ConclusionCancelled, nil)
	h := failServer(t, hub)
	rep := failuresOf(t, h, "?repo=o/a")
	if rep.Coverage != (model.FailuresCoverage{Failed: 2, Read: 1}) {
		t.Errorf("coverage = %+v, want 1 of 2 read", rep.Coverage)
	}
	if run := rep.Runs[1]; run.ID != 8 || run.Read || run.Jobs == nil || run.Hits == nil {
		t.Errorf("unread run = %+v", run)
	}
	if got := do(h, http.MethodGet, "/api/failures?repo=o/elsewhere", nil).Code; got != http.StatusNotFound {
		t.Errorf("a repository outside the list = %d", got)
	}
	if got := do(h, http.MethodGet, "/api/failures?since=yesterday", nil).Code; got != http.StatusBadRequest {
		t.Errorf("a bad range = %d", got)
	}
	if rep := failuresOf(t, h, "?since=1h"); rep.Coverage.Failed != 0 || rep.Causes == nil || rep.Runs == nil {
		t.Errorf("an empty window = %+v", rep)
	}
}

func readRuns(t *testing.T, h http.Handler, query string) model.RunsRead {
	t.Helper()
	rec := do(h, http.MethodPost, "/api/runs/read"+query, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var got model.RunsRead
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestReadRunsReadsAFewOfEveryRepositoryAndNeverMoreAtOnce(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	hub.gate = make(chan struct{})
	for id := int64(1); id <= 30; id++ {
		hub.add("o/busy", 100-id, model.ConclusionFailure, nil)
	}
	hub.add("o/quiet", 2, model.ConclusionFailure, nil)
	hub.add("o/quiet", 1, model.ConclusionSuccess, nil)
	h := failServer(t, hub)
	if got := readRuns(t, h, "?failed=true"); got != (model.RunsRead{Started: 10, Left: 21}) {
		t.Fatalf("first press = %+v, want 10 of 31", got)
	}
	if got := readRuns(t, h, "?failed=true"); got != (model.RunsRead{Started: 0, Left: 21}) {
		t.Fatalf("a press while 10 are being read = %+v, want none", got)
	}
	if rep := failuresOf(t, h, ""); rep.Coverage.Reading != 10 || rep.Coverage.Read != 0 {
		t.Errorf("coverage while reading = %+v", rep.Coverage)
	}
	close(hub.gate)
	deadline := time.Now().Add(5 * time.Second)
	for {
		rep := failuresOf(t, h, "")
		if rep.Coverage.Read == 10 && rep.Coverage.Reading == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("coverage = %+v, want 10 read", rep.Coverage)
		}
		time.Sleep(5 * time.Millisecond)
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if !slices.Contains(hub.asked, heldKey("o/quiet", 2)) || slices.Contains(hub.asked, heldKey("o/quiet", 1)) {
		t.Errorf("read %q, want the failed run of the quiet repository and not its green one", hub.asked)
	}
}

func TestReadRunsReadsGreenRunsTooForTheInsights(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	hub.add("o/a", 2, model.ConclusionSuccess, nil)
	seen := failedView("o/a", 1, "Run tests")
	hub.add("o/a", 1, model.ConclusionFailure, &seen)
	h := failServer(t, hub)
	if got := readRuns(t, h, ""); got != (model.RunsRead{Started: 1}) {
		t.Fatalf("read = %+v, want the one run nobody read", got)
	}
}

func TestFindingsGroupAFailureThatRepeatsAndCountWhatNobodyAnalysed(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	for id := int64(1); id <= 4; id++ {
		f := failure("FAIL001", "TestRefund failed", "TestRefund")
		f.Target = fmt.Sprintf("test/f:%012x", id)
		v := failedView("o/a", id, "Run tests", f)
		hub.add("o/a", id, model.ConclusionFailure, &v)
	}
	clean := failedView("o/b", 5, "Run tests")
	clean.Run.Conclusion = model.ConclusionSuccess
	hub.add("o/b", 5, model.ConclusionSuccess, &clean)
	hub.add("o/b", 6, model.ConclusionSuccess, nil)
	rec := do(failServer(t, hub), http.MethodGet, "/api/findings", nil)
	var rep model.FindingsReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Groups) != 1 || rep.Groups[0].Count != 4 || rep.Groups[0].Runs != 4 || rep.Groups[0].Target != "TestRefund failed" {
		t.Fatalf("groups = %+v, want one failure seen in 4 runs", rep.Groups)
	}
	c := rep.Coverage
	if c.RunsConsidered != 5 || c.RunsAnalysed != 5 || c.RunsUnread != 1 || c.Pending != 0 || c.Truncated {
		t.Errorf("coverage = %+v, want 5 analysed and 1 unread", c)
	}
	want := []model.RepoCoverage{{Repo: "o/a", Analysed: 4}, {Repo: "o/b", Analysed: 1, Unread: 1}}
	if !slices.Equal(c.Repos, want) {
		t.Errorf("repos = %+v, want %+v", c.Repos, want)
	}
	if len(hub.asked) != 0 {
		t.Errorf("the report read %q, want nothing", hub.asked)
	}
}

func TestInsightsCountWhatAnotherConfigurationAnalysedAsUnread(t *testing.T) {
	t.Parallel()
	hub := newHeldHub()
	for id := int64(1); id <= 2; id++ {
		v := failedView("o/a", id, "Run tests", failure("FAIL001", "TestRefund failed", "TestRefund"))
		hub.add("o/a", id, model.ConclusionFailure, &v)
	}
	var file atomic.Pointer[config.Config]
	file.Store(config.Default())
	h := New(Deps{Hub: hub, UI: testUI, Now: func() time.Time { return failNow }}, Options{Repos: []string{"o/a"}, Current: file.Load}).Handler()
	coverage := func() (c model.FindingsCoverage) {
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var rep model.FindingsReport
			if err := json.Unmarshal(do(h, http.MethodGet, "/api/findings", nil).Body.Bytes(), &rep); err != nil {
				t.Fatal(err)
			}
			if c = rep.Coverage; c.Pending == 0 || time.Now().After(end) {
				return c
			}
		}
	}
	if c := coverage(); c.RunsAnalysed != 2 || c.RunsUnread != 0 {
		t.Fatalf("coverage = %+v, want 2 analysed", c)
	}
	next, err := config.Parse("mitoshi.yaml", []byte("disable: [PAR001]\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	file.Store(next)
	if c := coverage(); c.RunsAnalysed != 0 || c.RunsUnread != 2 {
		t.Errorf("after a change of the configuration the coverage is %+v, want 2 unread", c)
	}
	if rep := failuresOf(t, h, ""); rep.Coverage.Read != 2 || len(rep.Causes) != 1 {
		t.Errorf("a change of the configuration hid why the runs failed: %+v", rep)
	}
	if got := readRuns(t, h, "?failed=true"); got != (model.RunsRead{}) {
		t.Errorf("the failed runs were read again for their causes: %+v", got)
	}
	hub.mu.Lock()
	hub.with = next.AnalysisDigest()
	hub.mu.Unlock()
	if got := readRuns(t, h, ""); got != (model.RunsRead{Started: 2}) {
		t.Fatalf("read = %+v, want both runs", got)
	}
	if c := coverage(); c.RunsAnalysed != 2 || c.RunsUnread != 0 {
		t.Errorf("read again, the coverage is %+v, want 2 analysed", c)
	}
}

func TestReadRunsInATeamNeedsASessionOfTheSameOrigin(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	if code, _ := doBody(f.h, http.MethodPost, "/api/runs/read", "", govWrite(nil, govOrigin)); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", code)
	}
	if code, _ := doBody(f.h, http.MethodPost, "/api/runs/read", "", govWrite(c, "https://evil.example")); code != http.StatusForbidden {
		t.Errorf("foreign origin = %d, want 403", code)
	}
	if code, body := doBody(f.h, http.MethodPost, "/api/runs/read", "", govWrite(c, govOrigin)); code != http.StatusAccepted {
		t.Errorf("viewer = %d %s, want 202", code, body)
	}
}
