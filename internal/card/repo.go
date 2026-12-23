package card

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func stateOfHealth(health string) state {
	switch health {
	case model.HealthOK:
		return healthy
	case model.HealthWarn:
		return shaky
	case model.HealthFailing:
		return failing
	}
	return unknown
}

func reasonOf(r *model.HealthReason) string {
	if r == nil {
		return ""
	}
	switch r.Rule {
	case model.HealthRuleRed:
		if r.More > 0 {
			return fmt.Sprintf(": %s and %s", model.WorkflowOf(r.Workflow), plural(r.More, "more workflow"))
		}
		return ": " + model.WorkflowOf(r.Workflow)
	case model.HealthRuleFailed24h:
		return ": " + plural(r.Runs, "run") + " failed in 24 hours"
	case model.HealthRuleSuccess:
		return fmt.Sprintf(": %d of %s failed in 7 days", r.Runs, plural(r.Of, "run"))
	}
	return ""
}

// Repo is the card of a repository: its health on the default branch, and the times of the newest runs there.
func Repo(r model.RepoCard) Card {
	owner, name, _ := strings.Cut(r.Repo, "/")
	s := stateOfHealth(r.Health)
	shown := poster{repo: clean(owner), branch: clean(r.DefaultBranch), title: cmp.Or(clean(name), clean(r.Repo)), state: s, headline: 112}
	c := Card{Title: short(r.Repo, longest), Color: webColor(s.ink), Text: s.word}
	if r.DefaultBranch != "" {
		c.Text += " on " + r.DefaultBranch
	}
	c.Text = short(c.Text+reasonOf(r.Reason), 2*longest) + "."
	share, usual := "", ""
	if r.SuccessRate7d != nil {
		share = fmt.Sprintf("%d%%", int(math.Floor(within(*r.SuccessRate7d, 0, 100))))
	}
	if r.P50DurationS != nil {
		usual = clock(*r.P50DurationS)
	}
	facts := []Fact{{"Usual time", usual}}
	switch {
	case share != "":
		shown.value, shown.count = share, "passed in 7 days"
		facts = append([]Fact{{"Passed", share + " in 7 days"}}, facts...)
	case usual != "":
		shown.value, shown.count = usual, "is the usual time"
	}
	about := ""
	for _, one := range r.Sparkline {
		shown.columns = append(shown.columns, column{seconds: within(one.DurationS, 0, eternity), ink: stateAtEnd(one.Conclusion).ink})
	}
	switch n := len(shown.columns); n {
	case 0:
		shown.total = 1
		shown.rows = s.wholeRun(shown.total)
	case 1:
		about = "The time of the last run. "
	default:
		about = fmt.Sprintf("The times of the last %d runs. ", n)
	}
	c.drawn = shown
	c.tell(about, facts...)
	return c
}
