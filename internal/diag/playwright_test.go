package diag

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func playwrightFailures(t *testing.T, text string) (Segment, []model.Failure) {
	t.Helper()
	segs := Split(text, 0, []model.Step{{Number: 6, Name: "Run the browser tests", Conclusion: model.ConclusionFailure}})
	if len(segs) != 1 {
		t.Fatalf("got %d segments, want the one step", len(segs))
	}
	return segs[0], parsePlaywright(segs[0])
}

func TestPlaywrightReporters(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"playwright-list.txt", "playwright-line.log", "playwright-dot.txt", "playwright-github.txt"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			seg, got := playwrightFailures(t, read(t, name))
			check(t, got, []want{
				{model.FailTest, "playwright", "keeps the look of the page @visual", "tests/look.spec.ts", 5, "keeps the look of the page @visual failed in desktop"},
				{model.FailTest, "playwright", "shop › shows the total", "tests/shop.spec.ts", 13, "shop › shows the total failed in desktop"},
			})
			for i, message := range []string{
				"expect(page).toHaveScreenshot(expected) failed: 28800 pixels (ratio 0.04 of all image pixels) are different.",
				`expected "42", received "41" in locator('#total')`,
			} {
				if got[i].Message != message {
					t.Errorf("[%d] message = %q, want %q", i, got[i].Message, message)
				}
				if head := seg.Lines[got[i].LogLine-seg.First]; head != got[i].Excerpt[0] || !strings.Contains(head, ") [desktop] › "+got[i].File) {
					t.Errorf("[%d] log line %d holds %q, want the head of the test", i, got[i].LogLine, head)
				}
			}
			last := got[1].Excerpt[len(got[1].Excerpt)-1]
			if !strings.Contains(strings.Join(got[1].Excerpt, "\n"), "> 20 |") || strings.Contains(last, "attachment") {
				t.Errorf("the excerpt ends with %q, want the code that failed and no attachment", last)
			}
		})
	}
}

func TestPlaywrightOnWindows(t *testing.T) {
	t.Parallel()
	text := strings.NewReplacer("/home/runner/work/", `D:\a\`, "e2e/browser/tests/", `e2e\browser\tests\`, " tests/", ` tests\`, "\n", "\r\n").Replace(read(t, "playwright-list.txt"))
	if !strings.Contains(text, `] › tests\shop.spec.ts:13:3 › `) {
		t.Fatal("the text holds no Windows path")
	}
	_, got := playwrightFailures(t, text)
	check(t, got, []want{
		{model.FailTest, "playwright", "keeps the look of the page @visual", "tests/look.spec.ts", 5, ""},
		{model.FailTest, "playwright", "shop › shows the total", "tests/shop.spec.ts", 13, ""},
	})
}

func TestPlaywrightReasons(t *testing.T) {
	t.Parallel()
	_, got := playwrightFailures(t, read(t, "playwright-reasons.txt"))
	want := []struct {
		test    string
		line    int
		message string
	}{
		{"opens the page of a shop that is down", 3, "page.goto: net::ERR_CONNECTION_REFUSED at http://127.0.0.1:7964/"},
		{"waits for a button that never comes", 7, "locator.click: Test timeout of 4000ms exceeded waiting for getByRole('button', { name: 'Pay now' })"},
		{"looks for a street", 12, "expected visible, found no element for getByRole('option', { name: 'High Street' })"},
		{"sees the banner", 17, "expected visible, received hidden in locator('p')"},
		{"sends one mail", 22, "one mail leaves the shop: expected 1, received 0"},
		{"keeps the order", 27, "expect(received).toEqual(expected) // deep equality"},
		{"reads the total", 31, "TypeError: Cannot read properties of undefined (reading 'length')"},
		{"with a customer › shows the orders", 40, "the test customer is missing"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d failures, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if g := got[i]; g.Test != w.test || g.Title != w.test+" failed" || g.File != "tests/reasons.spec.ts" || g.Line != w.line || g.Message != w.message {
			t.Errorf("[%d] got %q at %s:%d with %q, want %q at line %d with %q", i, g.Title, g.File, g.Line, g.Message, w.test, w.line, w.message)
		}
	}
}

func TestPlaywrightWithoutSummary(t *testing.T) {
	t.Parallel()
	whole := read(t, "playwright-reasons.txt")
	_, got := playwrightFailures(t, whole[:strings.Index(whole, "  8 failed")])
	if len(got) != 8 {
		t.Errorf("got %d failures of a log that was cut, want 8", len(got))
	}
}

func TestDiagnoseNamesTheBrowserTestThatFailed(t *testing.T) {
	t.Parallel()
	job := model.Job{ID: 7, Conclusion: model.ConclusionFailure, Steps: []model.Step{{Number: 6, Name: "Run the browser tests", Conclusion: model.ConclusionFailure}}}
	got := Diagnose(Input{Job: job, Log: model.JobLog{Text: read(t, "playwright-line.log")}})
	check(t, got, []want{
		{model.FailTest, "playwright", "keeps the look of the page @visual", "tests/look.spec.ts", 5, ""},
		{model.FailTest, "playwright", "shop › shows the total", "tests/shop.spec.ts", 13, ""},
	})
	if got[0].StepNumber != 6 || got[0].LogLine != 18 {
		t.Errorf("step %d, log line %d; want 6 and 18", got[0].StepNumber, got[0].LogLine)
	}
}
