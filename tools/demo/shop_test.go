package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
)

const shopTimes = `
Install 0 6 78 success: Set up job 2, Get the code 4, Set up Node 5, Install packages 58, Save the cache 2, Complete job 1
Lint 78 82 134 success: Set up job 2, Get the code 3, Set up Node 4, Restore packages 6, Run the linter 35, Complete job 2
Type check 78 83 147 success: Set up job 2, Get the code 3, Set up Node 4, Restore packages 6, Check the types 47, Complete job 2
Unit tests 78 82 248 success: Set up job 2, Get the code 3, Set up Node 4, Restore packages 6, Run the unit tests 148, Save the report 2, Complete job 1
Build 78 84 222 success: Set up job 2, Get the code 3, Set up Node 4, Restore packages 6, Build the shop 114, Save the build 8, Complete job 1
API tests 222 263 448 success: Set up job 2, Get the code 3, Set up Node 4, Restore packages 6, Start the database 21, Run the API tests 146, Save the report 2, Complete job 1
Docker image 222 230 381 success: Set up job 2, Get the code 3, Set up Docker 9, Build the image 129, Save the image 7, Complete job 1
Browser tests 222 227 935 failure: Set up job 2, Get the code 5, Set up Node 4, Install packages 61, Install the browser 33, Start the shop 11, Run the browser tests 583, Save the report 8, Complete job 1
Deploy preview 935 - 935 skipped:
All checks 935 938 944 failure: Set up job 2, Check the other jobs 3, Complete job 1
`

var remembered = sync.OnceValues(func() (*writer, error) {
	w, err := simulated()
	if err != nil {
		return nil, err
	}
	past := newWriter(w, committed).remembering(w.repo(shopRepo))
	return past, past.err
})

func shopPast(t *testing.T) *writer {
	t.Helper()
	past, err := remembered()
	if err != nil {
		t.Fatal(err)
	}
	return &writer{w: past.w, handler: past.handler}
}

func shopWriter(t *testing.T) (*writer, *simRun) {
	t.Helper()
	w, err := simulated()
	if err != nil {
		t.Fatal(err)
	}
	s := w.runs[savedCardRun]
	if s == nil {
		t.Fatalf("no run has the id %d", savedCardRun)
	}
	return newWriter(w, committed), s
}

