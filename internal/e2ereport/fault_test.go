package e2ereport

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const cart = "cypress/e2e/cart.cy.js"

func faultOf(t *testing.T, spec, text string, compiled bool) model.E2EError {
	t.Helper()
	type test struct {
		Title []string `json:"title"`
		State string   `json:"state"`
		Error string   `json:"error"`
	}
	doc := struct {
		Schema string `json:"schema"`
		Spec   string `json:"spec"`
		Error  string `json:"error"`
		Tests  []test `json:"tests"`
	}{CypressSchema, spec, text, nil}
	if compiled {
		doc.Error, doc.Tests = "", []test{{[]string{"cart", "adds"}, "failed", text}}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := run(t, collect(t, 1, "cypress", archive(t, map[string]string{"results.json": string(raw)})))
	if len(got.Tests) != 1 || len(got.Tests[0].Attempts) != 1 || len(got.Tests[0].Attempts[0].Errors) != 1 {
		t.Fatalf("%q: tests = %+v", text, got.Tests)
	}
	return got.Tests[0].Attempts[0].Errors[0]
}

func lost(text string, e model.E2EError) []string {
	kept := strings.Split(e.Message+"\n"+e.Stack, "\n")
	return slices.DeleteFunc(strings.Split(text, "\n"), func(l string) bool { return strings.TrimSpace(l) == "" || slices.Contains(kept, l) })
}

func TestTheErrorOfASpecRunnerIsSplitWhereItsCallsBegin(t *testing.T) {
	t.Parallel()
	const (
		mine   = "    at Context.eval (webpack:///./cypress/e2e/cart.cy.js:4:35)"
		helper = "    at Context.eval (webpack://shop/./cypress/support/commands.js:10:3)"
		runner = "    at <unknown> (http://localhost:1/__cypress/runner/cypress_runner.js:160260:30)"
		bundle = "    at eval (http://localhost:1/__cypress/tests/cypress/e2e/cart.cy.js:900:3)"
	)
	for name, c := range map[string]struct {
		text, message, stack string
		line                 int
	}{
		"a message alone":            {"boom\nat noon", "boom\nat noon", "", 0},
		"calls below the message":    {"boom\n\nagain\n\n" + mine + "\n", "boom\n\nagain", mine + "\n", 4},
		"a tab before the call":      {"boom\n\tat eval (webpack:///./cypress/e2e/cart.cy.js:4:35)", "boom", "\tat eval (webpack:///./cypress/e2e/cart.cy.js:4:35)", 4},
		"text between the calls":     {"boom\n" + runner + "\nFrom Your Spec Code:\n" + helper + "\n" + mine, "boom", runner + "\nFrom Your Spec Code:\n" + helper + "\n" + mine, 4},
		"calls without a message":    {mine, mine, "", 0},
		"calls of the runner only":   {"boom\n" + runner + "\n" + bundle, "boom", runner + "\n" + bundle, 0},
		"calls of another file only": {"boom\n    at eval (webpack:///./old-cypress/e2e/cart.cy.js:4:35)", "boom", "    at eval (webpack:///./old-cypress/e2e/cart.cy.js:4:35)", 0},
		"a call without its line":    {"boom\n    at eval (webpack:///./cypress/e2e/cart.cy.js:x)", "boom", "    at eval (webpack:///./cypress/e2e/cart.cy.js:x)", 0},
	} {
		got := faultOf(t, cart, c.text, true)
		want := model.E2EError{Message: c.message, Stack: c.stack, Line: c.line}
		if c.line > 0 {
			want.File = cart
		}
		if got != want {
			t.Errorf("%s:\ngot  %+v\nwant %+v", name, got, want)
		}
		if gone := lost(c.text, got); len(gone) > 0 {
			t.Errorf("%s: lost %q", name, gone)
		}
	}
	got := faultOf(t, `cypress\e2e\cart.cy.js`, "\x1b[31mboom\x1b[0m\r\n\x1b[2m    at eval (webpack:///.\\cypress\\e2e\\cart.cy.js:7:1)\x1b[0m\r\n", true)
	if want := (model.E2EError{Message: "boom", Stack: "    at eval (webpack:///.\\cypress\\e2e\\cart.cy.js:7:1)\n", File: cart, Line: 7}); got != want {
		t.Errorf("colours on Windows:\ngot  %+v\nwant %+v", got, want)
	}
}

func TestARealErrorLosesNoLine(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("testdata/cypress/*.json")
	if err != nil || len(files) != 5 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	seen := 0
	for _, name := range files {
		var doc struct {
			Spec, Error string
			Tests       []struct{ Error string }
		}
		if err := json.Unmarshal([]byte(golden(t, strings.TrimPrefix(name, "testdata/"))), &doc); err != nil {
			t.Fatal(err)
		}
		texts := map[string]bool{doc.Error: false}
		for _, x := range doc.Tests {
			texts[x.Error] = true
		}
		delete(texts, "")
		for text, compiled := range texts {
			seen++
			got := faultOf(t, doc.Spec, text, compiled)
			want := strings.ReplaceAll(text, "/home/runner/work/mitoshi/mitoshi/e2e/browser/"+doc.Spec, doc.Spec)
			if gone := lost(want, got); len(gone) > 0 || got.Line == 0 {
				t.Errorf("%s: lost %q of %+v", name, gone, got)
			}
		}
	}
	if seen != 3 {
		t.Errorf("%d errors", seen)
	}
}

func TestASpecThatDoesNotCompileSaysWhyFirst(t *testing.T) {
	t.Parallel()
	const (
		head  = "Oops...we found an error preparing this test file:\n\n  > a spec\n\nThe error was:\n\n"
		stage = "Error: Webpack Compilation Error\nModule build failed (from ../../node_modules/babel-loader/lib/index.js):\n"
		frame = "\n\n> 2 |\n    | ^"
		calls = "    at handle (/home/ci/.cache/Cypress/index.js:302:23)\n\nThis occurred while Cypress was compiling and bundling your test code."
	)
	for name, c := range map[string]struct {
		spec, head, reason, message string
		line                        int
	}{
		"the folder of the runner": {cart, head + stage, "SyntaxError: /home/ci/app/cypress/e2e/cart.cy.js: Unexpected token (2:0)", "SyntaxError: cypress/e2e/cart.cy.js: Unexpected token (2:0)", 2},
		"a Windows runner":         {cart, head + stage, `SyntaxError: D:\a\app\cypress\e2e\cart.cy.js: Unexpected token (12:4)`, "SyntaxError: cypress/e2e/cart.cy.js: Unexpected token (12:4)", 12},
		"a space in the name":      {"cypress/e2e/my cart.cy.js", head + stage, "SyntaxError: /home/ci/app/cypress/e2e/my cart.cy.js: Unexpected token (2:0)", "SyntaxError: cypress/e2e/my cart.cy.js: Unexpected token (2:0)", 2},
		"a space in a folder":      {cart, head + stage, "SyntaxError: /home/my app/cypress/e2e/cart.cy.js: Unexpected token (2:0)", "SyntaxError: /home/my app/cypress/e2e/cart.cy.js: Unexpected token (2:0)", 2},
		"another compiler":         {cart, head, "[tsl] ERROR in /home/ci/app/cypress/e2e/cart.cy.js(3,5)", "[tsl] ERROR in cypress/e2e/cart.cy.js(3,5)", 3},
		"another file":             {cart, head + stage, "SyntaxError: /home/ci/app/cypress/support/e2e.js: Unexpected token (3:4)", "SyntaxError: /home/ci/app/cypress/support/e2e.js: Unexpected token (3:4)", 0},
		"a file next to the spec":  {cart, head + stage, "SyntaxError: /home/ci/app/cypress/e2e/cart.cy.js.snap: Unexpected token (3:4)", "SyntaxError: /home/ci/app/cypress/e2e/cart.cy.js.snap: Unexpected token (3:4)", 0},
		"a missing module": {
			cart, head + "Error: Webpack Compilation Error\n./cypress/e2e/cart.cy.js\n", "Module not found: Error: Can't resolve './x' in '/home/ci/app/cypress/e2e'",
			"Module not found: Error: Can't resolve './x' in '/home/ci/app/cypress/e2e'", 0,
		},
	} {
		got := faultOf(t, c.spec, c.head+c.reason+frame+"\n"+calls, false)
		want := model.E2EError{Message: c.message + frame, Stack: c.head + calls, Line: c.line}
		if c.line > 0 {
			want.File = c.spec
		}
		if got != want {
			t.Errorf("%s:\ngot  %+v\nwant %+v", name, got, want)
		}
	}
	if got := faultOf(t, cart, head+"SyntaxError: /app/cypress/e2e/cart.cy.js: Unexpected token (2:0)\n    at load (/app/cypress/e2e/cart.cy.js:9:1)", false); got.Line != 2 {
		t.Errorf("the compiler knows the place better than a call: %+v", got)
	}
	for name, text := range map[string]string{"no reason": head + stage + calls, "no calls": head + stage, "another text": "it does not compile", "calls only": calls} {
		if got := faultOf(t, cart, text, false); len(lost(text, got)) > 0 || strings.TrimSpace(got.Message) == "" || got.File != "" {
			t.Errorf("%s: lost %q of %+v", name, lost(text, got), got)
		}
	}
}
