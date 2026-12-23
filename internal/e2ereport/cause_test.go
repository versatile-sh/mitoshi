package e2ereport

import (
	"cmp"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type failure struct {
	errs  []string
	stack string
	file  string
	shot  string
}

func (f failure) cause() string {
	var errs []model.E2EError
	for _, m := range f.errs {
		errs = append(errs, model.E2EError{Message: m, Stack: f.stack, File: f.file})
	}
	media := []model.E2EMedia{{Kind: model.E2EMediaImage, Name: "test-failed-1.png"}}
	if f.shot != "" {
		media = append(media, model.E2EMedia{Group: f.shot, Role: model.E2ERoleActual}, model.E2EMedia{Group: f.shot, Role: model.E2ERoleDiff})
	}
	return causeOf(errs, media)
}

func said(errs ...string) failure { return failure{errs: errs} }

const (
	timedOut = "Test timeout of 30000ms exceeded."
	differ   = "\n\n  2217 pixels (ratio 0.01 of all image pixels) are different.\n\n"
)

func TestOneCauseHasOneGroup(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		a, b failure
		want string
	}{
		"generated ids in a locator": {
			said("Error: expect(locator).toBeVisible() failed\n\nLocator: locator('[data-token=\"$lr0aozHzR0FpkJSCb3cgHUlXe6aqxtu7ONXVxNPz80M\"]')\nExpected: visible"),
			said("Error: expect(locator).toBeVisible() failed\n\nLocator: locator('[data-token=\"$vYDpLZqsmifX77X7bzmkCRDI953MvZr3etSfPX9JOfk\"]')\nExpected: visible"),
			"Error: expect(locator).toBeVisible() failed\nLocator: locator('[data-token=\"$<id>\"]')\nExpected: visible",
		},
		"the measured difference of a screenshot": {
			said("Error: expect(locator).toHaveScreenshot(expected) failed\n\nLocator: locator('#menu')\n  Expected an image 450px by 73px, received 450px by 72px. 2024 pixels (ratio 0.07 of all image pixels) are different.\n\n  Snapshot: menu.png"),
			said("Error: expect(locator).toHaveScreenshot(expected) failed\n\nLocator: locator('#menu')" + differ + "  Snapshot: menu.png"),
			"Error: expect(locator).toHaveScreenshot(expected) failed\nLocator: locator('#menu')\nSnapshot: menu.png",
		},
		"another limit of the test": {
			said(timedOut, "Error: locator.click: Test timeout of 30000ms exceeded.\nCall log:\n  - waiting for getByRole('button', { name: 'Pay' })\n    - locator resolved to <button>…</button>"),
			said("Test timeout of 135000ms exceeded.", "Error: locator.click: Test timeout of 135000ms exceeded.\nCall log:\n  - waiting for getByRole('button', { name: 'Pay' })"),
			"Error: locator.click: Test timeout of <duration> exceeded.\nwaiting for getByRole('button', { name: 'Pay' })",
		},
		"a server that is down, whatever the page": {
			said("Error: page.goto: net::ERR_CONNECTION_REFUSED at http://localhost:3000/login\nCall log:\n  - navigating to \"http://localhost:3000/login\", waiting until \"load\""),
			said("Error: page.goto: net::ERR_CONNECTION_REFUSED at http://127.0.0.1:4173/orders/12\nCall log:\n  - navigating to \"http://127.0.0.1:4173/orders/12\", waiting until \"load\""),
			"Error: page.goto: net::ERR_CONNECTION_REFUSED",
		},
		"the value Cypress saw last": {
			said("AssertionError: Timed out retrying after 4000ms: expected '<span#total>' to have text '42', but the text was '41'"),
			said("AssertionError: Timed out retrying after 500ms: expected '<span#total>' to have text '42', but the text was '7'"),
			"AssertionError: Timed out retrying after <duration>: expected '<span#total>' to have text '42'",
		},
		"the value an assertion of Cypress got": {
			failure{errs: []string{"AssertionError: Timed out retrying after 4000ms: expected 5 to equal 6"}, file: "cypress/e2e/cart.cy.ts"},
			failure{errs: []string{"AssertionError: Timed out retrying after 4000ms: expected 4 to equal 6"}, file: "cypress/e2e/cart.cy.ts"},
			"AssertionError: Timed out retrying after <duration>: expected <value> to equal 6\nin cart.cy.ts",
		},
		"a generated word of one case": {
			said("Error: no row for clh3x2k9d0001qzrmn831i7rn in user-clh3x2k9d0001qzrmn831i7rn"),
			said("Error: no row for cm4t9k2fv000208l41x7bdy3z in user-cm4t9k2fv000208l41x7bdy3z"),
			"Error: no row for <id> in user-<id>",
		},
		"a JUnit file, which leaves the kind of the error to its details": {
			said("TimeoutError: locator.click: Timeout 5000ms exceeded.\nCall log:\n  - waiting for getByText('Pay')"),
			failure{
				errs:  []string{"locator.click: Timeout 5000ms exceeded."},
				stack: "[chromium] › cart.spec.ts:3:1 › pays \n\n    TimeoutError: locator.click: Timeout 5000ms exceeded.\n    Call log:\n      - waiting for getByText('Pay')\n",
			},
			"TimeoutError: locator.click: Timeout <duration> exceeded.\nwaiting for getByText('Pay')",
		},
		"an older JUnit file, which gives the place and title of the test instead": {
			failure{
				errs:  []string{"cart.spec.ts:3:1 pays"},
				stack: "[chromium] › cart.spec.ts:3:1 › pays \n\n    Error: expect(locator).toBeVisible() failed\n\n    Locator: getByText('a')\n    Expected: visible\n\n    Retry #1 ───\n\n    Error: other\n\n    Locator: getByText('b')\n",
			},
			failure{
				errs:  []string{"home.spec.ts:9:1 opens"},
				stack: "[chromium] › home.spec.ts:9:1 › opens \n\n    Error: expect(locator).toBeVisible() failed\n\n    Locator: getByText('a')\n    Expected: visible\n",
			},
			"Error: expect(locator).toBeVisible() failed\nLocator: getByText('a')\nExpected: visible",
		},
		"a JUnit file of a test that ran out of time": {
			said(timedOut, "Error: page.waitForEvent: Test timeout of 30000ms exceeded.\n=== logs ===\nwaiting for event \"download\"\n==="),
			failure{
				errs:  []string{timedOut},
				stack: "[chromium] › file.spec.ts:3:1 › saves \n\n    Test timeout of 30000ms exceeded.\n\n    Error: page.waitForEvent: Test timeout of 30000ms exceeded.\n    === logs ===\n    waiting for event \"download\"\n    ===\n",
			},
			"Error: page.waitForEvent: Test timeout of <duration> exceeded.\nwaiting for event \"download\"",
		},
		"the number of elements a strict locator found": {
			said("Error: locator.click: Error: strict mode violation: getByRole('button') resolved to 2 elements:"),
			said("Error: locator.click: Error: strict mode violation: getByRole('button') resolved to 5 elements:"),
			"Error: locator.click: Error: strict mode violation: getByRole('button') resolved to <n> elements:",
		},
		"a bare assertion in one file": {
			failure{errs: []string{"Error: Timeout 5000ms exceeded while waiting on the predicate"}, file: "/home/a/tests/support/confirm.ts"},
			failure{errs: []string{"Error: Timeout 30000ms exceeded while waiting on the predicate"}, file: "/work/b/tests/support/confirm.ts"},
			"Error: Timeout <duration> exceeded while waiting on the predicate\nin confirm.ts",
		},
	} {
		if a, b := c.a.cause(), c.b.cause(); a != c.want || b != a {
			t.Errorf("%s:\n%q\n%q\nwant\n%q", name, a, b, c.want)
		}
	}
}

