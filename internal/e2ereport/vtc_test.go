package e2ereport

import (
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const vtcShard = `{
  "schema": 1, "runner": "cypress", "runner_version": "16.6.0",
  "browser": {"name": "electron", "version": "150.0.7871.250"}, "shard": 1, "of": 3,
  "specs": [
    {"path": "cypress/e2e/cart.cy.js", "ms": 9000, "started_at": "2026-12-21T20:53:51.55Z", "ended_at": "2026-12-21T20:54:00.55Z",
     "video": "results-files/videos/cart.cy.js.mp4",
     "screenshots": [{"path": "results-files/screenshots/cart.cy.js/Cart -- pays (failed).png"}],
     "tests": [
       {"name": "Cart adds", "title": ["Cart", "adds"], "result": "pass", "state": "passed", "ms": 900, "attempts": ["failed", "passed"]},
       {"name": "Cart pays", "title": ["Cart", "pays"], "result": "fail", "state": "failed", "ms": 50, "attempts": ["failed"], "message": "AssertionError: no"},
       {"name": "Cart later", "title": ["Cart", "later"], "result": "skip", "state": "pending"}]},
    {"path": "cypress/e2e/login.cy.js", "started_at": "2026-12-21T20:54:01Z", "ended_at": "2026-12-21T20:54:03Z", "error": "the spec did not compile", "tests": []}
  ]
}`

const vtcJUnit = `<testsuites><testsuite name="cypress/e2e/cart.cy.js" file="cypress/e2e/cart.cy.js">
<testcase name="Cart adds" classname="cypress/e2e/cart.cy.js" file="cypress/e2e/cart.cy.js" time="0.9"/>
<testcase name="Cart pays" classname="cypress/e2e/cart.cy.js" file="cypress/e2e/cart.cy.js" time="0.05"><failure message="no">no</failure></testcase>
</testsuite></testsuites>`

const snippetFile = `{"schema":"mitoshi.cypress/1","cypress":"16.6.0","browser":"electron","spec":"cypress/e2e/cart.cy.js",
"tests":[{"title":["Cart","adds"],"state":"passed","duration_ms":900,"error":"","attempts":[{"state":"failed"},{"state":"passed"}]}],"screenshots":[],"video":"","error":""}`

func TestVTCResultsCountOnceAndKeepWhatTheyTell(t *testing.T) {
	t.Parallel()
	a := &Artifact{ID: 7, Name: "cypress-shard-1", Size: 100}
	c := newCollector(a)
	c.file(strings.NewReader(vtcJUnit), "1/junit.xml")
	c.file(strings.NewReader(snippetFile), "1/cart.json")
	c.file(strings.NewReader(vtcShard), "1/results.json")
	a.Files = []Entry{
		{Name: "1/results-files/videos/cart.cy.js.mp4", Size: 5}, {Name: "2/results-files/videos/cart.cy.js.mp4", Size: 6},
		{Name: "1/results-files/screenshots/cart.cy.js/Cart -- pays (failed).png", Size: 4},
	}
	if len(a.Reports) != 3 {
		t.Fatalf("reports = %d, notes %v", len(a.Reports), a.Notes)
	}
	runs, notes := Build("k", []*Artifact{a})
	run := runs[0].Run
	if run.Totals.Tests != 4 || *run.Totals.Flaky != 1 || run.Totals.Failed != 2 || run.Totals.Skipped != 1 || run.Errors != 0 {
		t.Errorf("totals = %+v, errors %d", run.Totals, run.Errors)
	}
	if run.Shards == nil || run.Shards.Total != 3 || !slices.Equal(run.Shards.Reported, []int{2}) || !slices.Equal(run.Shards.Missing, []int{1, 3}) {
		t.Errorf("shards = %+v", run.Shards)
	}
	if slices.ContainsFunc(notes, func(n model.CoverageNote) bool { return n.Reason == model.SkipDuplicateTest }) {
		t.Errorf("notes = %v", notes)
	}
	if *run.DurationMS != 11450 {
		t.Errorf("duration = %d", *run.DurationMS)
	}
	for _, x := range runs[0].Tests {
		if x.Test.Duplicate || !slices.Equal(x.Test.Shards, []int{2}) {
			t.Errorf("%v: duplicate %v, shards %v", x.Test.TitlePath, x.Test.Duplicate, x.Test.Shards)
		}
		if x.Test.TitlePath[len(x.Test.TitlePath)-1] == "pays" && (len(x.Attempts[0].Media) != 1 || !x.Attempts[0].Media[0].Available) {
			t.Errorf("screenshot = %+v", x.Attempts[0].Media)
		}
	}
	video := runs[0].SpecMedia[SpecKey("electron", "cypress/e2e/cart.cy.js")]
	if len(video) != 1 || video[0].Loc.Entry != "1/results-files/videos/cart.cy.js.mp4" {
		t.Errorf("video = %+v", video)
	}
}

func TestASpecThatNeverRanIsOneFailedTest(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in            string
		tests, errors int
		outcome       model.E2EOutcome
		title, text   string
	}{
		"vtc":            {`{"schema":1,"runner":"cypress","specs":[{"path":"e2e/a.cy.js","error":"it does not compile","tests":[]}]}`, 1, 0, model.E2EFailed, "e2e/a.cy.js", "it does not compile"},
		"the snippet":    {`{"schema":"mitoshi.cypress/1","error":"it does not compile","tests":[],"spec":"e2e/a.cy.js"}`, 1, 0, model.E2EFailed, "e2e/a.cy.js", "it does not compile"},
		"after its test": {`{"schema":1,"runner":"cypress","specs":[{"path":"e2e/a.cy.js","tests":[{"title":["a"],"state":"passed"}],"error":"the browser died"}]}`, 1, 1, model.E2EPassed, "a", ""},
		"an empty spec":  {`{"schema":1,"runner":"cypress","shard":0,"of":1,"specs":[{"path":"e2e/a.cy.js","tests":[]}]}`, 0, 0, "", "", ""},
	} {
		r, _ := run(t, collect(t, 1, "cypress", archive(t, map[string]string{"results.json": c.in})))
		if r.Run.Totals.Tests != c.tests || r.Run.Errors != c.errors {
			t.Errorf("%s: totals %+v, errors %d", name, r.Run.Totals, r.Run.Errors)
		}
		if c.tests == 0 {
			continue
		}
		got, text := r.Tests[0], ""
		if errs := got.Attempts[0].Errors; len(errs) > 0 {
			text = errs[0].Message
		}
		if got.Test.DurationMS != nil || got.Attempts[0].DurationMS != nil {
			t.Errorf("%s: nothing in the file says how long it took: %+v", name, got)
		}
		if got.Test.Outcome != c.outcome || got.Test.Spec != "e2e/a.cy.js" || !slices.Equal(got.Test.TitlePath, []string{c.title}) || text != c.text {
			t.Errorf("%s: %+v with the text %q", name, got.Test, text)
		}
	}
}

func TestVTCResultsOfAnotherRunnerOrVersion(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in      string
		reports int
		note    string
	}{
		"pytest":        {`{"schema": 1, "runner": "junit", "specs": []}`, 0, ""},
		"later version": {`{"schema": 2, "runner": "cypress", "specs": "changed"}`, 0, model.SkipFailed},
		"same shape":    {`{"schema": 2, "runner": "cypress", "specs": []}`, 0, model.SkipUnknownVersion},
		"empty shard":   {`{"schema": 1, "runner": "cypress", "shard": 2, "of": 3, "specs": []}`, 1, ""},
	} {
		a := &Artifact{Name: "cypress"}
		newCollector(a).file(strings.NewReader(c.in), "results.json")
		got := ""
		if len(a.Notes) > 0 {
			got = a.Notes[0].Reason
		}
		if len(a.Reports) != c.reports || got != c.note {
			t.Errorf("%s: %d reports, note %q", name, len(a.Reports), got)
		}
	}
}
