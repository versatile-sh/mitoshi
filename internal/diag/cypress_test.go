package diag

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func cypressFailures(t *testing.T, name string) []model.Failure {
	t.Helper()
	job := model.Job{ID: 7, Conclusion: model.ConclusionFailure, Steps: []model.Step{{Number: 5, Name: "Run the browser tests", Conclusion: model.ConclusionFailure}}}
	return Diagnose(Input{Job: job, Log: model.JobLog{Text: read(t, name)}})
}

func TestCypressNamesTheTestThatFailed(t *testing.T) {
	t.Parallel()
	got := cypressFailures(t, "cypress.log")
	check(t, got, []want{{model.FailTest, "cypress", "checkout › shows the total", "cypress/e2e/checkout.cy.js", 4, "checkout › shows the total failed"}})
	if want := "Timed out retrying after 500ms: expected '42', received '41'"; got[0].Message != want {
		t.Errorf("message = %q, want %q", got[0].Message, want)
	}
	if head := strings.TrimSpace(got[0].Excerpt[0]); head != "1) checkout" {
		t.Errorf("the excerpt starts with %q, want the head of the test", head)
	}
}

func TestCypressFileThatDoesNotLoadAndHookThatFails(t *testing.T) {
	t.Parallel()
	got := cypressFailures(t, "cypress-broken.log")
	check(t, got, []want{
		{model.FailBuild, "cypress", "", "cypress/e2e/broken.cy.js", 0, "Cypress could not load cypress/e2e/broken.cy.js"},
		{model.FailTest, "cypress", `session › "before all" hook for "opens"`, "cypress/e2e/session.cy.js", 3, ""},
	})
	for i, part := range []string{"Unexpected token (2:0)", "Error: no session"} {
		if !strings.Contains(got[i].Message, part) {
			t.Errorf("[%d] message = %q, want it to say %q", i, got[i].Message, part)
		}
	}
}

func TestMochaWithoutCypress(t *testing.T) {
	t.Parallel()
	seg := Segment{First: 1, Failed: true, Lines: strings.Split(`  basket
    1) adds a product


  0 passing (12ms)
  1 failing

  1) basket
       adds a product:

      AssertionError [ERR_ASSERTION]: Expected values to be strictly equal:

1 !== 2

      + expected - actual

      -1
      +2

      at Context.<anonymous> (test/basket.test.js:7:12)
      at process.processImmediate (node:internal/timers:476:21)`, "\n")}
	got := parseMocha(seg)
	check(t, got, []want{{model.FailTest, "mocha", "basket › adds a product", "test/basket.test.js", 7, "basket › adds a product failed"}})
	if want := "AssertionError [ERR_ASSERTION]: Expected values to be strictly equal: expected 2, received 1"; got[0].Message != want {
		t.Errorf("message = %q, want %q", got[0].Message, want)
	}
}