func TestTwoCausesNeverShareAGroup(t *testing.T) {
	t.Parallel()
	shot := "Error: expect(page).toHaveScreenshot(expected) failed" + differ
	equal := "Error: expect(received).toBe(expected) // Object.is equality\n\nExpected: true\nReceived: false"
	for name, c := range map[string][2]failure{
		"a test that ran out of time on another element": {
			said(timedOut, "Error: locator.click: Test timeout of 30000ms exceeded.\nCall log:\n  - waiting for getByRole('button', { name: 'Pay' })"),
			said(timedOut, "Error: locator.click: Test timeout of 30000ms exceeded.\nCall log:\n  - waiting for getByRole('button', { name: 'Done' })"),
		},
		"a test that ran out of time on another call": {
			said(timedOut, "Error: page.waitForEvent: Test timeout of 30000ms exceeded.\n=== logs ===\nwaiting for event \"download\"\n==="),
			said(timedOut, "Error: page.waitForURL: Test timeout of 30000ms exceeded.\n=== logs ===\nwaiting for navigation until \"load\"\n==="),
		},
		"an action on another element":     {said("TimeoutError: locator.fill: Timeout 5000ms exceeded.\nCall log:\n  - waiting for getByLabel('Name')"), said("TimeoutError: locator.fill: Timeout 5000ms exceeded.\nCall log:\n  - waiting for getByLabel('City')")},
		"a slow page":                      {said("Error: page.goto: Timeout 5000ms exceeded.\nCall log:\n  - navigating to \"http://localhost:1/a\", waiting until \"load\""), said("Error: page.goto: Timeout 5000ms exceeded.\nCall log:\n  - navigating to \"http://localhost:1/b\", waiting until \"load\"")},
		"another answer of a server":       {said("Error: Upload failed (401): denied"), said("Error: Upload failed (500): denied")},
		"another cell of a grid":           {said("Error: getByTestId('Dashboard-Row-2-Col-3-Cell') is empty"), said("Error: getByTestId('Dashboard-Row-3-Col-3-Cell') is empty")},
		"another element of Cypress":       {said("AssertionError: expected '<span#total>' to be 'visible'"), said("AssertionError: expected '<span#tax>' to be 'visible'")},
		"another image":                    {said(shot + "  Snapshot: cart.png"), said(shot + "  Snapshot: home.png")},
		"another image without a name":     {failure{errs: []string{shot}, shot: "Cart-opens-1"}, failure{errs: []string{shot}, shot: "Home-opens-1"}},
		"a bare assertion in another file": {failure{errs: []string{equal}, file: "tests/a.spec.ts"}, failure{errs: []string{equal}, file: "tests/b.spec.ts"}},
		"the details a JUnit file keeps apart": {
			failure{errs: []string{"expect(locator).toBeVisible() failed"}, stack: "Error: expect(locator).toBeVisible() failed\n\nLocator: getByText('a')\nExpected: visible"},
			failure{errs: []string{"expect(locator).toBeVisible() failed"}, stack: "Error: expect(locator).toBeVisible() failed\n\nLocator: getByText('b')\nExpected: visible"},
		},
	} {
		a, b := c[0].cause(), c[1].cause()
		if a == b || fingerprint(a) == fingerprint(b) {
			t.Errorf("%s: both are %q", name, a)
		}
	}
}