func answer[V any](t *testing.T, g *writer, path string, params ...string) V {
	t.Helper()
	var out V
	body := g.get(path, append([]string{"repo", shopRepo, "id", strconv.Itoa(savedCardRun), "attempt", "1"}, params...)...)
	if g.err != nil {
		t.Fatal(g.err)
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheShopRunKeepsItsTimes(t *testing.T) {
	t.Parallel()
	_, s := shopWriter(t)
	at := func(moment *time.Time) string {
		if moment == nil {
			return "-"
		}
		return strconv.FormatFloat(moment.Sub(s.run.CreatedAt).Seconds(), 'f', -1, 64)
	}
	got := "\n"
	for _, j := range s.run.Jobs {
		var steps []string
		for _, step := range j.Steps {
			steps = append(steps, fmt.Sprintf("%s %g", step.Name, lasted(step)))
		}
		got += strings.TrimSpace(fmt.Sprintf("%s %s %s %s %s: %s", j.Name, at(&j.CreatedAt), at(j.StartedAt), at(j.CompletedAt), j.Conclusion, strings.Join(steps, ", "))) + "\n"
	}
	if got != shopTimes {
		t.Errorf("the jobs are\n%s\nwant\n%s", got, shopTimes)
	}
	r := s.run
	if r.Number != 3406 || r.Title != "Pay with a saved card" || r.Branch != savedCard || r.Actor != "ines" || at(r.CompletedAt) != "944" || r.Conclusion != model.ConclusionFailure {
		t.Errorf("run %d %q of %s on %s ended %s after %s s", r.Number, r.Title, r.Actor, r.Branch, r.Conclusion, at(r.CompletedAt))
	}
}

func TestTheShopRunSaysWhatBrokeFirst(t *testing.T) {
	t.Parallel()
	g, s := shopWriter(t)
	names := map[int64]string{}
	for _, j := range s.run.Jobs {
		names[j.ID] = j.Name
	}
	got := answer[model.Diagnosis](t, g, "run/diagnosis").Failures
	if len(got) != 2 {
		t.Fatalf("%d failures, want 2: %+v", len(got), got)
	}
	first, after := got[0], got[1]
	if first.Kind != model.FailTest || first.Tool != "playwright" || first.Test != declinedCard.test || first.File != "tests/checkout.spec.ts" || first.Line != 41 || names[first.JobID] != "Browser tests" {
		t.Errorf("first = %s %s %q at %s:%d in %s", first.Kind, first.Tool, first.Test, first.File, first.Line, names[first.JobID])
	}
	for _, said := range []string{"Order confirmed", "Card declined"} {
		if !strings.Contains(first.Message, said) {
			t.Errorf("message %q does not say %q", first.Message, said)
		}
	}
	if after.Kind != model.FailGate || names[after.JobID] != "All checks" || !slices.Equal(after.Upstream, []string{first.ID}) {
		t.Errorf("then = %s of %s after %v, want the gate after %s", after.Kind, names[after.JobID], after.Upstream, first.ID)
	}
}

func TestTheShopRunTellsHitsFromMisses(t *testing.T) {
	t.Parallel()
	g, _ := shopWriter(t)
	got := map[string][]string{}
	for _, j := range answer[api.RunCaches](t, g, "run/cache").Jobs {
		for _, u := range j.Uses {
			got[j.Name] = append(got[j.Name], string(u.Result))
		}
	}
	for _, name := range []string{"Lint", "Type check", "Unit tests", "Build", "API tests"} {
		if !slices.Equal(got[name], []string{"exact"}) {
			t.Errorf("%s: %v, want one hit", name, got[name])
		}
	}
	for _, name := range []string{"Browser tests", "Docker image"} {
		if !slices.Equal(got[name], []string{"missed"}) {
			t.Errorf("%s: %v, want one miss", name, got[name])
		}
	}
}

func TestTheShopRunHoldsItsTests(t *testing.T) {
	t.Parallel()
	g := shopPast(t)
	report := answer[model.E2ERunReport](t, g, "run/e2e")
	totals := map[string]string{}
	for _, r := range report.Runs {
		flaky := 0
		if r.Totals.Flaky != nil {
			flaky = *r.Totals.Flaky
		}
		totals[r.Framework] = fmt.Sprintf("%d tests, %d passed, %d failed, %d flaky", r.Totals.Tests, r.Totals.Passed, r.Totals.Failed, flaky)
		for _, x := range r.Tests {
			if r.Framework != model.E2EPlaywright || x.Outcome == model.E2EPassed {
				continue
			}
			d := answer[model.E2ETestDetail](t, g, "run/e2e/test", "test", x.ID)
			media := 0
			for _, a := range d.Attempts {
				media += len(a.Media)
			}
			if media == 0 {
				t.Errorf("%v has no picture", x.TitlePath)
			}
			if x.Outcome == model.E2EFailed && x.Failure != model.E2EFailureNew {
				t.Errorf("%v is %q, though it passes on the main branch", x.TitlePath, x.Failure)
			}
		}
	}
	want := map[string]string{
		model.E2EPlaywright: "148 tests, 146 passed, 1 failed, 1 flaky",
		"jest":              "612 tests, 612 passed, 0 failed, 0 flaky",
		"node":              "84 tests, 84 passed, 0 failed, 0 flaky",
	}
	for tool, totalsOf := range want {
		if totals[tool] != totalsOf {
			t.Errorf("%s: %q, want %q (all: %v)", tool, totals[tool], totalsOf, totals)
		}
	}
}

func TestThePullRequestOfTheShopAddsOneTestAndBreaksAnother(t *testing.T) {
	t.Parallel()
	titles := func(d *model.E2EDelta) (out []string) {
		if d != nil {
			for _, x := range d.Tests {
				out = append(out, strings.Join(x.TitlePath, " › "))
			}
		}
		return out
	}
	for _, r := range answer[model.E2EComparison](t, shopPast(t), "run/e2e/compare").Runs {
		var broken, added, late []string
		if r.Framework == model.E2EPlaywright {
			broken, added, late = []string{declinedCard.test}, []string{addedTest}, []string{lateSearch.test}
		}
		if got := titles(r.Failed.New); !slices.Equal(got, broken) {
			t.Errorf("%s broke %v, want %v", r.Framework, got, broken)
		}
		if got := titles(r.Added); !slices.Equal(got, added) {
			t.Errorf("%s has %v added, want %v", r.Framework, got, added)
		}
		if got := titles(r.Flaky.Known); !slices.Equal(got, late) || len(titles(r.Flaky.New)) > 0 {
			t.Errorf("%s has %v flaky as on the main branch and %v flaky for the first time, want %v and none", r.Framework, got, titles(r.Flaky.New), late)
		}
	}
}

func TestTheShopRemembersWhatItsTestsDidBefore(t *testing.T) {
	t.Parallel()
	g, s := shopWriter(t)
	past := shopPast(t)
	rec, err := g.w.E2EReport(context.Background(), s.run, nil)
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]string{}
	for _, x := range rec.Runs {
		for _, test := range x.Tests {
			if test.Test.Outcome == model.E2EPassed {
				continue
			}
			var h model.E2EHistory
			if err := json.Unmarshal(past.get(pastFolder, "repo", shopRepo, "test", test.Test.ID), &h); err != nil {
				t.Fatal(err, past.err)
			}
			outcomes := make([]string, 0, len(h.Results))
			for _, one := range h.Results {
				outcomes = append(outcomes, string(one.Outcome))
			}
			said[strings.Join(test.Test.TitlePath, " > ")] = strings.Join(outcomes, " ")
			if h.Results[0].RunID != savedCardRun {
				t.Errorf("%v starts at run %d", test.Test.TitlePath, h.Results[0].RunID)
			}
		}
	}
	runs := 0
	for _, x := range g.w.repo(shopRepo).runs {
		if slices.ContainsFunc(g.w.uploads[x.run.ID], func(u upload) bool { return u.report != nil }) {
			runs++
		}
	}
	if got := said["Checkout > pays with a saved card"]; runs < 40 || got != "failed"+strings.Repeat(" passed", runs-1) {
		t.Errorf("in %d runs with tests the saved card did %q", runs, got)
	}
	if got := said["Search > finds a product by its name"]; strings.Count(got, "flaky") < 2 || strings.Count(got, "passed") < 10 || strings.Contains(got, "failed") {
		t.Errorf("the search did %q", got)
	}
}

func TestTheShopTellsEveryTestOnceForTwoOrders(t *testing.T) {
	t.Parallel()
	past := shopPast(t)
	g, r := &writer{w: past.w, past: past}, past.w.repo(shopRepo)
	var fleet model.E2EFleet
	g.read(g.whole(r, "e2e", "repo", shopRepo, "since", window), &fleet)
	every := g.everyTest(r, []string{"repo", shopRepo, "since", window})
	slowest := g.everyTest(r, []string{"repo", shopRepo, "since", window, "sort", e2estats.SortSlowest})
	if g.err != nil {
		t.Fatal(g.err)
	}
	if len(every.Tests) != every.Total || every.Total < 844 || fleet.RunCount != len(fleet.Runs) {
		t.Errorf("%d of %d tests and %d of %d runs are listed", len(every.Tests), every.Total, len(fleet.Runs), fleet.RunCount)
	}
	took := func(s model.E2ETestStat) int64 {
		if s.P95MS == nil {
			return 0
		}
		return *s.P95MS
	}
	slices.SortStableFunc(every.Tests, func(a, b model.E2ETestStat) int { return cmp.Compare(took(b), took(a)) })
	for i, s := range every.Tests {
		if s.ID != slowest.Tests[i].ID {
			t.Fatalf("place %d of the slowest is %v, the server says %v", i, s.TitlePath, slowest.Tests[i].TitlePath)
		}
	}
}

func TestThePagesAroundTheShopRunAgreeWithIt(t *testing.T) {
	t.Parallel()
	g, s := shopWriter(t)
	red := 0
	for _, j := range s.run.Jobs {
		if j.Conclusion == model.ConclusionFailure {
			red++
		}
	}
	jobs := float64(len(s.run.Jobs))
	want := map[string]any{
		"repo": shopRepo, "id": float64(s.run.ID), "attempt": 1.0, "number": float64(s.run.Number), "workflow": s.run.Workflow, "title": s.run.Title, "branch": s.run.Branch,
		"status": string(s.run.Status), "conclusion": string(s.run.Conclusion), "jobs_done": jobs, "jobs_total": jobs, "jobs_failed": float64(red),
		"started_at": s.run.CreatedAt.Format(time.RFC3339), "ended_at": s.run.CompletedAt.Format(time.RFC3339),
	}
	var followed struct{ Follows []map[string]any }
	if err := readJSON(filepath.Join(committed, "follows.json"), &followed); err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(followed.Follows, func(f map[string]any) bool { return f["id"] == want["id"] })
	if at < 0 {
		t.Fatal("nobody follows the run")
	}
	for key, v := range want {
		if got := followed.Follows[at][key]; got != v {
			t.Errorf("the followed run says %s = %v, want %v", key, got, v)
		}
	}
	var pull model.PRRuns
	if err := json.Unmarshal(g.get("pr/runs", "repo", shopRepo, "number", "2301"), &pull); err != nil || g.err != nil {
		t.Fatal(err, g.err)
	}
	if len(pull.Commits) != 4 || pull.More {
		t.Fatalf("the pull request lists %+v", pull)
	}
	for i, c := range pull.Commits {
		if newest := i == 0; c.Subject == "" || len(c.Runs) != 1 || c.Head != newest || (c.Runs[0].ID == s.run.ID) != newest {
			t.Errorf("push %d is %+v", i, c)
		}
	}
}

func TestTheShopSpeaksPlainWords(t *testing.T) {
	t.Parallel()
	_, s := shopWriter(t)
	plain := regexp.MustCompile(`^[A-Z][A-Za-z ]+$`)
	for _, j := range s.run.Jobs {
		names := []string{j.Name}
		for _, step := range j.Steps {
			names = append(names, step.Name)
		}
		for _, name := range names {
			if !plain.MatchString(name) {
				t.Errorf("%q is no plain name", name)
			}
		}
	}
}

func filesUnder(dir string) (map[string][]byte, error) {
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(dir, file)
		if err == nil {
			out[filepath.ToSlash(name)], err = os.ReadFile(file)
		}
		return err
	})
	return out, err
}

func TestOneRepositoryLeavesTheFilesOfTheOthersAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(committed)); err != nil {
		t.Fatal(err)
	}
	others := []string{"runs.json", "prs.json", "fleet/vxc/run.json", "pr/431.json"}
	for _, name := range others {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("somebody works on it"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before, err := filesUnder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(dir, "no-such-repository", io.Discard); err == nil {
		t.Error("a repository that is not in the fleet was accepted")
	}
	if err := run(dir, shopName, io.Discard); err != nil {
		t.Fatal(err)
	}
	after, err := filesUnder(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range before {
		if !bytes.Equal(after[name], data) {
			t.Errorf("%s changed", name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%s is new", name)
		}
	}
}
