package report

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type tally struct{ passed, fresh, known, unknown, flaky, skipped, notRun int }

func suite(n tally, gaps ...string) model.E2EToolComparison {
	failed := n.fresh + n.known + n.unknown
	return model.E2EToolComparison{
		Framework: model.E2EPlaywright, Base: &model.E2EBase{}, Gaps: gaps,
		Totals: model.E2ETotals{
			Tests: n.passed + failed + n.flaky + n.skipped + n.notRun, Passed: n.passed, Failed: failed, Flaky: &n.flaky, Skipped: n.skipped, NotRun: &n.notRun,
		},
		Failed: model.E2EFailedDelta{New: &model.E2EDelta{Count: n.fresh}, Known: &model.E2EDelta{Count: n.known}, Unknown: &model.E2EDelta{Count: n.unknown}},
	}
}

func going(tools ...model.E2EToolComparison) model.E2EComparison {
	c := compared(tools...)
	c.Running = true
	return c
}

func TestJudge(t *testing.T) {
	t.Parallel()
	n := func(v int) *int { return &v }
	none := config.TestLimits{}
	junit := suite(tally{passed: 5})
	junit.Totals.Flaky, junit.Totals.NotRun = nil, nil
	lost := model.E2EToolComparison{Framework: model.E2ECypress, Gaps: []string{model.E2EGapReport}}
	others := model.E2EComparison{Coverage: []model.CoverageNote{{Reason: model.SkipOtherNames}}}
	expired := model.E2EComparison{Coverage: []model.CoverageNote{{Reason: model.SkipExpired, Artifact: "a"}, {Reason: model.SkipExpired, Artifact: "b"}}}
	for name, tc := range map[string]struct {
		c           model.E2EComparison
		l           config.TestLimits
		state, text string
	}{
		"all passed":                      {compared(suite(tally{passed: 9})), none, stateSuccess, "9 of 9 tests passed"},
		"flaky and skipped are allowed":   {compared(suite(tally{passed: 7, flaky: 1, skipped: 2})), none, stateSuccess, "7 of 10 tests passed, 1 flaky, 2 skipped"},
		"one failed":                      {compared(suite(tally{passed: 8, known: 1})), none, stateFailure, "1 of 9 tests failed: 1 known"},
		"two tools":                       {compared(suite(tally{passed: 8, fresh: 1}), suite(tally{passed: 3, unknown: 1})), none, stateFailure, "2 of 13 tests failed: 1 new, 1 with nothing to compare with"},
		"failed at the limit":             {compared(suite(tally{passed: 8, fresh: 1, known: 1})), config.TestLimits{Failed: n(2)}, stateSuccess, "8 of 10 tests passed, 2 failed as allowed"},
		"failed over the limit":           {compared(suite(tally{passed: 8, fresh: 1, known: 2})), config.TestLimits{Failed: n(2)}, stateFailure, "3 of 11 tests failed (2 allowed): 1 new, 2 known"},
		"known failures are allowed":      {compared(suite(tally{passed: 8, known: 2})), config.TestLimits{NewFailed: n(0)}, stateSuccess, "8 of 10 tests passed, 2 failed as allowed"},
		"a new failure is not":            {compared(suite(tally{passed: 8, fresh: 1, known: 2})), config.TestLimits{NewFailed: n(0)}, stateFailure, "1 new failure (0 allowed)"},
		"nor one that nobody can judge":   {compared(suite(tally{passed: 8, unknown: 2})), config.TestLimits{NewFailed: n(0)}, stateFailure, "2 failures with nothing to compare with (0 allowed)"},
		"nor both together":               {compared(suite(tally{passed: 8, fresh: 2, unknown: 1})), config.TestLimits{NewFailed: n(2)}, stateFailure, "2 new failures and 1 with nothing to compare with (2 allowed)"},
		"both limits at once":             {compared(suite(tally{passed: 8, fresh: 1, known: 1})), config.TestLimits{Failed: n(1), NewFailed: n(0)}, stateFailure, "2 of 10 tests failed (1 allowed): 1 new, 1 known; 1 new failure (0 allowed)"},
		"a flaky limit alone":             {compared(suite(tally{passed: 8, known: 1, flaky: 1})), config.TestLimits{Flaky: n(1)}, stateFailure, "1 of 10 tests failed: 1 known"},
		"flaky over the limit":            {compared(suite(tally{passed: 8, flaky: 2})), config.TestLimits{Flaky: n(1)}, stateFailure, "2 flaky tests (1 allowed)"},
		"flaky that nobody can tell":      {compared(junit), config.TestLimits{Flaky: n(1)}, stateError, "A JUnit file does not tell which tests are flaky"},
		"flaky that nobody asks for":      {compared(junit), none, stateSuccess, "5 of 5 tests passed"},
		"a part is missing":               {compared(suite(tally{passed: 9}, model.SkipExpired)), none, stateError, "An artifact has expired"},
		"a tool is missing":               {compared(suite(tally{passed: 9}), lost), none, stateError, "Cypress: there is no report, and a job failed"},
		"a failure and a missing part":    {compared(suite(tally{passed: 8, fresh: 1}, model.SkipExpired)), none, stateFailure, "1 of 9 tests failed: 1 new; an artifact has expired"},
		"within the limits but a part is": {compared(suite(tally{passed: 8, known: 1}, model.SkipExpired)), config.TestLimits{Failed: n(1)}, stateError, "An artifact has expired"},
		"still going":                     {going(suite(tally{passed: 9}, model.E2EGapRunning)), none, statePending, "Other jobs of the run are still going"},
		"still going and already failed":  {going(suite(tally{passed: 8, fresh: 1}, model.E2EGapRunning)), none, stateFailure, "1 of 9 tests failed: 1 new; other jobs of the run are still going"},
		"still going without a report":    {going(), none, statePending, "Other jobs of the run are still going"},
		"no report":                       {compared(), none, stateError, "No browser test report was found"},
		"no report but other artifacts":   {others, none, stateError, "No browser test report was found; the artifacts of the run have names that tests.artifact_globs does not match"},
		"no report left":                  {expired, none, stateError, "No browser test report was found; an artifact has expired"},
		"no test":                         {compared(suite(tally{})), none, stateError, "The report holds no test"},
		"every test is flaky":             {compared(suite(tally{flaky: 2})), none, stateSuccess, "0 of 2 tests passed, 2 flaky"},
		"every test failed as allowed":    {compared(suite(tally{known: 2})), config.TestLimits{NewFailed: n(0)}, stateSuccess, "0 of 2 tests passed, 2 failed as allowed"},
		"nothing ran":                     {compared(suite(tally{skipped: 3})), none, stateError, "None of 3 tests ran"},
		"some did not run":                {compared(suite(tally{passed: 5, notRun: 2})), none, stateError, "2 tests did not run"},
		"some did not run after a failure": {
			compared(suite(tally{passed: 5, known: 1, notRun: 2})), config.TestLimits{NewFailed: n(0)}, stateSuccess, "5 of 8 tests passed, 1 failed as allowed, 2 did not run",
		},
	} {
		if got := judge(browserTests{c: tc.c}, tc.l); got.state != tc.state || got.text != tc.text {
			t.Errorf("%s: %q, %q, want %q, %q", name, got.state, got.text, tc.state, tc.text)
		}
	}
	if got := judge(browserTests{c: compared(suite(tally{passed: 9})), err: errors.New("403")}, none); got.state != stateError || strings.Contains(got.text, "403") {
		t.Errorf("a reading error: %+v", got)
	}
}

