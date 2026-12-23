package server

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/trend"
)

type took struct {
	conclusion model.Conclusion
	seconds    float64
	attempt    int
}

func usualTimes(runs []took) (card, job, trends *float64) {
	now := statsBase.Add(24 * time.Hour)
	var summaries []model.RunSummary
	var views []model.RunView
	var over []trend.Run
	for i, r := range runs {
		id, at := int64(i+1), now.Add(-time.Duration(i+1)*time.Minute)
		summaries = append(summaries, model.RunSummary{
			RunRef: model.RunRef{ID: id, Attempt: r.attempt}, Status: model.StatusCompleted, Conclusion: r.conclusion, Branch: "main", CreatedAt: at, DurationS: r.seconds,
		})
		views = append(views, statsView(id, statsJob(id, "unit", "ubuntu-latest", r.conclusion, 1, r.seconds, 1)))
		over = append(over, trend.Run{RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: r.attempt}, Workflow: "ci", At: at, DurationS: r.seconds, Conclusion: r.conclusion})
	}
	report := api.BuildStats(views, cost.New(nil))
	return api.BuildCard("o/r", "github", memo.RepoMeta{DefaultBranch: "main"}, summaries, now).P50DurationS,
		&report.Jobs[0].P50S,
		trend.Build(trend.Input{Runs: over, Since: now.Add(-time.Hour), Until: now}).Totals.Now.P50S
}

func TestARunThatWasStartedAgainTellsNoUsualTimeOnAnyPage(t *testing.T) {
	t.Parallel()
	card, _, trends := usualTimes([]took{
		{model.ConclusionSuccess, 20, 2}, {model.ConclusionSuccess, 600, 1}, {model.ConclusionFailure, 30, 3}, {model.ConclusionFailure, 580, 1}, {model.ConclusionSuccess, 620, 1},
	})
	if !ptrEq(card, 600) || !ptrEq(trends, 600) {
		t.Errorf("the card of a repository has %v and the trends have %v, want 600 on both", card, trends)
	}
	if card, _, trends := usualTimes([]took{{model.ConclusionSuccess, 20, 2}}); card != nil || trends != nil {
		t.Errorf("one later attempt gives %v and %v, want no usual time", card, trends)
	}
}

func TestEveryUsualTimeIsThatOfWhatPassedOrFailed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		runs []took
		want float64
	}{
		"cancelled runs do not count": {[]took{
			{model.ConclusionSuccess, 600, 1}, {model.ConclusionCancelled, 1, 1}, {model.ConclusionFailure, 60, 1}, {model.ConclusionCancelled, 2, 1},
			{model.ConclusionTimedOut, 90, 1}, {model.ConclusionCancelled, 3, 1}, {model.ConclusionSuccess, 610, 1}, {model.ConclusionFailure, 70, 1},
		}, 90},
		"two in the middle give the lower one": {[]took{{model.ConclusionSuccess, 600, 1}, {model.ConclusionFailure, 60, 1}}, 60},
	} {
		card, job, trends := usualTimes(c.runs)
		for place, got := range map[string]*float64{"the card of a repository": card, "a job": job, "the trends": trends} {
			if !ptrEq(got, c.want) {
				t.Errorf("%s: %s has %v, want %v", name, place, got, c.want)
			}
		}
	}
}
