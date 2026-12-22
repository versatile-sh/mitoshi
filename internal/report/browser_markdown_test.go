package report

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const runURL = "https://github.com/o/r/actions/runs/71"

func delta(partial bool, tests ...model.E2EComparedTest) *model.E2EDelta {
	return &model.E2EDelta{Count: len(tests), Partial: partial, Tests: tests}
}

func named(title string) model.E2EComparedTest {
	return model.E2EComparedTest{Spec: "a.spec.ts", TitlePath: []string{title}}
}

func compared(tools ...model.E2EToolComparison) model.E2EComparison {
	return model.E2EComparison{RunID: 71, RunAttempt: 1, BaseBranch: "main", Runs: tools}
}

func TestTextFromCIStaysInsideInlineCode(t *testing.T) {
	t.Parallel()
	hostile := "a`b``` @everyone #1 <img src=x onerror=1> ![i](http://evil.test/i.png) [l](http://evil.test) </details> <!-- x --> | c |\n\n# big\r\n- item\u2028@org/team \u202e**bold** \x1b[31m"
	bad := model.E2EComparedTest{Spec: hostile, Project: hostile, TitlePath: []string{hostile, "`", ""}, Error: hostile}
	list := delta(false, bad, model.E2EComparedTest{TitlePath: []string{" \n "}, Error: "```"})
	c := compared(model.E2EToolComparison{
		Framework: model.E2EPlaywright, Base: &model.E2EBase{RunID: 70, RunNumber: 12, Gaps: []string{model.SkipTooLarge}}, Added: list, Removed: list,
		Failed: model.E2EFailedDelta{New: list, Known: list, Unknown: list, Fixed: list}, Flaky: model.E2EFlakyDelta{New: list, Known: list, Unknown: list, Gone: list},
	}, model.E2EToolComparison{Framework: hostile, NoBase: model.E2ENoBaseRun})
	c.BaseBranch = hostile
	c.Coverage = []model.CoverageNote{{Reason: model.SkipFailed, Artifact: hostile}}
	got := browserMarkdown(c, runURL)
	for i, line := range strings.Split(got, "\n") {
		if strings.Count(line, "`")%2 != 0 {
			t.Errorf("line %d leaves its code open: %q", i+1, line)
		}
	}
	bare := regexp.MustCompile("`[^`\n]*`").ReplaceAllString(got, "")
	bare = regexp.MustCompile(`\]\(https://github\.com/o/r/actions/runs/\d+\)`).ReplaceAllString(bare, "")
	bare = regexp.MustCompile(`</?(details|summary)>|\\.`).ReplaceAllString(bare, "")
	if out := regexp.MustCompile(`@\w|#\d|://|<[a-z/!]|!\[|\]\(|\n#{1,2} |\*\*bold`).FindString(bare); out != "" {
		t.Errorf("%q is outside inline code in\n%s", out, bare)
	}
	if opened, closed := strings.Count(got, "\n<details><summary>"), strings.Count(got, "\n</details>\n"); opened != 5 || closed != 5 {
		t.Errorf("%d foldings are opened and %d closed, want 5", opened, closed)
	}
	if want := "- Playwright: (no text)  \n  `'''`\n"; !strings.Contains(got, want) {
		t.Errorf("no %q in\n%s", want, got)
	}
}

func TestALinkNeedsTheAddressOfARun(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]string{
		runURL:                        "[x](https://github.com/o/r/actions/runs/9/attempts/2)",
		runURL + "/attempts/3":        "[x](https://github.com/o/r/actions/runs/9/attempts/2)",
		"":                            "x",
		"data:text/html,x/runs/1":     "x",
		"https://evil.test/) x/runs/": "x",
	} {
		if got := runLink("x", address, 9, 2); got != want {
			t.Errorf("runLink(%q) = %q, want %q", address, got, want)
		}
	}
}

func TestAnErrorKeepsNoSecret(t *testing.T) {
	t.Parallel()
	secret := "ghp_" + strings.Repeat("a1", 18)
	row := named("signs in")
	row.Error = "Error: 401 for token " + secret
	got := browserMarkdown(compared(model.E2EToolComparison{Failed: model.E2EFailedDelta{Unknown: delta(false, row)}}), runURL)
	if strings.Contains(got, secret) || !strings.Contains(got, "`Error: 401 for token ") {
		t.Errorf("the comment holds the token or lost its error:\n%s", got)
	}
}

func TestASpecThatNeverRanIsNamedOnce(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]string{"a.spec.ts": "`a.spec.ts`", "breaks": "`a.spec.ts › breaks`"} {
		if got := testName(pickedTest{named(title), ""}); got != want {
			t.Errorf("testName(%q) = %s, want %s", title, got, want)
		}
	}
}