func TestALongStatusIsCut(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{}
	if err := postStatus(t.Context(), api, "o/r", model.Run{SHA: "abc"}, defaultStatusName, verdict{stateError, strings.Repeat("é", 200)}); err != nil {
		t.Fatal(err)
	}
	if err := postStatus(t.Context(), api, "o/r", model.Run{}, defaultStatusName, verdict{}); err == nil || len(api.calls) != 1 {
		t.Fatalf("a run without a commit: %v, %+v", err, api.calls)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(api.calls[0].body), &body); err != nil {
		t.Fatal(err)
	}
	if text := body["description"]; utf8.RuneCountInString(text) != statusTextCap || !strings.HasSuffix(text, "é…") {
		t.Errorf("description = %q", text)
	}
	if _, ok := body["target_url"]; ok {
		t.Errorf("a run without an address: %+v", body)
	}
}

func TestTheStatusIsPostedOnTheHeadCommit(t *testing.T) {
	cut, unread, silent := greenRun(), greenRun(), greenRun()
	cut.artifacts = map[string]string{"playwright-1": playwrightReport(1, 2, test("tasks.spec.ts", "Tasks", "adds a task", "passed"))}
	unread.artifacts = map[string]string{"playwright-1": unread.artifacts["playwright-report"], "playwright-2": "PK\x03\x04 cut"}
	silent.artifacts = nil
	for name, tc := range map[string]struct {
		run                fakeRun
		config             string
		state, description string
	}{
		"any failed test is a failure": {changedRun(), "{}", "failure", "3 of 6 tests failed: 1 new, 1 known, 1 with nothing to compare with"},
		"the limits of the file": {
			changedRun(), "tests:\n  limits:\n    new_failed: 1\n    flaky: 2\n", "failure", "1 new failure and 1 with nothing to compare with (1 allowed)",
		},
		"within the limits":    {changedRun(), "tests:\n  limits: { new_failed: 2 }\n", "success", "1 of 6 tests passed, 3 failed as allowed, 2 flaky"},
		"every test passed":    {greenRun(), "{}", "success", "2 of 2 tests passed"},
		"a missing shard":      {cut, "{}", "error", "Shard 2 left no report"},
		"an unread artifact":   {unread, "{}", "error", "An artifact could not be read"},
		"no report whatsoever": {silent, "{}", "error", "No browser test report was found"},
	} {
		t.Run(name, func(t *testing.T) {
			got := serveGitHub(t, baseRun(), tc.run).analyze(t, tc.config, "--status")
			body, ok := got.to("/repos/o/r/statuses/" + headSHA)
			if got.code != 0 || !ok || len(got.sent) != 1 {
				t.Fatalf("exit %d, requests %+v\n%s", got.code, got.sent, got.stderr)
			}
			if body["state"] != tc.state || body["description"] != tc.description {
				t.Errorf("status = %q, %q, want %q, %q", body["state"], body["description"], tc.state, tc.description)
			}
			if body["context"] != "mitoshi / browser tests" || body["target_url"] != "https://github.com/o/r/actions/runs/71" {
				t.Errorf("status = %+v", body)
			}
		})
	}
}

