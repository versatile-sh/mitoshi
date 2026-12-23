package report

import (
	"cmp"
	"io"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cli"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const shownRanking = 5

// WriteTests prints for a person the tests of repo that fail most, are slowest or are flaky; since is how far back the server looked, as it was asked.
func WriteTests(w io.Writer, repo, since string, rep model.TestsReport, s cli.Screen) error {
	p := &page{screen: s}
	p.WriteString(p.ink(bold, plain(repo+", "+lookedBack(since))) + "\n")
	c := rep.Coverage
	if c.RunsWithReports > 0 {
		p.say(0, dim, plural(c.Cases, "result", "results")+" of tests in "+plural(c.RunsWithReports, "run", "runs"))
		if len(rep.Failing) == 0 {
			p.say(0, green, "No test failed.")
		}
	}
	p.ranking("Fail most", rep.Failing, func(t model.TestStat) string { return "failed " + times(t.Failed, t.Runs) })
	p.ranking("Pass and fail on the same commit (flaky)", rep.Flaky, func(t model.TestStat) string { return times(t.Flaky, t.Runs) })
	p.ranking("Slowest", rep.Slowest, howLong)
	p.ranking("Set aside (quarantine)", rep.Quarantined, func(t model.TestStat) string { return "failed " + times(t.Failed, t.Runs) })
	if c.RunsWithReports == 0 && c.Pending == 0 {
		p.WriteString("\n")
		p.say(0, "", noReports(c))
	}
	if c.Pending > 0 {
		p.WriteString("\n")
		p.say(0, yellow, "The reports of "+plural(c.Pending, "more run", "more runs")+" are still being read. Ask again in a minute.")
	}
	_, err := io.WriteString(w, p.String())
	return err
}

func (p *page) ranking(title string, rows []model.TestStat, how func(model.TestStat) string) {
	if len(rows) == 0 {
		return
	}
	p.heading(title)
	for _, t := range rows[:min(len(rows), shownRanking)] {
		p.say(2, "", t.Name)
		said := []string{how(t)}
		for _, at := range []string{cmp.Or(t.File, t.Suite), t.Project} {
			if at != "" && at != t.Name {
				said = append(said, at)
			}
		}
		p.say(4, dim, strings.Join(said, ", "))
	}
	if more := len(rows) - shownRanking; more > 0 {
		p.say(2, "", "And "+strconv.Itoa(more)+" more. --format json has them all.")
	}
}

func lookedBack(since string) string {
	for unit, name := range map[string]string{"d": "day", "h": "hour"} {
		if n, err := strconv.Atoi(strings.TrimSuffix(since, unit)); err == nil && strings.HasSuffix(since, unit) {
			return "the last " + plural(n, name, name+"s")
		}
	}
	return "since " + since
}

func times(n, of int) string { return strconv.Itoa(n) + " of " + plural(of, "time", "times") }

func howLong(t model.TestStat) string {
	usual, slow := textx.Duration(t.P50S), textx.Duration(t.P95S)
	if usual == slow {
		return usual
	}
	return "usually " + usual + ", sometimes " + slow
}

func noReports(c model.TestsCoverage) string {
	switch {
	case c.RunsConsidered == 0:
		return "No run ended in this time. --since 30d looks further back."
	case c.RunsUnread > 0 || c.RunsFailed > 0:
		return "The test reports of the runs could not be read. Ask again, and see mitoshi doctor."
	}
	return "None of " + plural(c.RunsConsidered, "run", "runs") + " kept a test report. Upload one with actions/upload-artifact under a name that matches " + strings.Join(c.Globs, ", ") + "."
}
