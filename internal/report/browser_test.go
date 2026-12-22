package report

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func test(spec, group, title string, results ...string) pwTest {
	return pwTest{spec: spec, group: group, title: title, results: results, err: "Error: expect(locator).toBeVisible() failed\n\nLocator: getByText('Buy milk')"}
}

func baseRun() fakeRun {
	return fakeRun{
		id: 70, attempt: 1, number: 12, branch: "main", sha: "a1", event: "push", status: "completed", conclusion: "failure", created: "2026-12-20T09:00:00Z",
		jobs: []fakeJob{{"e2e", "completed", "failure"}},
		artifacts: map[string]string{"playwright-report": playwrightReport(0, 0,
			test("tasks.spec.ts", "Tasks", "adds a task", "passed"), test("tasks.spec.ts", "Tasks", "deletes a task", "failed"),
			test("tasks.spec.ts", "Tasks", "renames a task", "failed"), test("filters.spec.ts", "Filters", "filters by tag", "passed"),
			test("filters.spec.ts", "Filters", "sorts by date", "failed", "passed"), test("filters.spec.ts", "Filters", "keeps the old filter", "passed"),
		)},
	}
}

func headRun(tests ...pwTest) fakeRun {
	return fakeRun{
		id: 71, attempt: 1, number: 13, branch: "feature", sha: headSHA, event: "pull_request", status: "completed", conclusion: "failure", created: "2026-12-20T10:00:00Z",
		pulls: `[{"number":7,"base":{"ref":"main","repo":{"url":"API/repos/o/r"}}}]`, jobs: []fakeJob{{"e2e", "completed", "failure"}},
		artifacts: map[string]string{"playwright-report": playwrightReport(0, 0, tests...)},
	}
}

func changedRun() fakeRun {
	return headRun(
		test("tasks.spec.ts", "Tasks", "adds a task", "failed"), test("tasks.spec.ts", "Tasks", "deletes a task", "failed"),
		test("tasks.spec.ts", "Tasks", "renames a task", "passed"), test("filters.spec.ts", "Filters", "filters by tag", "failed", "passed"),
		test("filters.spec.ts", "Filters", "sorts by date", "failed", "passed"), test("tags.spec.ts", "Tags", "adds a tag", "failed"),
	)
}

func greenRun() fakeRun {
	r := headRun(test("tasks.spec.ts", "Tasks", "adds a task", "passed"), test("tasks.spec.ts", "Tasks", "renames a task", "passed"))
	r.conclusion, r.jobs[0].conclusion = "success", "success"
	return r
}

func TestTheCommentSaysWhatAChangeDidToTheBrowserTests(t *testing.T) {
	want, err := os.ReadFile("testdata/browser.golden.md")
	if err != nil {
		t.Fatal(err)
	}
	g := serveGitHub(t, baseRun(), changedRun())
	g.pages["/repos/o/r/commits/"+headSHA+"/pulls"] = `[{"number":7}]`
	g.pages["/repos/o/r/issues/7/comments"] = `[]`
	summary := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	got := g.analyze(t, "{}", "--comment", "--summary", "--format", "md")
	body, ok := got.to("/repos/o/r/issues/7/comments")
	if got.code != 0 || !ok || len(got.sent) != 1 {
		t.Fatalf("exit %d, requests %+v\n%s", got.code, got.sent, got.stderr)
	}
	if !strings.HasPrefix(body["body"], Marker+"\n"+string(want)+"### **E2E** · failure") {
		t.Errorf("--- got ---\n%s\n--- want ---\n%s", body["body"], want)
	}
	written, _ := os.ReadFile(summary)
	if Marker+"\n"+got.out != body["body"] || string(written) != got.out+"\n" {
		t.Error("the comment, the step summary and --format md differ")
	}
}

func TestARunWithoutBrowserTestsKeepsItsComment(t *testing.T) {
	run := changedRun()
	run.artifacts = map[string]string{"coverage": "{}"}
	g := serveGitHub(t, run)
	if got := g.analyze(t, "{}", "--format", "md"); got.code != 0 || !strings.HasPrefix(got.out, "### **E2E** · failure") {
		t.Errorf("exit %d\n%s%s", got.code, got.out, got.stderr)
	}
	if got := g.analyze(t, "{}", "--format", "md", "--status"); !strings.HasPrefix(got.out, "### Browser tests: no report\n\nNo browser test report was found in [this run]") {
		t.Errorf("with a status the missing report must be told:\n%s", got.out)
	}
}