func TestACauseKeepsWhatItCannotNameBetter(t *testing.T) {
	t.Parallel()
	if got := said(timedOut).cause(); got != "Test timeout of <duration> exceeded." {
		t.Errorf("a timeout with nothing after it = %q", got)
	}
	if said().cause() != "" || said(" \n\t\n").cause() != "" || fingerprint("") != "" {
		t.Error("an attempt without a text has no cause and no id")
	}
	for _, name := range []string{"getByTestId('userMenuItem2FactorAuthentication')", "getByTestId('Dashboard-Row-2-Col-3-Cell')", "no element with status 404"} {
		if got := said("Error: " + name).cause(); got != "Error: "+name {
			t.Errorf("a name is not a generated id: %q", got)
		}
	}
	soft := failure{errs: []string{"Error: no session"}, shot: "home"}
	if got := soft.cause(); got != "Error: no session" {
		t.Errorf("an image of another check does not name this error: %q", got)
	}
	long := said("Error: " + strings.Repeat("é", 4*maxGroup)).cause()
	if len(long) > maxGroup || !strings.HasPrefix(long, "Error: éé") {
		t.Errorf("a long text is cut at %d bytes, got %d", maxGroup, len(long))
	}
}

func broke(id string, errs ...string) model.E2ETestRecord {
	r := model.E2ETestRecord{Test: model.E2ETest{ID: id}}
	for _, m := range errs {
		said := []model.E2EError{{Message: m}}
		r.Attempts = append(r.Attempts, model.E2EAttempt{Errors: said, Fingerprint: fingerprint(causeOf(said, nil))})
	}
	return r
}