func TestLongListsAreCutAndCounted(t *testing.T) {
	t.Parallel()
	var many []model.E2EComparedTest
	for i := range maxTestRows + 5 {
		many = append(many, named(fmt.Sprintf("test %d", i)))
	}
	list := delta(false, many...)
	list.Count = 130
	c := compared(model.E2EToolComparison{Base: &model.E2EBase{}, Failed: model.E2EFailedDelta{New: list, Fixed: delta(true, named("back"))}})
	got := browserMarkdown(c, runURL)
	for _, want := range []string{
		"### Browser tests: 130 new failures, at least 1 fixed\n", "**New failures (130)**", "test 19`\n- and 110 more\n\n", "<summary>Fixed (at least 1)</summary>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

func TestTheSectionSaysWhyThereIsNothingToCompareWith(t *testing.T) {
	t.Parallel()
	for reason, want := range map[string]string{
		model.E2ENoBaseRun:      "`main` has no earlier run of this workflow",
		model.E2ENoBaseReport:   "no browser test report in 3 earlier runs of this workflow on `main`",
		model.E2ENoBaseUnread:   "the reports of the earlier runs on `main` could not be read",
		model.E2ENoBaseFormat:   "the reports on `main` have another format, which names the tests in another way",
		model.E2ENoBaseUnlisted: "the earlier runs on `main` could not be listed",
	} {
		c := compared(model.E2EToolComparison{Framework: model.E2EPlaywright, NoBase: reason, Looked: 3, Failed: model.E2EFailedDelta{Unknown: delta(false, named("breaks"))}})
		got := browserMarkdown(c, runURL)
		if !strings.Contains(got, "Nothing to compare Playwright with: "+want+".\n") || !strings.Contains(got, "### Browser tests: 1 failure with nothing to compare with\n") {
			t.Errorf("%s:\n%s", reason, got)
		}
		c.BaseBranch = ""
		if got = browserMarkdown(c, runURL); !strings.Contains(got, "Nothing to compare Playwright with: the base branch is not known.") {
			t.Errorf("%s without a branch:\n%s", reason, got)
		}
	}
}

func TestMissingResultsAreNamed(t *testing.T) {
	t.Parallel()
	c := compared(
		model.E2EToolComparison{
			Framework: model.E2EPlaywright, Gaps: []string{model.E2EGapRunning, model.SkipMissingShard}, Base: &model.E2EBase{RunID: 70, Gaps: []string{model.SkipTooLarge}},
		},
		model.E2EToolComparison{Framework: model.E2ECypress, Gaps: []string{model.E2EGapReport}, Base: &model.E2EBase{RunID: 70}},
	)
	c.Coverage = []model.CoverageNote{
		{Reason: model.SkipMissingShard, Framework: model.E2EPlaywright, Shard: 2}, {Reason: model.SkipMissingShard, Framework: model.E2EPlaywright, Shard: 4},
		{Reason: model.SkipMissingShard, Framework: model.E2ECypress, Shard: 9},
	}
	got := browserMarkdown(c, runURL)
	for _, want := range []string{
		"### Browser tests: no failed test, results are missing\n",
		"**Results are missing:** other jobs of the run are still going; Playwright: shards 2 and 4 left no report; Cypress: there is no report, and a job failed.\n",
		"The Playwright results of `main` may lack tests: an artifact is too large to read.\n",
		"| Cypress | [this run](" + runURL + ") | n/a | n/a | n/a | n/a | n/a | n/a | n/a |\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	c.Runs = c.Runs[1:]
	if got = browserMarkdown(c, runURL); !strings.HasPrefix(got, "### Browser tests: no report, results are missing\n") {
		t.Errorf("only a lost report:\n%s", got)
	}
}

func TestEveryGapHasItsWords(t *testing.T) {
	t.Parallel()
	for _, gap := range []string{
		model.E2EGapRunning, model.E2EGapStopped, model.E2EGapErrors, model.E2EGapProject, model.E2EGapReport, model.SkipMissingShard, model.SkipFailed, model.SkipExpired,
		model.SkipTooLarge, model.SkipTooManyArtifacts, model.SkipTooManyEntries, model.SkipTruncated, model.SkipUnknownFormat, model.SkipUnknownVersion,
		model.SkipOnlyFailures, model.SkipRanAgain, model.SkipMaybeRanAgain, model.SkipNeverStarted,
	} {
		if got := gapText(gap, nil, model.E2EPlaywright); got == gapText("a new one", nil, model.E2EPlaywright) {
			t.Errorf("%s has no words of its own", gap)
		}
	}
}
