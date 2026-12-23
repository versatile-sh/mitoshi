package detect_test

import (
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func diagInput(d *model.Diagnosis) model.Input {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	run := model.Run{
		RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Status: model.StatusCompleted, ObservedAt: at,
		Jobs: []model.Job{{ID: 10, Name: "test", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure}},
	}
	return model.Input{Run: run, Now: at, Diagnosis: d}
}

func fail(id string, kind string, flaky bool) model.Failure {
	return model.Failure{
		ID: id, JobID: 10, StepNumber: 4, Kind: kind, Tool: "go test", Title: "TestX failed", Test: "TestX", File: "x_test.go", Line: 3,
		Message: "boom", Excerpt: []string{"a", "b"}, LogLine: 17, Flaky: flaky, Hint: "run it alone",
	}
}

func TestFailureDetectorsMapKindsToIDs(t *testing.T) {
	t.Parallel()
	d := &model.Diagnosis{Failures: []model.Failure{
		fail("f:1", model.FailTest, false),
		fail("f:2", model.FailLint, false),
		fail("f:3", model.FailBuild, false),
		fail("f:4", model.FailInfra, false),
		fail("f:5", model.FailDependency, false),
		fail("f:6", model.FailPermission, false),
		fail("f:7", model.FailTest, true),
		fail("f:8", model.FailTimeout, false),
		fail("f:9", model.FailUnknown, false),
	}}
	a := detect.Analyze(diagInput(d), detect.All())
	want := map[string]int{"FAIL001": 1, "FAIL002": 1, "FAIL003": 1, "FAIL004": 1, "FAIL005": 1, "FAIL006": 1, "FAIL007": 1}
	for id, n := range want {
		if got := len(byDetector(a, id)); got != n {
			t.Errorf("%s findings = %d, want %d", id, got, n)
		}
	}
	for _, f := range a.Findings {
		if f.Detector[:4] != "FAIL" {
			continue
		}
		if f.JobID != 10 || f.Step != 4 || f.Action.Text == "" || strings.Contains(f.Action.Text, "run it alone") || f.Action.Params["failure_id"] == "" || f.Untrusted["test"] != "TestX" || f.Untrusted["job"] != "test" || f.Evidence["log_line"].V != 17 {
			t.Errorf("finding shape: %+v", f)
		}
	}
	flaky := byDetector(a, "FAIL007")[0]
	if flaky.Vs != "it passed when the same commit ran again" {
		t.Errorf("flaky vs = %q", flaky.Vs)
	}
}

func TestFlakyFailureIsNotAlsoReportedByItsKind(t *testing.T) {
	t.Parallel()
	a := detect.Analyze(diagInput(&model.Diagnosis{Failures: []model.Failure{fail("f:1", model.FailTest, true)}}), detect.All())
	if len(byDetector(a, "FAIL001")) != 0 || len(byDetector(a, "FAIL007")) != 1 {
		t.Fatalf("findings: %+v", a.Findings)
	}
}

func TestAJobThatOnlyReportsOthersIsNoFinding(t *testing.T) {
	t.Parallel()
	a := detect.Analyze(diagInput(&model.Diagnosis{Failures: []model.Failure{fail("f:1", model.FailTest, true), fail("f:2", model.FailGate, true)}}), detect.All())
	if fs := byDetector(a, "FAIL007"); len(fs) != 1 || fs[0].Action.Params["failure_id"] != "f:1" {
		t.Fatalf("findings: %+v", fs)
	}
}

func TestOpsDetectors(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	d := &model.Diagnosis{Delivery: []model.DeliveryIssue{
		{Kind: model.DeliveryWebhookFailed, Detail: "push answered with HTTP 502", At: at, DeliveryID: "g1"},
		{Kind: model.DeliveryWebhookMissing, Detail: "suite 7 has no run", At: at.Add(time.Minute), Inferred: true},
		{Kind: model.DeliveryQueuedTooLong, Detail: "job queued for 30m", At: at},
		{Kind: model.DeliveryRunnerOffline, Detail: "no runner", At: at.Add(time.Minute)},
		{Kind: model.DeliveryRateLimited, Detail: "budget", At: at},
	}}
	a := detect.Analyze(diagInput(d), detect.All())
	if n := len(byDetector(a, "OPS001")); n != 2 {
		t.Errorf("OPS001 = %d, want 2", n)
	}
	if n := len(byDetector(a, "OPS002")); n != 2 {
		t.Errorf("OPS002 = %d, want 2", n)
	}
	conf := map[string]string{}
	for _, f := range byDetector(a, "OPS001") {
		conf[f.Untrusted["detail"]] = f.Confidence
	}
	if conf["push answered with HTTP 502"] != "high" || conf["suite 7 has no run"] != "medium" {
		t.Errorf("confidence = %v", conf)
	}
}

func TestFailureFindingsNeedADiagnosis(t *testing.T) {
	t.Parallel()
	a := detect.Analyze(diagInput(nil), detect.All())
	for _, f := range a.Findings {
		if len(f.Detector) >= 4 && (f.Detector[:4] == "FAIL" || f.Detector[:3] == "OPS") {
			t.Errorf("unexpected %s without a diagnosis", f.Detector)
		}
	}
	for _, s := range a.Coverage.Skipped {
		if len(s.ID) >= 4 && (s.ID[:4] == "FAIL" || s.ID[:3] == "OPS") {
			t.Errorf("%s listed as skipped", s.ID)
		}
	}
}

func TestFailureFindingIDsAreStableAndDistinct(t *testing.T) {
	t.Parallel()
	d := &model.Diagnosis{Failures: []model.Failure{fail("f:1", model.FailTest, false), fail("f:2", model.FailTest, false)}}
	a := detect.Analyze(diagInput(d), detect.All())
	b := detect.Analyze(diagInput(d), detect.All())
	fa, fb := byDetector(a, "FAIL001"), byDetector(b, "FAIL001")
	if len(fa) != 2 || fa[0].ID == fa[1].ID || fa[0].ID != fb[0].ID || fa[1].ID != fb[1].ID {
		t.Fatalf("ids: %v %v", fa, fb)
	}
}

func TestFailureFindingsAreCapped(t *testing.T) {
	t.Parallel()
	d := &model.Diagnosis{}
	for i := 0; i < 60; i++ {
		f := fail("f:"+string(rune('a'+i%26))+string(rune('a'+i/26)), model.FailTest, false)
		d.Failures = append(d.Failures, f)
	}
	a := detect.Analyze(diagInput(d), detect.All())
	if n := len(byDetector(a, "FAIL001")); n != 25 {
		t.Fatalf("FAIL001 = %d, want 25", n)
	}
}
