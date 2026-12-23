package card

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func pull(state string) model.PRSummary {
	return model.PRSummary{Repo: "octo/shop", Number: 12, Title: "fix: the cart", Author: "octocat", Branch: "fix/cart", Base: "main", State: state}
}

func check(name string, status model.Status, end model.Conclusion, from, long float64) model.Check {
	c := model.Check{Name: name, Status: status, Conclusion: end, DurationS: long}
	if from >= 0 {
		at := began.Add(time.Duration(from * float64(time.Second)))
		c.StartedAt = &at
	}
	return c
}

func over(name string, end model.Conclusion, from, long float64) model.Check {
	return check(name, model.StatusCompleted, end, from, long)
}

func whole(name string, end model.Conclusion, from, long float64) model.Check {
	c := over(name, end, from, long)
	c.RunID = 42
	return c
}

func TestWordsOfAPullRequest(t *testing.T) {
	good, bad, cut, none := model.ConclusionSuccess, model.ConclusionFailure, model.ConclusionCancelled, model.Conclusion("")
	open := pull(model.PRStateOpen)
	sketch, listed, nobody, blank, foreign := open, open, open, open, open
	sketch.Draft = true
	listed.Checks = model.CheckRollup{Total: 9, Success: 5, Failure: 2, Skipped: 1, Cancelled: 1}
	nobody.Author, nobody.Base = "", ""
	blank.Title = "  "
	foreign.Title = "修复购物车"
	three := []model.Check{over("lint", good, 0, 5), over("test", good, 0, 60), over("docs", model.ConclusionSkipped, 0, 0), over("size", "neutral", 0, 1), over("e2e", good, 10, 80)}
	for name, c := range map[string]struct {
		pr                  model.PRSummary
		checks              []model.Check
		word, title, text   string
		value, count, facts string
		branches            fork
	}{
		"passed":            {open, three, "Passed", "fix: the cart", "#12 in octo/shop by octocat. Passed.", "1m 30s", "3 checks passed", "[{Took 1m 30s} {Checks 3 passed}]", noFork},
		"failed":            {open, append([]model.Check{over("lint / go", bad, 0, 5), over("e2e", "timed_out", 0, 9)}, three...), "Failed", "fix: the cart", "#12 in octo/shop by octocat. Failed: lint / go and e2e.", "1m 30s", "2 of 5 checks failed", "[{Took 1m 30s} {Checks 3 passed, 2 failed}]", noFork},
		"running":           {open, append([]model.Check{check("deploy", model.StatusInProgress, none, 90, 10), check("last", model.StatusQueued, none, -1, 0)}, three...), "Running", "fix: the cart", "#12 in octo/shop by octocat. Running.", "1m 40s", "3 of 5 checks done", "[{Running for 1m 40s} {Checks 3 of 5 done}]", noFork},
		"between two runs":  {open, append([]model.Check{check("last", model.StatusQueued, none, -1, 0)}, three...), "Running", "fix: the cart", "#12 in octo/shop by octocat. Running.", "1m 30s", "3 of 4 checks done", "[{Running for 1m 30s} {Checks 3 of 4 done}]", noFork},
		"queued":            {open, []model.Check{check("a", model.StatusQueued, none, -1, 0), check("b", model.StatusQueued, none, -1, 0)}, "Queued", "fix: the cart", "#12 in octo/shop by octocat. Queued.", "0 of 2", "checks done", "[{Checks 0 of 2 done}]", noFork},
		"cancelled":         {open, []model.Check{over("a", cut, 0, 4)}, "Cancelled", "fix: the cart", "#12 in octo/shop by octocat. Cancelled.", "4s", "0 of 1 check passed", "[{Took 4s} {Checks 1 cancelled}]", noFork},
		"by its runs":       {open, []model.Check{whole("ci", bad, 0, 60), whole("docs", good, 0, 5)}, "Failed", "fix: the cart", "#12 in octo/shop by octocat. Failed: ci.", "1m 00s", "1 of 2 runs failed", "[{Took 1m 00s} {Runs 1 passed, 1 failed}]", noFork},
		"by one run":        {open, []model.Check{whole("ci", good, 0, 60)}, "Passed", "fix: the cart", "#12 in octo/shop by octocat. Passed.", "1m 00s", "1 run passed", "[{Took 1m 00s} {Runs 1 passed}]", noFork},
		"by both":           {open, append([]model.Check{whole("ci", good, 0, 60)}, three...), "Passed", "fix: the cart", "#12 in octo/shop by octocat. Passed.", "1m 30s", "by octocat", "[{Took 1m 30s}]", noFork},
		"merged":            {pull(model.PRStateMerged), three, "Merged", "fix: the cart", "#12 in octo/shop by octocat. Merged into main.", "into main", "3 checks passed", "[{Took 1m 30s} {Checks 3 passed}]", noFork},
		"merged, no checks": {pull(model.PRStateMerged), nil, "Merged", "fix: the cart", "#12 in octo/shop by octocat. Merged into main.", "into main", "by octocat", "[]", forkMerged},
		"closed":            {pull(model.PRStateClosed), three, "Closed", "fix: the cart", "#12 in octo/shop by octocat. Closed without merging.", "not merged", "3 checks passed", "[{Took 1m 30s} {Checks 3 passed}]", noFork},
		"closed, no checks": {pull(model.PRStateClosed), nil, "Closed", "fix: the cart", "#12 in octo/shop by octocat. Closed without merging.", "not merged", "by octocat", "[]", forkClosed},
		"open":              {open, nil, "Open", "fix: the cart", "#12 in octo/shop by octocat. Open.", "into main", "by octocat", "[]", forkOpen},
		"draft":             {sketch, nil, "Draft", "fix: the cart", "#12 in octo/shop by octocat. Draft.", "into main", "by octocat", "[]", forkOpen},
		"only counted":      {listed, nil, "Failed", "fix: the cart", "#12 in octo/shop by octocat. Failed.", "2 of 8", "checks failed", "[{Checks 5 passed, 2 failed, 1 cancelled}]", forkOpen},
		"by nobody":         {nobody, nil, "Open", "fix: the cart", "#12 in octo/shop. Open.", "", "", "[]", forkOpen},
		"without a title":   {blank, nil, "Open", "Pull request #12", "#12 in octo/shop by octocat. Open.", "into main", "by octocat", "[]", forkOpen},
		"in another script": {foreign, nil, "Open", "修复购物车", "#12 in octo/shop by octocat. Open.", "into main", "by octocat", "[]", forkOpen},
	} {
		got := Pull(c.pr, c.checks)
		if got.drawn.state.word != c.word || got.Title != c.title || got.Text != c.text || got.drawn.value != c.value || got.drawn.count != c.count || fmt.Sprint(got.Facts) != c.facts || got.drawn.fork != c.branches {
			t.Errorf("%s: %s | %q | %q | %q | %q | %v | %d", name, got.drawn.state.word, got.Title, got.Text, got.drawn.value, got.drawn.count, got.Facts, got.drawn.fork)
		}
		if got.drawn.repo != "octo/shop #12" || got.drawn.branch != "fix/cart" {
			t.Errorf("%s: %q, %q", name, got.drawn.repo, got.drawn.branch)
		}
		if len(got.drawn.rows) > 0 != (c.branches == noFork) {
			t.Errorf("%s: %d rows", name, len(got.drawn.rows))
		}
	}
	if got := Pull(foreign, nil).drawn.title; got != "Pull request #12" {
		t.Errorf("a title that cannot be drawn: %q", got)
	}
}

