package e2ereport

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const realResult = "cypress/1-2-2818-0821f933929c7c6f.json"

func golden(t testing.TB, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestARealPlaywrightRunKeepsItsComparisons(t *testing.T) {
	t.Parallel()
	one := collect(t, 1, "blob-report-1", archive(t, map[string]string{"report-1.zip": golden(t, "playwright/report-1.zip")}))
	two := collect(t, 2, "blob-report-2", archive(t, map[string]string{"report-2.zip": golden(t, "playwright/report-2.zip")}))
	got, notes := run(t, one, two)
	totals := got.Run.Totals
	if totals.Tests != 16 || totals.Passed != 8 || totals.Failed != 4 || *totals.Flaky != 2 || totals.Skipped != 2 || *totals.NotRun != 0 {
		t.Errorf("totals = %+v", totals)
	}
	if s := got.Run.Shards; s == nil || s.Total != 3 || !slices.Equal(s.Reported, []int{1, 2}) || !slices.Equal(s.Missing, []int{3}) || !hasNote(notes, model.SkipMissingShard, 3) {
		t.Errorf("shards = %+v, notes = %+v", s, notes)
	}
	for _, project := range []string{"desktop", "phone"} {
		look := find(t, got, project, "keeps the look of the page @visual")
		if look.Test.Spec != "look.spec.ts" || look.Test.Outcome != model.E2EFailed || len(look.Attempts) != 3 {
			t.Fatalf("%s: %+v with %d attempts", project, look.Test, len(look.Attempts))
		}
		for _, a := range look.Attempts {
			var roles []string
			for _, m := range a.Media {
				if m.Role != "" && m.Available && m.Loc.Inner != "" {
					roles = append(roles, m.Role)
				}
			}
			slices.Sort(roles)
			if !slices.Equal(roles, []string{model.E2ERoleActual, model.E2ERoleDiff, model.E2ERoleExpected}) {
				t.Errorf("%s, retry %d: comparison = %v of %+v", project, a.Retry, roles, a.Media)
			}
		}
		wrong := find(t, got, project, "knows that the discount is wrong")
		if wrong.Test.Outcome != model.E2EPassed || wrong.Test.Expected != model.E2EAttemptFailed || wrong.Attempts[0].Status != model.E2EAttemptFailed {
			t.Errorf("%s: an expected failure is %+v", project, wrong.Test)
		}
	}
}

func realCypress(t testing.TB) []*Artifact {
	t.Helper()
	var out []*Artifact
	for i, held := range [][]string{
		{
			"results/1-1-3358-2177a9b0406ba4e8.json", "results/1-1-3358-d69a984c28ac9d3e.json", "results/1-1-3358-e10c8352353981ef.json",
			"screenshots/session.cy.js/session -- opens -- before all hook (failed).png",
			"videos/broken.cy.js.mp4", "videos/cart.cy.js.mp4", "videos/session.cy.js.mp4",
		},
		{
			"results/1-2-2818-0821f933929c7c6f.json", "results/1-2-2818-ac16e564ce9afb5c.json",
			"screenshots/checkout.cy.js/checkout -- shows the total (failed).png",
			"screenshots/checkout.cy.js/checkout -- shows the total (failed) (attempt 2).png",
			"screenshots/checkout.cy.js/checkout -- shows the total (failed) (attempt 3).png",
			"screenshots/search.cy.js/search -- finds the item on a retry (failed).png",
			"videos/checkout.cy.js.mp4", "videos/search.cy.js.mp4",
		},
	} {
		files := map[string]string{}
		for _, name := range held {
			files[name] = "media"
			if result, ok := strings.CutPrefix(name, "results/"); ok {
				files[name] = golden(t, "cypress/"+result)
			}
		}
		out = append(out, collect(t, int64(i+1), fmt.Sprintf("cypress-%d", i+1), archive(t, files)))
	}
	return out
}

func TestARealCypressRunKeepsEveryTestAndFile(t *testing.T) {
	t.Parallel()
	got, notes := run(t, realCypress(t)...)
	totals := got.Run.Totals
	if totals.Tests != 8 || totals.Passed != 2 || totals.Failed != 3 || *totals.Flaky != 1 || totals.Skipped != 1 || *totals.NotRun != 1 || got.Run.Errors != 0 || len(notes) != 0 {
		t.Errorf("totals = %+v, errors = %d, notes = %+v", totals, got.Run.Errors, notes)
	}
	for _, want := range []struct {
		spec, title string
		outcome     model.E2EOutcome
		attempts    []string
		message     string
		line        int
	}{
		{"broken.cy.js", "cypress/e2e/broken.cy.js", model.E2EFailed, []string{"failed"}, "SyntaxError: cypress/e2e/broken.cy.js: Unexpected token (2:0)\n\n  1 | it('never compiles', () => {\n> 2 |\n    | ^", 2},
		{"cart.cy.js", "adds an item", model.E2EPassed, []string{"passed"}, "", 0},
		{"cart.cy.js", "removes an item", model.E2ESkipped, []string{"skipped"}, "", 0},
		{"checkout.cy.js", "shows the total", model.E2EFailed, []string{"failed", "failed", "failed"}, "AssertionError: Timed out retrying after 500ms: expected '<span#total>' to have text '42', but the text was '", 4},
		{"checkout.cy.js", "shows the title", model.E2EPassed, []string{"passed"}, "", 0},
		{"search.cy.js", "finds the item on a retry", model.E2EFlaky, []string{"failed", "passed"}, "", 0},
		{"session.cy.js", "opens", model.E2EFailed, []string{"failed"}, "Error: no session\n\nBecause this error occurred during a `before all` hook", 3},
		{"session.cy.js", "closes", model.E2ENotRun, []string{"skipped"}, "", 0},
	} {
		x := find(t, got, "electron", want.title)
		var states []string
		text, spec := "", "cypress/e2e/"+want.spec
		for _, a := range x.Attempts {
			states = append(states, a.Status)
			for _, e := range a.Errors {
				if text += e.Message; e.File != spec || e.Line != want.line || !strings.Contains(e.Stack, "\n    at ") && !strings.HasPrefix(e.Stack, "    at ") {
					t.Errorf("%s, %s: error in %s:%d with the stack %q", want.spec, want.title, e.File, e.Line, e.Stack)
				}
			}
		}
		if x.Test.Spec != spec || strings.Contains(text, "\n    at ") || x.Test.Outcome != want.outcome || !slices.Equal(states, want.attempts) || !strings.HasPrefix(text, want.message) || (want.message == "") != (text == "") {
			t.Errorf("%s, %s: %+v, attempts %v, error %q", want.spec, want.title, x.Test, states, text)
		}
	}
	files := 0
	count := func(list []model.E2EMedia) {
		for _, m := range list {
			if files++; !m.Available {
				t.Errorf("%s is not available: %s", m.Name, m.Reason)
			}
		}
	}
	for _, x := range got.Tests {
		for _, a := range x.Attempts {
			count(a.Media)
		}
	}
	for _, list := range got.SpecMedia {
		count(list)
	}
	if files != 10 {
		t.Errorf("%d screenshots and videos", files)
	}
}
