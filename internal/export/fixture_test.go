package export_test

import (
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func at(s int) *time.Time {
	t := t0.Add(time.Duration(s) * time.Second)
	return &t
}

func fixtureView(id int64, attempt int, c model.Conclusion) model.RunView {
	done := t0.Add(130 * time.Second)
	build := model.Job{
		ID: 11, Name: "build", Status: model.StatusCompleted, Conclusion: c, RunnerName: "runner-1", RunnerGroup: "default", OS: "linux",
		Labels: []string{"self-hosted", "linux"}, CreatedAt: t0, StartedAt: at(10), CompletedAt: at(130),
		Steps: []model.Step{
			{Number: 1, Name: "Checkout", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: at(11), CompletedAt: at(15)},
			{Number: 2, Name: "Test", Status: model.StatusCompleted, Conclusion: c, StartedAt: at(15), CompletedAt: at(130)},
		},
	}
	lint := model.Job{
		ID: 12, Name: "lint", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, RunnerName: "runner-2", OS: "linux",
		CreatedAt: t0, StartedAt: at(4), CompletedAt: at(40),
	}
	fp := &model.Footprint{Samples: 30, CPUAvg: 71.5, CPUP95: 93, MemPeak: 2147483648, MemPeakPct: 52.25, IOWaitAvg: 1.5}
	return model.RunView{
		Run: model.Run{
			RunRef:   model.RunRef{Provider: "github", Repo: "acme/app", ID: id, Attempt: attempt},
			Workflow: "ci", Event: "push", Branch: "main", URL: "https://github.com/acme/app/actions/runs/4242",
			Status: model.StatusCompleted, Conclusion: c, CreatedAt: t0, StartedAt: at(4), UpdatedAt: done, CompletedAt: &done,
			Jobs: []model.Job{build, lint},
		},
		Jobs: []model.JobView{
			{Job: build, QueueS: 10, DurationS: 120, BilledMin: 2, Footprint: fp, StepViews: []model.StepView{
				{Step: build.Steps[0], DurationS: 4, Kind: "setup"},
				{Step: build.Steps[1], DurationS: 115, Kind: "test", Footprint: fp},
			}},
			{Job: lint, QueueS: 4, DurationS: 36, BilledMin: 1},
		},
		Analysis: model.Analysis{Findings: []model.Finding{
			{ID: "PAR001:ab", Detector: "PAR001", Severity: model.SeverityHigh, Title: "One of 4 jobs runs 2.1 times as long as the others", Happened: "It ran 6m 18s, the others 3m 00s on average.", Target: "build"},
		}},
		At: t0.Add(3 * time.Minute),
	}
}

func costOf(v float64) *float64 { return &v }