func TestThePictureOfAPullRequestIsTold(t *testing.T) {
	good := model.ConclusionSuccess
	for want, checks := range map[string][]model.Check{
		"The timeline of 2 checks. Passed, 1m 30s, 2 checks passed.": {over("test", good, 0, 60), over("e2e", good, 10, 80), over("docs", model.ConclusionSkipped, 0, 0)},
		"The timeline of 1 run. Passed, 1m 00s, 1 run passed.":       {whole("ci", good, 0, 60)},
		"The timeline of its checks. Passed, 1m 00s, by octocat.":    {whole("ci", good, 0, 60), over("size", good, 0, 1)},
		"Open, into main, by octocat.":                               nil,
	} {
		if got := Pull(pull(model.PRStateOpen), checks).Alt; got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestTheChecksStandTogether(t *testing.T) {
	good := model.ConclusionSuccess
	jobs, took := jobsOf([]model.Check{
		over("late", good, 9000, 30), check("waits", model.StatusQueued, "", -1, 0), over("first", good, 0, 100),
		over("beside", good, 20, 50), over("soon", good, 140, 10), over("skipped", model.ConclusionSkipped, 500, 0),
	})
	var got []string
	for _, j := range jobs {
		got = append(got, fmt.Sprintf("%s %.0f+%.0f", j.Name, j.OffsetS, j.DurationS))
	}
	if strings.Join(got, ", ") != "first 0+100, beside 20+50, soon 140+10, late 150+30, waits 0+0" || took != 180 {
		t.Errorf("%q in %.0f seconds", got, took)
	}
}

func TestWordsOfARepository(t *testing.T) {
	number := func(v float64) *float64 { return &v }
	good, bad := model.SparkPoint{DurationS: 60, Conclusion: model.ConclusionSuccess}, model.SparkPoint{DurationS: 30, Conclusion: model.ConclusionFailure}
	for name, c := range map[string]struct {
		repo                           model.RepoCard
		word, text, value, count, fact string
		columns                        int
	}{
		"healthy":      {model.RepoCard{Health: model.HealthOK, DefaultBranch: "main", SuccessRate7d: number(99.96), P50DurationS: number(760), Sparkline: []model.SparkPoint{good, bad, good}, Reason: &model.HealthReason{Rule: model.HealthRulePassing, Runs: 3, Of: 3}}, "Healthy", "Healthy on main.", "99%", "passed in 7 days", "[{Passed 99% in 7 days} {Usual time 12m 40s}]", 3},
		"failing":      {model.RepoCard{Health: model.HealthFailing, DefaultBranch: "main", SuccessRate7d: number(0), Sparkline: []model.SparkPoint{bad}, Reason: &model.HealthReason{Rule: model.HealthRuleRed, Workflow: "ci", More: 1}}, "Failing", "Failing on main: ci and 1 more workflow.", "0%", "passed in 7 days", "[{Passed 0% in 7 days}]", 1},
		"one red":      {model.RepoCard{Health: model.HealthFailing, Sparkline: []model.SparkPoint{bad}, Reason: &model.HealthReason{Rule: model.HealthRuleRed, Workflow: "deploy"}}, "Failing", "Failing: deploy.", "", "", "[]", 1},
		"failed today": {model.RepoCard{Health: model.HealthWarn, DefaultBranch: "trunk", SuccessRate7d: number(81), Reason: &model.HealthReason{Rule: model.HealthRuleFailed24h, Runs: 2}}, "Needs attention", "Needs attention on trunk: 2 runs failed in 24 hours.", "81%", "passed in 7 days", "[{Passed 81% in 7 days}]", 0},
		"often red":    {model.RepoCard{Health: model.HealthWarn, DefaultBranch: "main", SuccessRate7d: number(70), Reason: &model.HealthReason{Rule: model.HealthRuleSuccess, Runs: 3, Of: 10}}, "Needs attention", "Needs attention on main: 3 of 10 runs failed in 7 days.", "70%", "passed in 7 days", "[{Passed 70% in 7 days}]", 0},
		"long ago":     {model.RepoCard{Health: model.HealthOK, DefaultBranch: "main", P50DurationS: number(9)}, "Healthy", "Healthy on main.", "9s", "is the usual time", "[{Usual time 9s}]", 0},
		"unknown":      {model.RepoCard{}, "Not enough data", "Not enough data.", "", "", "[]", 0},
	} {
		c.repo.Repo = "octo/shop"
		got := Repo(c.repo)
		if got.Title != "octo/shop" || got.drawn.state.word != c.word || got.Text != c.text || got.drawn.value != c.value || got.drawn.count != c.count || fmt.Sprint(got.Facts) != c.fact {
			t.Errorf("%s: %q | %s | %q | %q | %q | %v", name, got.Title, got.drawn.state.word, got.Text, got.drawn.value, got.drawn.count, got.Facts)
		}
		if len(got.drawn.columns) != c.columns || (c.columns == 0) != (len(got.drawn.rows) == 1) || got.drawn.repo != "octo" || got.drawn.title != "shop" {
			t.Errorf("%s: %+v", name, got.drawn)
		}
	}
}

func hardPulls() map[string]Card {
	good, bad := model.ConclusionSuccess, model.ConclusionFailure
	wide := pull(model.PRStateMerged)
	wide.Repo, wide.Title, wide.Branch, wide.Base, wide.Author = strings.Repeat("W", 60)+"/"+strings.Repeat("W", 60), strings.Repeat("W", 400), strings.Repeat("W", 90), strings.Repeat("jW", 90), strings.Repeat("W", 39)
	wideOpen := wide
	wideOpen.State = model.PRStateOpen
	low, nobody := pull(model.PRStateMerged), pull(model.PRStateOpen)
	low.Base, low.Author = "develop/jpqgy", ""
	nobody.Author, nobody.Title = "", "jpqgy"
	checks := []model.Check{over("lint", good, 0, 5), over("test", bad, 4, 60), over("e2e", good, 1e7, 80), check("deploy", model.StatusQueued, "", -1, 0)}
	half, whole := 81.5, 100.0
	line := []model.SparkPoint{{DurationS: 60, Conclusion: good}, {DurationS: 0, Conclusion: bad}, {DurationS: 1e9, Conclusion: good}}
	cards := map[string]Card{
		"pull wide": Pull(wide, checks), "pull wide, alone": Pull(wide, nil), "pull wide, open": Pull(wideOpen, nil), "pull low": Pull(low, nil), "pull by nobody": Pull(nobody, nil),
		"repo":      Repo(model.RepoCard{Repo: "octo/shop", Health: model.HealthOK, DefaultBranch: "main", SuccessRate7d: &whole, Sparkline: line}),
		"repo wide": Repo(model.RepoCard{Repo: strings.Repeat("W", 39) + "/" + strings.Repeat("jW-", 33), Health: model.HealthWarn, DefaultBranch: strings.Repeat("W", 90), SuccessRate7d: &half, Sparkline: line}),
		"repo new":  Repo(model.RepoCard{Repo: "octo/jpqgy"}),
	}
	for _, state := range []string{model.PRStateOpen, model.PRStateMerged, model.PRStateClosed} {
		cards["pull "+state] = Pull(pull(state), checks)
		cards["pull "+state+", alone"] = Pull(pull(state), nil)
	}
	for _, health := range []string{model.HealthOK, model.HealthWarn, model.HealthFailing, model.HealthUnknown} {
		cards["repo "+health] = Repo(model.RepoCard{Repo: "octo/a-rather-long-repository-name-that-goes-on", Health: health, DefaultBranch: "main", SuccessRate7d: &half, Sparkline: line})
	}
	return cards
}
