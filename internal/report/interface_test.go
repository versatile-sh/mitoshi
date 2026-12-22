package report

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type seen struct {
	view, test string
	controls   []string
	used       []string
}

func interfaceLines(shard [2]int, views ...seen) string {
	type obj = map[string]any
	var out strings.Builder
	for _, v := range views {
		elements := []obj{}
		add := func(names []string, used bool) {
			for i, name := range names {
				elements = append(elements, obj{"role": "button", "name": name, "box": []int{10, 40 * i, 90, 30}, "used": used})
			}
		}
		add(v.controls, false)
		add(v.used, true)
		line := obj{"format": "mitoshi.interface/1", "tool": "playwright", "spec": "shop.spec.ts", "project": "chromium", "title": []string{v.test}, "view": v.view, "viewport": []int{1280, 720}, "size": []int{1280, 900}, "elements": elements}
		if shard[1] > 0 {
			line["shard"] = shard
		}
		raw, _ := json.Marshal(line)
		out.Write(append(raw, '\n'))
	}
	return out.String()
}

func axeResult(url string, broken map[string]string) string {
	type obj = map[string]any
	violations := []obj{}
	for _, rule := range []string{"button-name", "color-contrast", "label"} {
		if html, ok := broken[rule]; ok {
			violations = append(violations, obj{
				"id": rule, "impact": "serious", "help": "It must be right", "tags": []string{"wcag2aa", "wcag143"}, "helpUrl": "https://dequeuniversity.com/rules/axe/4.14/" + rule,
				"nodes": []obj{{"html": html, "target": []string{"button"}, "failureSummary": "Fix it"}},
			})
		}
	}
	raw, _ := json.Marshal(obj{"testEngine": obj{"name": "axe-core", "version": "4.14.0"}, "url": url, "violations": violations, "incomplete": []obj{}})
	return string(raw)
}