func TestReportsThatCannotBeReadDoNotStopTheComment(t *testing.T) {
	run := changedRun()
	run.artifactsStatus = http.StatusForbidden
	g := serveGitHub(t, run)
	got := g.analyze(t, "{}", "--format", "md")
	if got.code != 0 || !strings.HasPrefix(got.out, "### Browser tests: not available\n") || !strings.Contains(got.out, "### **E2E** · failure") {
		t.Errorf("exit %d\n%s", got.code, got.out)
	}
	if !strings.Contains(got.stderr, "the browser tests of the run are not available") {
		t.Errorf("the reason is lost: %q", got.stderr)
	}
}

func TestTheCommentOfAForkGoesToItsPullRequest(t *testing.T) {
	run := greenRun()
	run.pulls = ""
	g := serveGitHub(t, baseRun(), run)
	g.pages["/repos/o/r/commits/"+headSHA+"/pulls"] = `[]`
	g.pages["/repos/o/r/pulls"] = `[{"number":9,"state":"open","created_at":"2026-12-20T08:00:00Z","head":{"ref":"feature","sha":"` + headSHA + `"},"base":{"ref":"main"}}]`
	g.pages["/repos/o/r/issues/9/comments"] = `[]`
	got := g.analyze(t, "{}", "--comment")
	if body, ok := got.to("/repos/o/r/issues/9/comments"); !ok || !strings.Contains(body["body"], "### Browser tests: no failed test, 1 fixed") {
		t.Errorf("exit %d, requests %+v\n%s", got.code, got.sent, got.stderr)
	}
	g.pages["/repos/o/r/pulls"], g.sent = `[]`, nil
	if got = g.analyze(t, "{}", "--comment"); got.code != 0 || len(got.sent) != 0 {
		t.Errorf("a run of no pull request: exit %d, requests %+v", got.code, got.sent)
	}
}

type countingViewer struct{ reads *int }

func (countingViewer) RunView(context.Context, string, int64, int) (model.RunView, error) {
	return model.RunView{}, nil
}

func (v countingViewer) BrowserTests(context.Context, model.Run) (model.E2EComparison, error) {
	*v.reads++
	return model.E2EComparison{}, nil
}

func TestOnlyTheCommandsThatShowBrowserTestsReadThem(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		o     options
		reads int
	}{
		{options{format: "json"}, 0},
		{options{format: "prompt"}, 0},
		{options{format: "md"}, 1},
		{options{format: "json", summary: true}, 1},
		{options{format: "json", comment: true}, 1},
		{options{format: "json", status: true}, 1},
	} {
		reads := 0
		if tc.o.browserTests(t.Context(), countingViewer{&reads}, model.Run{}); reads != tc.reads {
			t.Errorf("%+v: %d reads, want %d", tc.o, reads, tc.reads)
		}
	}
}

func jobsOf(states ...model.Status) []model.Job {
	var out []model.Job
	for _, s := range states {
		out = append(out, model.Job{Status: s})
	}
	return out
}

func TestARunIsOverWhenOnlyItsOwnJobIsOpen(t *testing.T) {
	t.Parallel()
	done, open := model.StatusCompleted, model.StatusInProgress
	for name, tc := range map[string]struct {
		jobs []model.Job
		here string
		over bool
	}{
		"only this job is open":  {jobsOf(done, open), "5", true},
		"another job is open":    {jobsOf(done, open, open), "5", false},
		"the command is outside": {jobsOf(done, open), "6", false},
		"no job is known":        {nil, "5", false},
	} {
		run := model.Run{RunRef: model.RunRef{ID: 5}, Status: open, Jobs: tc.jobs}
		if got := settled(run, tc.here).Status == done; got != tc.over {
			t.Errorf("%s: over = %v, want %v", name, got, tc.over)
		}
	}
}
