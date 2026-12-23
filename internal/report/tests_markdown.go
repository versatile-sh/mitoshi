package report

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/redact"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	maxTestRows = 20
	testCap     = 240
	errorCap    = 300
	lineBreak   = "  \n"
)

type picked struct {
	count   int
	partial bool
	rows    []pickedTest
}

type pickedTest struct {
	model.E2EComparedTest
	tool string
}

func pick(c model.E2EComparison, list func(model.E2EToolComparison) *model.E2EDelta) picked {
	var out picked
	for _, tool := range c.Runs {
		d, name := list(tool), ""
		if d == nil {
			continue
		}
		if len(c.Runs) > 1 {
			name = toolName(tool.Framework)
		}
		out.count, out.partial = out.count+d.Count, out.partial || d.Partial
		for _, t := range d.Tests {
			out.rows = append(out.rows, pickedTest{t, name})
		}
	}
	return out
}

func (p picked) amount() string {
	if p.partial && p.count > 0 {
		return "at least " + strconv.Itoa(p.count)
	}
	return strconv.Itoa(p.count)
}

func newFailures(t model.E2EToolComparison) *model.E2EDelta     { return t.Failed.New }
func knownFailures(t model.E2EToolComparison) *model.E2EDelta   { return t.Failed.Known }
func unknownFailures(t model.E2EToolComparison) *model.E2EDelta { return t.Failed.Unknown }
func fixedTests(t model.E2EToolComparison) *model.E2EDelta      { return t.Failed.Fixed }
func newFlaky(t model.E2EToolComparison) *model.E2EDelta        { return t.Flaky.New }
func knownFlaky(t model.E2EToolComparison) *model.E2EDelta      { return t.Flaky.Known }
func unknownFlaky(t model.E2EToolComparison) *model.E2EDelta    { return t.Flaky.Unknown }
func addedTests(t model.E2EToolComparison) *model.E2EDelta      { return t.Added }
func removedTests(t model.E2EToolComparison) *model.E2EDelta    { return t.Removed }
func asideFailures(t model.E2EToolComparison) *model.E2EDelta   { return t.Failed.Quarantined }
func asideFlaky(t model.E2EToolComparison) *model.E2EDelta      { return t.Flaky.Quarantined }

