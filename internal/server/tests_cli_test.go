package server

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func testsWith(t *testing.T) testsTool {
	t.Helper()
	env := map[string]string{"XDG_RUNTIME_DIR": t.TempDir(), "XDG_CONFIG_HOME": t.TempDir()}
	return testsTool{getenv: func(name string) string { return env[name] }, now: time.Now}
}

func testsCommand(t *testing.T) func(args ...string) (code int, out, errs string) {
	t.Helper()
	tool := testsWith(t)
	t.Chdir(t.TempDir())
	return func(args ...string) (int, string, string) {
		var out, errs strings.Builder
		code := MainTests(tool.getenv, tool.now)(t.Context(), args, &out, &errs)
		return code, out.String(), errs.String()
	}
}

func TestTheTerminalListsTheTestsThatNeedAttention(t *testing.T) {
	run := testsCommand(t)
	h, _ := flakyServer(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	code, out, errs := run("o/r", "--server", srv.URL, "--since", "2023-11-01T00:00:00Z")
	for _, want := range []string{"o/r, since 2023-11-01T00:00:00Z\n", " in 5 runs\n", "\nFail most\n  TestWobbly\n    failed 2 of 5 times, pkg\n", "\nPass and fail on the same commit (flaky)\n  TestWobbly\n"} {
		if code != 0 || errs != "" || !strings.Contains(out, want) {
			t.Fatalf("exit %d, stderr %q, no %q in\n%s", code, errs, want, out)
		}
	}
	code, out, errs = run("--repo", "o/r", "--server", srv.URL, "--since", "2023-11-01T00:00:00Z", "--format", "json")
	var rep model.TestsReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil || code != 0 || errs != "" || len(rep.Failing) != 1 || rep.Failing[0].Name != "TestWobbly" {
		t.Errorf("as JSON: exit %d, stderr %q, %v\n%s", code, errs, err, out)
	}
	if code, out, errs = run("o/other", "--server", srv.URL); code != 1 || out != "" || !strings.Contains(errs, "does not follow o/other, or you cannot read it. mitoshi serve --repo o/other follows it") {
		t.Errorf("another repository: exit %d, %q, %q", code, out, errs)
	}
	if code, out, errs = run("o/r", "--server", srv.URL, "--since", "yesterday"); code != 1 || out != "" || !strings.Contains(errs, "since") {
		t.Errorf("a wrong time: exit %d, %q, %q", code, out, errs)
	}
}

func TestTheListOfTestsWaitsForTheReportsThatAreStillRead(t *testing.T) {
	t.Parallel()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_ = json.NewEncoder(w).Encode(model.TestsReport{Coverage: model.TestsCoverage{RunsConsidered: 4, Pending: 3 - asked, Globs: []string{"*junit*"}}})
	}))
	defer srv.Close()
	var out, errs strings.Builder
	err := testList{testsTool: testsWith(t), repo: "o/r", since: "7d", server: srv.URL, pause: time.Millisecond}.print(t.Context(), &out, &errs)
	if want := "o/r, the last 7 days\n\nNone of 4 runs kept a test report. Upload one with actions/upload-artifact under\na name that matches *junit*.\n"; err != nil || asked != 3 || out.String() != want {
		t.Errorf("%v, %d requests\n%s\nwant\n%s", err, asked, out.String(), want)
	}
	if strings.Count(errs.String(), "\n") != 1 || !strings.Contains(errs.String(), "still reads the test reports of 2 runs") {
		t.Errorf("while it waits: %q", errs.String())
	}
}

func TestAListOfTestsThatCannotBeReadSaysWhatToDo(t *testing.T) {
	run := testsCommand(t)
	here := testList{repo: "o/r", server: local.DefaultServer}
	if err := here.explain(&net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}); !strings.Contains(err.Error(), "Start mitoshi serve --repo o/r in another terminal") {
		t.Errorf("no server: %v", err)
	}
	if err := errors.New("odd"); !errors.Is(here.explain(err), err) {
		t.Errorf("another error becomes %v", here.explain(err))
	}
	for want, args := range map[string][]string{
		`a repository is written owner/name, not "list".`: {"list"},
		"it takes one repository, as owner/name.":         {"o/r", "o/web"},
		"--format is one of table, json.":                 {"o/r", "--format", "go"},
		"--store goes with quarantine list.":              {"o/r", "--store", "memory"},
		"name a repository, as owner/name: ":              nil,
	} {
		if code, out, errs := run(args...); code != 2 || out != "" || !strings.Contains(errs, want) {
			t.Errorf("%q: exit %d, %q, %q, want %q", args, code, out, errs, want)
		}
	}
}
