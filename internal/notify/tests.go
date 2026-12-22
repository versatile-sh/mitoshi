package notify

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// The events of the browser tests of a default branch.
const (
	EventBrokenTest = "broken_test"
	EventFlakyRate  = "flaky_rate"
)

const maxTests = 10

var (
	testEvents = []string{EventBrokenTest, EventFlakyRate}
	flakyLimit = regexp.MustCompile(`^[1-9]?[0-9]$`)
)

// TestsView is what the results of one run changed in the browser tests of the default branch. Page is the address of those tests in Mitoshi, empty when
// the server has no public one, and Flaky lists the tests that were flaky in most runs, the worst first.
type TestsView struct {
	Run    model.Run
	Change model.E2EChange
	Page   string
	Flaky  func() []model.E2ETestStat
}

// TestRun is the run a test fails since.
type TestRun struct {
	ID      int64     `json:"run_id"`
	Attempt int       `json:"attempt"`
	SHA     string    `json:"sha,omitempty"`
	At      time.Time `json:"at"`
}

// TestInfo is one browser test of a Payload; FailingSince comes with broken_test and FlakyRuns with flaky_rate.
type TestInfo struct {
	ID           string   `json:"id"`
	Framework    string   `json:"framework"`
	Spec         string   `json:"spec"`
	Title        string   `json:"title"`
	Project      string   `json:"project,omitempty"`
	URL          string   `json:"url,omitempty"`
	FailingSince *TestRun `json:"failing_since,omitempty"`
	FlakyRuns    int      `json:"flaky_runs,omitempty"`
}

// BrokenTests is the part of a Payload that says which tests one run broke; Total counts also the ones that Tests leaves out.
type BrokenTests struct {
	Total int        `json:"total"`
	Tests []TestInfo `json:"tests"`
}

// FlakyRate is the part of a Payload that says how many of the newest Runs had a flaky test, and which tests were flaky most often.
type FlakyRate struct {
	Percent   float64    `json:"percent"`
	Above     int        `json:"above"`
	FlakyRuns int        `json:"flaky_runs"`
	Runs      int        `json:"runs"`
	Total     int        `json:"total"`
	Tests     []TestInfo `json:"tests"`
}

type testNews struct {
	severity string
	title    string
	over     string
	raised   []string
	fine     func(id string) bool
	broken   *BrokenTests
	flaky    *FlakyRate
}

// TakesTests reports whether a sink wants to know about the browser tests of repo.
func (n *Notifier) TakesTests(repo string) bool {
	return n != nil && slices.ContainsFunc(n.current(), func(s *sink) bool {
		_, broken := s.kinds[EventBrokenTest]
		_, flaky := s.kinds[EventFlakyRate]
		return (broken || flaky) && s.spec.Takes(repo)
	})
}

// ObserveTests queues at most one notification per sink and event for what v changed; it never blocks.
func (n *Notifier) ObserveTests(v TestsView) {
	if n == nil {
		return
	}
	worst := sync.OnceValue(func() []model.E2ETestStat {
		if v.Flaky == nil {
			return nil
		}
		return v.Flaky()
	})
	n.list.RLock()
	defer n.list.RUnlock()
	for _, s := range n.sinks {
		for _, kind := range testEvents {
			limit, wanted := s.kinds[kind]
			if !wanted || !s.spec.Takes(v.Run.Repo) {
				continue
			}
			var news testNews
			if kind == EventBrokenTest {
				news = brokenNews(v)
			} else {
				news = flakyNews(v, number(limit), worst)
			}
			j := job{key: fmt.Sprintf("%s|%s|%d|%d|%s", s.id, v.Run.Repo, v.Run.ID, v.Run.Attempt, kind), kind: kind}
			raised := len(news.raised) > 0
			if s.incident() {
				j.alert = n.trackTests(s, v, kind, news)
				if raised = j.alert.key != ""; j.alert.resolve {
					j.kind = "resolve"
				}
			}
			if raised {
				j.payload = payloadOf(j.kind, model.RunView{Run: v.Run}, nil, n.opt.Now())
				j.payload.BrokenTests, j.payload.FlakyRate = news.broken, news.flaky
				n.offer(s, j, kind)
			}
		}
	}
}