func zipFile(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, text := range files {
		f, err := zw.Create(name)
		if err == nil {
			_, err = f.Write([]byte(text))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func shopBefore(t *testing.T) fakeRun {
	r := baseRun()
	r.artifacts = map[string]string{"interface": zipFile(t, map[string]string{
		"1.jsonl":   interfaceLines([2]int{}, seen{view: "/cart", test: "pays", controls: []string{"Empty the cart"}, used: []string{"Pay", "Add a note"}}),
		"cart.json": axeResult("https://shop.example/cart", map[string]string{"button-name": "<button>Pay</button>", "label": "<button>Old</button>"}),
	})}
	return r
}

func shopAfter(t *testing.T, shard [2]int) fakeRun {
	r := headRun()
	r.artifacts = map[string]string{"interface": zipFile(t, map[string]string{
		"1.jsonl": interfaceLines(shard,
			seen{view: "/cart", test: "pays", controls: []string{"Empty the cart", "Add a note", "Export as `CSV`"}, used: []string{"Pay"}},
			seen{view: "/orders", test: "lists the orders", controls: []string{"Cancel"}, used: []string{"Open"}},
		),
		"cart.json": axeResult("https://shop.example/cart", map[string]string{"button-name": "<button>Pay</button>", "color-contrast": "<button>Pay</button>"}),
	})}
	return r
}

func sameShop(t *testing.T) fakeRun {
	r := headRun()
	r.artifacts = shopBefore(t).artifacts
	return r
}

func TestTheCommentSaysWhatAChangeDidToTheInterface(t *testing.T) {
	want, err := os.ReadFile("testdata/interface.golden.md")
	if err != nil {
		t.Fatal(err)
	}
	g := serveGitHub(t, shopBefore(t), shopAfter(t, [2]int{}))
	got := g.analyze(t, "{}", "--format", "md")
	if got.code != 0 || !strings.HasPrefix(got.out, string(want)+"### **E2E** · failure") {
		t.Errorf("exit %d\n--- got ---\n%s\n--- want ---\n%s\n%s", got.code, got.out, want, got.stderr)
	}
}

func TestARunWithoutInterfaceFilesHasNoSectionOnThem(t *testing.T) {
	g := serveGitHub(t, baseRun(), changedRun())
	if got := g.analyze(t, "{}", "--format", "md"); got.code != 0 || strings.Contains(got.out, "### Interface") {
		t.Errorf("exit %d\n%s", got.code, got.out)
	}
	run := changedRun()
	run.artifactsStatus = http.StatusForbidden
	g = serveGitHub(t, run)
	if got := g.analyze(t, "{}", "--format", "md"); got.code != 0 || !strings.Contains(got.out, "### Interface: not available\n") {
		t.Errorf("exit %d\n%s", got.code, got.out)
	}
}

func TestTheLimitsOfTheInterfaceEndTheCommandWithThree(t *testing.T) {
	silent := func(r fakeRun) fakeRun { r.artifacts = map[string]string{"dist": "{}"}; return r }
	unread := func(r fakeRun) fakeRun { r.artifacts = map[string]string{"interface": "PK, but no archive"}; return r }
	whole, part := shopAfter(t, [2]int{}), shopAfter(t, [2]int{1, 2})
	busy := shopAfter(t, [2]int{})
	busy.status, busy.conclusion = "in_progress", ""
	busy.jobs = []fakeJob{{"e2e", "completed", "success"}, {"deploy", "in_progress", ""}, {"gate", "in_progress", ""}}
	for _, tc := range []struct {
		name string
		runs []fakeRun
		args []string
		code int
		say  string
	}{
		{"enough used", []fakeRun{shopBefore(t), whole}, []string{"--min-interface-coverage", "33"}, 0, "the browser tests used 33.3% of 6 controls, 33% is the least"},
		{"too little used", []fakeRun{shopBefore(t), whole}, []string{"--min-interface-coverage", "40%"}, 3, "the browser tests used 33.3% of 6 controls, 40% is the least"},
		{"too little by a hair", []fakeRun{shopBefore(t), sameShop(t)}, []string{"--min-interface-coverage", "66.7"}, 3, "the browser tests used a little less than 66.7% of 3 controls, 66.7% is the least"},
		{"no interface file", []fakeRun{shopBefore(t), silent(headRun())}, []string{"--min-interface-coverage", "0"}, 3, "no interface file was found"},
		{"a machine is missing", []fakeRun{shopBefore(t), part}, []string{"--min-interface-coverage", "10"}, 3, "it is not certain that the browser tests used 10% of the controls: shard 2 left no report"},
		{"too little, whatever is missing", []fakeRun{shopBefore(t), part}, []string{"--min-interface-coverage", "90"}, 3, "used 33.3% of 6 controls"},
		{"one new problem allowed", []fakeRun{shopBefore(t), whole}, []string{"--max-new-a11y", "1"}, 0, "1 new accessibility problem, 1 allowed"},
		{"one new problem too many", []fakeRun{shopBefore(t), whole}, []string{"--max-new-a11y", "0"}, 3, "1 new accessibility problem, 0 allowed"},
		{"no result", []fakeRun{shopBefore(t), silent(headRun())}, []string{"--max-new-a11y", "9"}, 3, "no accessibility result was found"},
		{"the first run with results", []fakeRun{silent(baseRun()), whole}, []string{"--max-new-a11y", "0"}, 0, "no such file in the earlier runs of this workflow on `main`, so --max-new-a11y does not count"},
		{"a base that cannot be read", []fakeRun{unread(baseRun()), whole}, []string{"--max-new-a11y", "9"}, 3, "the files of the earlier runs on `main` could not be read"},
		{"other jobs still going", []fakeRun{shopBefore(t), busy}, []string{"--max-new-a11y", "1", "--min-interface-coverage", "1"}, 0, "other jobs of the run are still going"},
		{"no limit", []fakeRun{shopBefore(t), whole}, nil, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := serveGitHub(t, tc.runs...).analyze(t, "{}", tc.args...)
			if got.code != tc.code || !strings.Contains(got.stderr, tc.say) {
				t.Errorf("exit %d, want %d and %q\n%s", got.code, tc.code, tc.say, got.stderr)
			}
			if strings.Contains(got.out, "### Interface") || !json.Valid([]byte(got.out)) {
				t.Errorf("the data of the run changed:\n%s", got.out)
			}
		})
	}
}

func TestAWrongLimitOfTheInterfaceIsAMisuse(t *testing.T) {
	g := serveGitHub(t)
	for _, args := range [][]string{{"--min-interface-coverage", "101"}, {"--min-interface-coverage", "NaN"}, {"--min-interface-coverage", "-1"}, {"--max-new-a11y", "-1"}, {"--max-new-a11y", "1.5"}, {"--max-new-a11y", "0", "--server", g.URL}} {
		if got := g.analyze(t, "{}", args...); got.code != 2 {
			t.Errorf("%v: exit %d\n%s", args, got.code, got.stderr)
		}
	}
}

func TestAWarningIsNoNewProblemForTheLimit(t *testing.T) {
	t.Parallel()
	tests := interfaceTests{access: model.A11yRun{Total: map[string]int{model.A11yError: 1}, Change: &model.A11yChange{New: 2, Unknown: 1}, Problems: []model.A11yProblemRow{
		{Severity: model.A11yWarning, State: model.UINew}, {Severity: model.A11yNotice, State: model.UINew}, {Severity: model.A11yError, State: model.UIUnknown},
		{Severity: model.A11yError, State: model.UIKnown}, {Severity: model.A11yError, State: model.UINew, Review: true},
	}}}
	if n := tests.newProblems(); n != 1 {
		t.Errorf("%d new problems, want the error that nobody compared", n)
	}
}

func TestNamesOfTheInterfaceStayInsideInlineCode(t *testing.T) {
	t.Parallel()
	const hostile = "x` [a](https://evil.example) <img src=x> @someone\n# title"
	tests := interfaceTests{
		branch: hostile,
		cover: model.UIRunCoverage{
			Total: &model.UICount{Controls: 1}, Base: &model.UIBase{RunID: 1, Total: &model.UICount{}}, Change: &model.UIChange{New: 1, Untested: 1, Lost: 1},
			Controls: []model.UIControlRow{{Role: hostile, Name: hostile, View: hostile, State: model.UINew}, {Role: hostile, Selector: hostile, View: hostile, Lost: true}},
		},
		access: model.A11yRun{
			Total: map[string]int{hostile: 1}, Change: &model.A11yChange{New: 1}, Rules: []model.A11yRuleCount{{ID: hostile, HelpURL: "https://dequeuniversity.com/rules/x)[y](z"}},
			Problems: []model.A11yProblemRow{{Rule: hostile, Severity: hostile, Role: hostile, Name: hostile, State: model.UINew, Places: []model.A11yPlace{{View: hostile}}}},
		},
	}
	for _, line := range strings.Split(tests.section("https://github.com/o/r/actions/runs/1"), "\n") {
		outside := ""
		for i, part := range strings.Split(line, "`") {
			if i%2 == 0 {
				outside += part
			}
		}
		if strings.Contains(outside, "](https://evil") || strings.Contains(outside, "<img") || strings.Contains(outside, " @someone") || strings.HasPrefix(line, "# title") {
			t.Errorf("CI text is live: %s", line)
		}
	}
}
