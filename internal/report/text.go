package report

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/redact"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	shownChanges = 8
	shownFacts   = 5
	shownTests   = 10
	shownRows    = 14
	rowsOfALine  = 3
	shaLength    = 7
	bold         = "1"
	dim          = "2"
	red          = "31"
	green        = "32"
	yellow       = "33"
)

type page struct {
	strings.Builder
	screen cli.Screen
}

func (p *page) ink(style, s string) string {
	if !p.screen.Color || s == "" {
		return s
	}
	return "\x1b[" + style + "m" + s + "\x1b[0m"
}

func (p *page) heading(s string) { p.WriteString("\n" + p.ink(bold, s) + "\n") }

func (p *page) say(indent int, style, s string) {
	row, width := "", max(p.screen.Width-indent, 20)
	flush := func() {
		if row != "" {
			p.WriteString(strings.Repeat(" ", indent) + p.ink(style, row) + "\n")
		}
		row = ""
	}
	for _, word := range strings.Fields(plain(s)) {
		if row != "" && utf8.RuneCountInString(row)+1+utf8.RuneCountInString(word) > width {
			flush()
		}
		row = strings.TrimPrefix(row+" "+word, " ")
	}
	flush()
}

func plain(s string) string {
	return clean(strings.NewReplacer("\n", " ", "\r", " ").Replace(redact.Redact(s)))
}

func text(v model.RunView, tests *testResults, s cli.Screen) string {
	p := &page{screen: s}
	p.head(v)
	told := p.why(v)
	p.tests(tests, told)
	p.findings(v)
	p.time(v)
	p.gaps(v.Analysis.Coverage)
	if s.Terminal && v.Run.URL != "" {
		p.WriteString("\n")
		p.say(0, dim, "For an AI agent: mitoshi analyze --format prompt "+v.Run.URL)
		p.say(0, dim, "For a program: --format json")
	}
	return p.String()
}

func stateOf(run model.Run) (words, style string) {
	switch run.Status {
	case model.StatusCompleted:
	case model.StatusInProgress:
		return "has been running for", yellow
	default:
		return "has been waiting for", yellow
	}
	switch run.Conclusion {
	case model.ConclusionSuccess:
		return "passed in", green
	case model.ConclusionFailure:
		return "failed after", red
	case model.ConclusionTimedOut:
		return "ran into its time limit after", red
	case model.ConclusionCancelled:
		return "was cancelled after", yellow
	}
	return strings.ReplaceAll(string(cmp.Or(run.Conclusion, "ended")), "_", " ") + " after", ""
}

func (p *page) head(v model.RunView) {
	words, style := stateOf(v.Run)
	name := plain(v.Run.Repo + ", " + cmp.Or(model.WorkflowInWords(v.Run.Workflow), "run "+strconv.FormatInt(v.Run.ID, 10)))
	p.WriteString(p.ink(bold, name) + " " + p.ink(style, words+" "+textx.Duration(v.Analysis.Totals.WallS)) + "\n")
	if v.Run.Title != v.Run.Workflow {
		p.say(0, "", v.Run.Title)
	}
	sha := v.Run.SHA[:min(len(v.Run.SHA), shaLength)]
	about := slices.DeleteFunc([]string{v.Run.Branch, sha, v.Run.Event, v.Run.Actor}, func(s string) bool { return s == "" })
	p.say(0, dim, strings.Join(about, ", "))
	p.say(0, dim, v.Run.URL)
}

func (p *page) why(v model.RunView) []failureRow {
	rows := failureList(v, diagnosed(v))
	if len(rows) == 0 {
		return nil
	}
	p.heading("Why it failed")
	shown := rows[:min(len(rows), shownFailures)]
	for i, f := range shown {
		if i > 0 {
			p.WriteString("\n")
		}
		p.reason(f)
	}
	if more := len(rows) - shownFailures; more > 0 {
		p.WriteString("\n")
		p.say(2, "", "And "+plural(more, "more failure", "more failures")+". --format json has them all.")
	}
	return shown
}

func (p *page) reason(f failureRow) {
	where := f.job
	if f.step != "" {
		where += ", step " + strconv.Itoa(f.StepNumber) + ": " + f.step
	}
	if others := len(f.jobs) - 1; others > 0 {
		where += " (and the same in " + plural(others, "other job", "other jobs") + ")"
	}
	p.say(2, red, f.Title)
	if at := place(f.Failure); at != "" {
		p.say(2, "", at)
	}
	p.say(2, dim, where)
	if rows := logRows(f.Failure, p.screen.Width-4); len(rows) > 0 {
		p.WriteString("\n")
		for _, row := range rows {
			p.WriteString("    " + p.ink(dim, row) + "\n")
		}
		p.WriteString("\n")
	}
	p.hint(f.Hint)
	if f.url != "" {
		p.say(2, dim, "Log: "+f.url)
	}
}

func logRows(f model.Failure, width int) []string {
	var rows []string
	for _, l := range excerptOf(f, shownExcerpt) {
		rows = append(rows, textx.Rows(clean(l), width, rowsOfALine)...)
	}
	return rows[:min(len(rows), shownRows)]
}

var longCommand = regexp.MustCompile("^(.*?):? `([^` ]+ [^`]{24,})`[;,. ]*(.*)$")