func TestTheLastJobOfARunJudgesTheOthers(t *testing.T) {
	run := greenRun()
	run.status, run.conclusion = "in_progress", ""
	run.jobs = append(run.jobs, fakeJob{"report", "in_progress", ""})
	for id, want := range map[string]string{"71": "success", "72": "pending", "": "pending"} {
		t.Setenv("GITHUB_RUN_ID", id)
		if body, _ := serveGitHub(t, baseRun(), run).analyze(t, "{}", "--status").to("/repos/o/r/statuses/" + headSHA); body["state"] != want {
			t.Errorf("run %q: status = %+v, want %s", id, body, want)
		}
	}
	t.Setenv("GITHUB_RUN_ID", "71")
	run.jobs = append(run.jobs, fakeJob{"e2e (2)", "queued", ""})
	body, _ := serveGitHub(t, baseRun(), run).analyze(t, "{}", "--status").to("/repos/o/r/statuses/" + headSHA)
	if body["state"] != "pending" || body["description"] != "Other jobs of the run are still going" {
		t.Errorf("with another open job: status = %+v", body)
	}
}

func TestAReadingErrorIsAnErrorStatusAndAnExitCode(t *testing.T) {
	run := greenRun()
	run.artifactsStatus = http.StatusForbidden
	got := serveGitHub(t, run).analyze(t, "{}", "--status")
	body, _ := got.to("/repos/o/r/statuses/" + headSHA)
	if got.code != exitFailure || body["state"] != "error" || body["description"] != "The browser test reports of the run could not be read" {
		t.Errorf("exit %d, status = %+v", got.code, body)
	}
}

func TestTheStatusIsPostedWhenTheCommentFails(t *testing.T) {
	g := serveGitHub(t, baseRun(), greenRun())
	g.pages["/repos/o/r/commits/"+headSHA+"/pulls"] = `[{"number":7}]`
	g.pages["/repos/o/r/issues/7/comments"] = `[]`
	g.fail["POST /repos/o/r/issues/7/comments"] = http.StatusForbidden
	got := g.analyze(t, "{}", "--comment", "--status", "--status-name", "shop / browser tests")
	body, _ := got.to("/repos/o/r/statuses/" + headSHA)
	if got.code != exitFailure || body["state"] != "success" || body["context"] != "shop / browser tests" {
		t.Errorf("exit %d, status = %+v\n%s", got.code, body, got.stderr)
	}
	g.fail["POST /repos/o/r/statuses/"+headSHA] = http.StatusForbidden
	if got = g.analyze(t, "{}", "--status"); got.code != exitFailure || !strings.Contains(got.stderr, "needs statuses: write") {
		t.Errorf("exit %d, %q", got.code, got.stderr)
	}
}

func TestTheStatusNeedsGitHubAndItsName(t *testing.T) {
	url := "https://github.com/o/r/actions/runs/1"
	for want, args := range map[string][]string{
		"--comment and --status need GitHub access":   {url, "--status", "--server", "https://mitoshi.example.com"},
		"--status-name needs --status":                {url, "--status-name", "shop"},
		"--status-name must hold 1 to 100 characters": {url, "--status", "--status-name", ""},
	} {
		var out, stderr strings.Builder
		if code := Main(t.Context(), args, &out, &stderr); code != 2 || !strings.Contains(stderr.String(), want) {
			t.Errorf("Main(%v) = %d, %q, want 2 and %q", args, code, stderr.String(), want)
		}
	}
}