func TestAGroupSaysTheTextOfItsFailures(t *testing.T) {
	t.Parallel()
	waited := func(ms string) string {
		return "TimeoutError: locator.click: Timeout " + ms + "ms exceeded.\nCall log:\n  - waiting for getByText('Pay')"
	}
	told := func(ms string) string {
		return "TimeoutError: locator.click: Timeout " + ms + "ms exceeded.\nwaiting for getByText('Pay')"
	}
	got := groups([]model.E2ETestRecord{
		broke("a", waited("5000"), waited("7000")), broke("b", waited("7000")),
		broke("c", waited("9000"), "Error: no row <id> in <n> of 12"), broke("d", "Error: twice\nError: twice\nLocator: x"),
	})
	want := []model.E2EFailureGroup{
		{Count: 4, Message: told("7000"), Others: map[string]string{"c": told("9000")}, Tests: []string{"a", "b", "c"}},
		{Count: 1, Message: "Error: no row <id> in <n> of 12", Tests: []string{"c"}},
		{Count: 1, Message: "Error: twice\nLocator: x", Tests: []string{"d"}},
	}
	if len(got) != len(want) {
		t.Fatalf("groups = %+v", got)
	}
	for _, w := range want {
		i := slices.IndexFunc(got, func(g model.E2EFailureGroup) bool { return g.Message == w.Message })
		if i < 0 || got[i].Rule != FingerprintRule || got[i].Count != w.Count || !maps.Equal(got[i].Others, w.Others) || !slices.Equal(got[i].Tests, w.Tests) {
			t.Errorf("groups = %+v, want %+v", got, w)
		}
	}
}

func TestTheOwnTextsOfAGroupHaveALimit(t *testing.T) {
	t.Parallel()
	records := []model.E2ETestRecord{}
	for i := range 2 * maxOthers {
		records = append(records, broke(strconv.Itoa(i), "Error: waited "+strconv.Itoa(i)+"ms "+strings.Repeat("é", 4*maxGroup)))
	}
	got := groups(records)
	if len(got) != 1 || len(got[0].Tests) != len(records) || len(got[0].Message) > maxGroup || len(got[0].Others) != maxOthers {
		t.Fatalf("%d groups: %+v", len(got), got)
	}
	if own := got[0].Others["1"]; len(own) > maxOtherText || !strings.HasPrefix(own, "Error: waited 1ms éé") {
		t.Errorf("%d bytes: %q", len(own), own)
	}
}

func demoE2E[T any](t *testing.T, pattern string) map[string]T {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join("..", "..", "web", "public", "demo", "run", filepath.FromSlash(pattern)))
	out := map[string]T{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".json")] = v
	}
	if len(out) == 0 {
		t.Fatalf("the sample data has no %s", pattern)
	}
	return out
}

func TestTheSampleDataSaysTheTextOfItsFailures(t *testing.T) {
	t.Parallel()
	texts, seen := map[string]string{}, 0
	for _, d := range demoE2E[model.E2ETestDetail](t, "e2e/test/*.json") {
		for _, a := range d.Attempts {
			texts[d.Test.ID+a.Fingerprint] = textOf(a)
		}
	}
	for name, rep := range demoE2E[model.E2ERunReport](t, "e2e*.json") {
		for _, r := range rep.Runs {
			for _, g := range r.FailureGroups {
				for _, id := range g.Tests {
					want, ok := texts[id+g.ID]
					if got := cmp.Or(g.Others[id], g.Message); !ok || g.Rule != FingerprintRule || got != want {
						t.Errorf("%s: group %s of rule %d says %q for test %s, its failure says %q", name, g.ID, g.Rule, got, id, want)
					}
					seen++
				}
			}
		}
	}
	if seen == 0 {
		t.Error("the sample data has no failure group")
	}
}

func TestTheSampleDataHasTheGroupsOfThisRule(t *testing.T) {
	t.Parallel()
	seen := 0
	for name, d := range demoE2E[model.E2ETestDetail](t, "e2e/test/*.json") {
		for _, a := range d.Attempts {
			if a.Fingerprint == "" {
				continue
			}
			seen++
			if want := fingerprint(causeOf(a.Errors, a.Media)); a.Fingerprint != want {
				t.Errorf("%s, retry %d: group %s, the rule says %s", name, a.Retry, a.Fingerprint, want)
			}
		}
	}
	if seen == 0 {
		t.Error("the sample data has no failure")
	}
}