func number(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func brokenNews(v TestsView) testNews {
	out := testNews{
		severity: model.SeverityHigh, over: "The broken browser tests pass again in " + v.Run.Repo,
		fine: func(id string) bool { return v.Change.Working[id] },
	}
	broke := v.Change.Broke
	if len(broke) == 0 {
		return out
	}
	out.broken = &BrokenTests{Total: len(broke), Tests: []TestInfo{}}
	for i, b := range broke {
		out.raised = append(out.raised, b.Test.ID)
		if i < maxTests {
			t := testInfo(v.Page, b.Framework, b.Test.ID, b.Test.Spec, b.Test.Project, b.Test.TitlePath)
			t.FailingSince = &TestRun{ID: b.Since.RunID, Attempt: b.Since.RunAttempt, SHA: b.Since.SHA, At: b.Since.At.UTC()}
			out.broken.Tests = append(out.broken.Tests, t)
		}
	}
	out.title = plural(len(broke), "browser test broke", "browser tests broke") + " in " + v.Run.Repo
	return out
}

func flakyNews(v TestsView, limit int, worst func() []model.E2ETestStat) testNews {
	out := testNews{
		severity: model.SeverityMedium, over: fmt.Sprintf("The flaky rate of %s is at or below %d%% again", v.Run.Repo, limit),
		fine: func(string) bool { return !above(v.Change.After, limit) },
	}
	if len(v.Change.Before) == 0 || above(v.Change.Before, limit) || len(v.Change.After) == 0 || !v.Change.After[0].Above(limit) {
		return out
	}
	now, tests := v.Change.After[0], worst()
	out.raised = []string{EventFlakyRate}
	out.flaky = &FlakyRate{Percent: now.Percent(), Above: limit, FlakyRuns: now.Flaky, Runs: now.Runs, Total: len(tests), Tests: []TestInfo{}}
	for _, t := range tests[:min(maxTests, len(tests))] {
		info := testInfo(v.Page, t.Framework, t.ID, t.Spec, t.Project, t.TitlePath)
		info.FlakyRuns = *t.Flaky
		out.flaky.Tests = append(out.flaky.Tests, info)
	}
	out.title = fmt.Sprintf("The flaky rate of %s is %s%%, above %d%%", v.Run.Repo, percent(now.Percent()), limit)
	return out
}

func above(shares []model.E2EFlakyShare, limit int) bool {
	return slices.ContainsFunc(shares, func(s model.E2EFlakyShare) bool { return s.Above(limit) })
}

func testInfo(page, framework, id, spec, project string, title []string) TestInfo {
	out := TestInfo{ID: id, Framework: framework, Spec: clip(spec, 300), Project: clip(project, 100), Title: clip(strings.Join(title, " › "), 300)}
	if page != "" {
		out.URL = page + "/test/" + id
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func percent(p float64) string { return strconv.FormatFloat(p, 'f', -1, 64) }

func (n *Notifier) trackTests(s *sink, v TestsView, kind string, news testNews) alert {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := dedupKey(v.Run.Repo, kind)
	open, was := s.tests[key], len(s.tests[key]) > 0
	for id, at := range open {
		if news.fine(id) && v.Change.At.After(at) {
			delete(open, id)
		}
	}
	if len(news.raised) == 0 {
		if was && len(open) == 0 {
			delete(s.tests, key)
			return alert{key: key, rule: kind, title: news.over, resolve: true}
		}
		return alert{}
	}
	if open == nil {
		open = map[string]time.Time{}
	}
	for _, id := range news.raised[:min(len(news.raised), maxOpenKeys)] {
		open[id] = v.Change.At
	}
	if s.tests[key] != nil || len(s.tests) < maxOpenKeys {
		s.tests[key] = open
	}
	return alert{key: key, rule: kind, severity: news.severity, title: news.title}
}

type testLine struct{ name, url, note string }

func testLines(p Payload) (head string, lines []testLine, more int) {
	var tests []TestInfo
	switch {
	case p.BrokenTests != nil:
		head = plural(p.BrokenTests.Total, "browser test broke", "browser tests broke") + " on the default branch"
		tests, more = p.BrokenTests.Tests, p.BrokenTests.Total-len(p.BrokenTests.Tests)
	case p.FlakyRate != nil:
		r := p.FlakyRate
		head = fmt.Sprintf("%d of the last %d runs of the default branch had a flaky browser test: %s%%, above %d%%", r.FlakyRuns, r.Runs, percent(r.Percent), r.Above)
		tests, more = r.Tests, r.Total-len(r.Tests)
	}
	for _, t := range tests {
		l := testLine{name: t.Spec + " › " + t.Title, url: t.URL}
		if t.Project != "" {
			l.name += " [" + t.Project + "]"
		}
		if t.FailingSince != nil {
			l.note = "failing since " + t.FailingSince.At.Format("2006-01-02 15:04") + " UTC"
			if sha := t.FailingSince.SHA; sha != "" {
				l.note += ", commit " + sha[:min(7, len(sha))]
			}
		} else {
			l.note = "flaky in " + plural(t.FlakyRuns, "run", "runs")
		}
		lines = append(lines, l)
	}
	return head, lines, more
}

func slackTests(p Payload) []string {
	head, lines, more := testLines(p)
	if head == "" {
		return nil
	}
	out := []string{head}
	for _, l := range lines {
		name := slackEscaper.Replace(l.name)
		if l.url != "" {
			name = "<" + l.url + "|" + name + ">"
		}
		out = append(out, "- "+name+", "+l.note)
	}
	if more > 0 {
		out = append(out, fmt.Sprintf("and %d more", more))
	}
	return out
}