func (p *page) hint(s string) {
	m := longCommand.FindStringSubmatch(plain(s))
	if m == nil {
		p.say(2, "", s)
		return
	}
	p.say(2, "", m[1]+":")
	p.WriteString("    " + m[2] + "\n")
	if first, size := utf8.DecodeRuneInString(m[3]); size > 0 {
		p.say(2, "", string(unicode.ToUpper(first))+m[3][size:])
	}
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return strings.TrimRight(s, " ")
	}
	return string([]rune(s)[:max(n-1, 0)]) + "…"
}

func (p *page) tests(t *testResults, told []failureRow) {
	switch {
	case t == nil:
		return
	case t.err != nil:
		p.heading("Tests")
		p.say(2, "", sentence(unreadTests)+".")
		return
	case !t.found():
		return
	}
	p.heading("Tests: " + headline(t.E2EComparison))
	rows := append(pick(t.E2EComparison, newFailures).rows, pick(t.E2EComparison, unknownFailures).rows...)
	rows = slices.DeleteFunc(rows, func(row pickedTest) bool {
		return slices.ContainsFunc(told, func(f failureRow) bool { return sameTest(f, row) })
	})
	for _, row := range rows[:min(len(rows), shownTests)] {
		p.say(2, red, strings.Join(append([]string{row.Spec}, row.TitlePath...), " › "))
		first, _, _ := strings.Cut(strings.TrimSpace(row.Error), "\n")
		p.say(4, "", first)
	}
	if more := len(rows) - shownTests; more > 0 {
		p.say(2, "", "And "+strconv.Itoa(more)+" more. --format json has them all.")
	}
}

func (p *page) findings(v model.RunView) {
	var change, facts []model.Finding
	for _, f := range sortedFindings(v.Analysis.Findings) {
		if ofFailures(f) {
			continue
		}
		if model.SeverityRank(f.Severity) > model.SeverityRank(model.SeverityInfo) {
			change = append(change, f)
		} else {
			facts = append(facts, f)
		}
	}
	names := placeNames(v)
	if len(change) > 0 {
		p.heading("What to change")
	}
	for i, f := range change[:min(len(change), shownChanges)] {
		if i > 0 {
			p.WriteString("\n")
		}
		saving := ""
		if s := f.Savings.Seconds; s != nil && *s > 0 {
			saving = " (up to " + textx.Duration(*s) + ")"
		}
		p.say(2, bold, f.Title+saving)
		p.say(4, "", names(f))
		p.say(4, "", f.Happened)
		p.say(4, "", f.Action.Text)
		p.say(4, dim, f.Detector+", "+f.Severity)
	}
	if more := len(change) - shownChanges; more > 0 {
		p.say(2, "", "And "+strconv.Itoa(more)+" more. --format json has them all.")
	}
	if len(facts) > 0 {
		p.heading("Good to know")
	}
	for _, f := range facts[:min(len(facts), shownFacts)] {
		said := f.Title
		if at := names(f); at != "" {
			said += ": " + at
		}
		p.say(2, "", said)
	}
	if more := len(facts) - shownFacts; more > 0 {
		p.say(2, "", "And "+strconv.Itoa(more)+" more. --format json has them all.")
	}
}

func placeNames(v model.RunView) func(model.Finding) string {
	jobs := map[int64]model.JobView{}
	for _, j := range v.Jobs {
		jobs[j.ID] = j
	}
	return func(f model.Finding) string {
		j, ok := jobs[f.JobID]
		if !ok || f.Untrusted["jobs"] != "" || f.Untrusted["path"] != "" {
			return detect.Place(f)
		}
		for _, s := range j.StepViews {
			if s.Number == f.Step {
				return j.Name + ", step " + strconv.Itoa(s.Number) + ": " + s.Name
			}
		}
		return j.Name
	}
}

func (p *page) time(v model.RunView) {
	steps := slowestSteps(v)
	if len(steps) == 0 {
		return
	}
	p.heading("Where the time goes")
	for _, s := range steps {
		row := fmt.Sprintf("  %8s  %3.0f%% of its job  %s", textx.Duration(s.step.DurationS), s.step.PctOfJob, plain(s.job+" › "+s.step.Name))
		p.WriteString(clip(row, p.screen.Width) + "\n")
	}
	if m := v.Analysis.Totals.RunnerS; m > 0 {
		said := "Machine time of all jobs: " + textx.Duration(m)
		if usd := v.Analysis.Totals.CostUSD; usd != nil {
			said += ", about " + fmtUSD(*usd) + " at list price"
		}
		p.say(2, dim, said)
	}
}

func (p *page) gaps(c model.Coverage) {
	if said := notChecked(c); said != "" {
		p.WriteString("\n")
		p.say(0, dim, "Not checked: "+said)
	}
}

var sourcesRead = map[string]string{"history": "Earlier runs", "samples": "Measurements", "diagnosis": "Failures", "vtc": "Test reports", "store": "Storage"}

func notChecked(c model.Coverage) string {
	var reasons []string
	names := map[string][]string{}
	for _, s := range c.Skipped {
		if names[s.Reason] == nil {
			reasons = append(reasons, s.Reason)
		}
		names[s.Reason] = append(names[s.Reason], cmp.Or(sourcesRead[s.ID], detect.DescribeOne(s.ID).Name))
	}
	said := make([]string, len(reasons))
	for i, why := range reasons {
		said[i] = strings.Join(names[why], ", ") + " (" + why + ")"
	}
	return strings.Join(said, "; ")
}