func code(s string, limit int) string {
	s = strings.ReplaceAll(strings.Join(strings.Fields(line(s, limit)), " "), "`", "'")
	if s == "" {
		return "(no text)"
	}
	return "`" + s + "`"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func lostReport(t model.E2EToolComparison) bool { return slices.Contains(t.Gaps, model.E2EGapReport) }

func headline(c model.E2EComparison) string {
	fresh, known, unknown := pick(c, newFailures), pick(c, knownFailures), pick(c, unknownFailures)
	var said []string
	if fresh.count > 0 {
		said = append(said, plural(fresh.count, "new failure", "new failures"))
	}
	if known.count > 0 {
		said = append(said, plural(known.count, "known failure", "known failures"))
	}
	if unknown.count > 0 {
		said = append(said, plural(unknown.count, "failure", "failures")+" with nothing to compare with")
	}
	if aside := pick(c, asideFailures); aside.count > 0 {
		said = append(said, plural(aside.count, "failure", "failures")+" in quarantine")
	}
	if len(said) == 0 && slices.ContainsFunc(c.Runs, func(t model.E2EToolComparison) bool { return !lostReport(t) }) {
		said = append(said, "no failed test")
	} else if len(said) == 0 {
		said = append(said, "no report")
	}
	if fixed := pick(c, fixedTests); fixed.count > 0 {
		said = append(said, fixed.amount()+" fixed")
	}
	if flaky := pick(c, newFlaky); flaky.count > 0 {
		said = append(said, strconv.Itoa(flaky.count)+" newly flaky")
	}
	if len(missingParts(c)) > 0 {
		said = append(said, "results are missing")
	}
	return strings.Join(said, ", ")
}

func runLink(text, runURL string, id int64, attempt int) string {
	at := strings.LastIndex(runURL, "/runs/")
	if at < 0 || !strings.HasPrefix(runURL, "http") || strings.ContainsAny(runURL, " ()<>\"'`\\") {
		return text
	}
	link := runURL[:at+len("/runs/")] + strconv.FormatInt(id, 10)
	if attempt > 1 {
		link += "/attempts/" + strconv.Itoa(attempt)
	}
	return "[" + text + "](" + link + ")"
}

func orNA(n *int) string {
	if n == nil {
		return "n/a"
	}
	return strconv.Itoa(*n)
}

func took(ms *int64) string {
	if ms == nil {
		return "n/a"
	}
	return textx.Duration(float64(*ms) / 1000)
}

func writeTotals(b *strings.Builder, tool, run string, t model.E2ETotals, ms *int64) {
	fmt.Fprintf(b, "| %s | %s | %d | %d | %d | %s | %d | %s | %s |\n", tool, run, t.Tests, t.Passed, t.Failed, orNA(t.Flaky), t.Skipped, orNA(t.NotRun), took(ms))
}

func writeTools(b *strings.Builder, c model.E2EComparison, runURL string) {
	b.WriteString("| Tool | Run | Tests | Passed | Failed | Flaky | Skipped | Not run | Time |\n")
	b.WriteString("| --- | --- | --: | --: | --: | --: | --: | --: | --: |\n")
	here := runLink("this run", runURL, c.RunID, c.RunAttempt)
	for _, t := range c.Runs {
		if lostReport(t) {
			fmt.Fprintf(b, "| %s | %s | n/a | n/a | n/a | n/a | n/a | n/a | n/a |\n", toolName(t.Framework), here)
		} else {
			writeTotals(b, toolName(t.Framework), here, t.Totals, t.DurationMS)
		}
		if t.Base == nil {
			continue
		}
		name := esc(c.BaseBranch, nameCap)
		if t.Base.RunNumber > 0 {
			name += ", run " + strconv.Itoa(t.Base.RunNumber)
		}
		writeTotals(b, "", runLink(name, runURL, t.Base.RunID, t.Base.RunAttempt), t.Base.Totals, t.Base.DurationMS)
	}
	b.WriteString("\n")
}

func testName(t pickedTest) string {
	parts := t.TitlePath
	if t.Spec != "" && (len(parts) != 1 || parts[0] != t.Spec) {
		parts = append([]string{t.Spec}, parts...)
	}
	name := code(strings.Join(parts, " › "), testCap)
	if t.Project != "" {
		name += " in " + code(t.Project, nameCap)
	}
	if t.Added {
		name += " (added)"
	}
	if q := t.Quarantine; q != nil && q.Expired {
		name += " (its quarantine ended on " + q.Until.UTC().Format(time.DateOnly) + ")"
	}
	if t.tool != "" {
		return t.tool + ": " + name
	}
	return name
}

func quarantineText(q *model.QuarantineEntry) string {
	text := "in quarantine"
	if q.Until != nil {
		text += " until " + q.Until.UTC().Format(time.DateOnly)
	}
	if q.Reason != "" {
		text += ": " + code(q.Reason, errorCap)
	}
	return text
}

func writeTests(b *strings.Builder, p picked, errors bool) {
	shown := p.rows[:min(len(p.rows), maxTestRows)]
	for _, t := range shown {
		b.WriteString("- " + testName(t))
		if errors && t.Error != "" {
			b.WriteString(lineBreak + "  " + code(strings.ReplaceAll(redact.Redact(t.Error), "\n", " · "), errorCap))
		}
		if t.Quarantine.Holds() {
			b.WriteString(lineBreak + "  " + quarantineText(t.Quarantine))
		}
		b.WriteString("\n")
	}
	if more := p.count - len(shown); more > 0 {
		fmt.Fprintf(b, "- and %d more\n", more)
	}
	b.WriteString("\n")
}

func writeOpen(b *strings.Builder, title string, p picked) {
	if p.count > 0 {
		fmt.Fprintf(b, "**%s (%s)**\n\n", title, p.amount())
		writeTests(b, p, true)
	}
}

func writeFolded(b *strings.Builder, title string, p picked) {
	if p.count > 0 {
		fmt.Fprintf(b, "<details><summary>%s (%s)</summary>\n\n", title, p.amount())
		writeTests(b, p, false)
		b.WriteString("</details>\n\n")
	}
}

func noBaseText(t model.E2EToolComparison, branch string) string {
	if branch == "" {
		return "the base branch is not known"
	}
	on := code(branch, nameCap)
	switch t.NoBase {
	case model.E2ENoBaseRun:
		return on + " has no earlier run of this workflow"
	case model.E2ENoBaseReport:
		return "no test report in " + plural(t.Looked, "earlier run", "earlier runs") + " of this workflow on " + on
	case model.E2ENoBaseUnread:
		return "the reports of the earlier runs on " + on + " could not be read"
	case model.E2ENoBaseFormat:
		return "the reports on " + on + " have another format, which names the tests in another way"
	}
	return "the earlier runs on " + on + " could not be listed"
}

func writeRemarks(b *strings.Builder, c model.E2EComparison) {
	if parts := missingParts(c); len(parts) > 0 {
		b.WriteString("**Results are missing:** " + strings.Join(parts, "; ") + ".\n\n")
	}
	for _, t := range c.Runs {
		name := toolName(t.Framework)
		switch {
		case t.Base == nil:
			fmt.Fprintf(b, "Nothing to compare %s with: %s.\n\n", name, noBaseText(t, c.BaseBranch))
		case len(t.Base.Gaps) > 0:
			var why []string
			for _, gap := range t.Base.Gaps {
				why = append(why, gapText(gap, nil, t.Framework))
			}
			fmt.Fprintf(b, "The %s results of %s may lack tests: %s.\n\n", name, code(c.BaseBranch, nameCap), strings.Join(why, "; "))
		}
	}
	if added, removed := pick(c, addedTests), pick(c, removedTests); added.count+removed.count > 0 {
		fmt.Fprintf(b, "Tests added: %s. Tests that are gone: %s (deleted, renamed, or left out by a filter).\n\n", added.amount(), removed.amount())
	}
}

func testsMarkdown(c model.E2EComparison, runURL string) string {
	var b strings.Builder
	if len(c.Runs) == 0 {
		b.WriteString("### Tests: no report\n\n")
		text := "No test report was found in " + runLink("this run", runURL, c.RunID, c.RunAttempt)
		if parts := missingParts(c); len(parts) > 0 {
			text += ": " + strings.Join(parts, "; ")
		}
		return b.String() + text + ".\n\n"
	}
	b.WriteString("### Tests: " + headline(c) + "\n\n")
	writeTools(&b, c, runURL)
	writeOpen(&b, "New failures", pick(c, newFailures))
	writeOpen(&b, "Failures with nothing to compare with", pick(c, unknownFailures))
	writeFolded(&b, "Known failures", pick(c, knownFailures))
	writeFolded(&b, "Failed in quarantine", pick(c, asideFailures))
	writeFolded(&b, "Fixed", pick(c, fixedTests))
	writeFolded(&b, "Newly flaky", pick(c, newFlaky))
	writeFolded(&b, "Flaky before too", pick(c, knownFlaky))
	writeFolded(&b, "Flaky, with nothing to compare with", pick(c, unknownFlaky))
	writeFolded(&b, "Flaky in quarantine", pick(c, asideFlaky))
	writeRemarks(&b, c)
	return b.String()
}

func (t *testResults) section(runURL string, always bool) string {
	switch {
	case t == nil:
		return ""
	case t.err != nil:
		return "### Tests: not available\n\n" + sentence(unreadTests) + ".\n\n"
	case !t.found() && !always:
		return ""
	}
	return testsMarkdown(t.E2EComparison, runURL)
}
