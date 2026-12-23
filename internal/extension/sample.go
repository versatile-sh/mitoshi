package extension

import (
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const sampleRepo = "acme/shop"

func sampleTime() time.Time { return time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC) }

func samplePayloads(on []string) []notify.Payload {
	var out []notify.Payload
	for _, kind := range on {
		kind, _, _ = strings.Cut(kind, ":")
		if !slices.ContainsFunc(out, func(p notify.Payload) bool { return p.Event == kind }) {
			out = append(out, samplePayload(kind))
		}
	}
	return append(out, samplePayload(notify.EventFollowed), samplePayload(notify.EventTest))
}

func samplePayload(kind string) notify.Payload {
	at := sampleTime()
	p := notify.Payload{
		Schema: notify.Schema, Event: kind, SentAt: at,
		Run: notify.RunInfo{
			Repo: sampleRepo, ID: 41877, Attempt: 1, Workflow: "CI", Branch: "main", Title: `Fix the "total" of the cart`, Conclusion: string(model.ConclusionFailure),
			URL: "https://github.com/" + sampleRepo + "/actions/runs/41877",
		},
		Findings: []notify.FindingInfo{},
	}
	switch kind {
	case notify.EventFailure, notify.EventFinding, notify.EventRegression:
		p.Findings = []notify.FindingInfo{
			{ID: "PAR001:3f2a9c11", Detector: "PAR001", Severity: model.SeverityHigh, Title: "One of 4 jobs runs 2.1 times as long as the others", Happened: "It ran 6m 18s, the others 3m 00s on average, and the run waits for the slowest one (shards of one matrix).", Place: "test (3)", Target: "test (3)"},
			{ID: "CAC001:77b0e2d4", Detector: "CAC001", Severity: model.SeverityMedium, Title: "A cache step takes 37s", Happened: "A cache that is never found, or is too big, costs more than it saves.", Place: "build › Install", Target: "build / Install"},
		}
	case notify.EventBrokenTest:
		p.BrokenTests = &notify.BrokenTests{Total: 1, Tests: []notify.TestInfo{{
			ID: "a1b2c3", Framework: "playwright", Spec: "cart.spec.ts", Title: "adds a product", Project: "chromium", FailingSince: &notify.TestRun{ID: 41877, Attempt: 1, SHA: "9f1c2ab", At: at},
		}}}
	case notify.EventFlakyRate:
		p.FlakyRate = &notify.FlakyRate{Percent: 12, Above: 5, FlakyRuns: 6, Runs: 50, Total: 1, Tests: []notify.TestInfo{{ID: "a1b2c3", Framework: "playwright", Spec: "cart.spec.ts", Title: "adds a product", FlakyRuns: 6}}}
	case notify.EventFollowed:
		p.Followed = &notify.FollowedRun{
			Number: 812, StartedAt: at.Add(-11 * time.Minute), EndedAt: at, DurationS: 660, JobsTotal: 3, JobsFailed: 1, FirstFailure: "test, step Run the tests",
			Page: "https://mitoshi.example.com/run/" + sampleRepo + "/41877/1",
		}
	case notify.EventTest:
		p.Run = notify.RunInfo{Repo: "mitoshi/test", ID: 1, Attempt: 1, Workflow: "Test message", Branch: "main", Title: "This is a test message from Mitoshi. No run failed.", Conclusion: string(model.ConclusionSuccess)}
	}
	return p
}

// Sample returns the run that a check gives to the detectors of an extension: one job is slow, one step waits and one test job fails.
func Sample() model.Input {
	at := sampleTime()
	when := func(s int) *time.Time {
		t := at.Add(time.Duration(s) * time.Second)
		return &t
	}
	job := func(id int64, name string, wait, took int, end model.Conclusion, steps ...model.Step) model.Job {
		return model.Job{
			ID: id, Name: name, Status: model.StatusCompleted, Conclusion: end, Labels: []string{"ubuntu-latest"}, CreatedAt: at, StartedAt: when(wait), CompletedAt: when(wait + took), Steps: steps,
			URL: "https://github.com/" + sampleRepo + "/actions/runs/41877/job/" + itoa(int(id)),
		}
	}
	step := func(n int, name string, from, to int, end model.Conclusion) model.Step {
		return model.Step{Number: n, Name: name, Status: model.StatusCompleted, Conclusion: end, StartedAt: when(from), CompletedAt: when(to)}
	}
	ok, bad := model.ConclusionSuccess, model.ConclusionFailure
	run := model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: sampleRepo, ID: 41877, Attempt: 1}, Number: 812, Workflow: "CI", WorkflowPath: ".github/workflows/ci.yml", Event: "push", Branch: "main",
		SHA: "9f1c2ab0d4e5f60718293a4b5c6d7e8f90a1b2c3", Title: `Fix the "total" of the cart`, Actor: "ana", URL: "https://github.com/" + sampleRepo + "/actions/runs/41877",
		Status: model.StatusCompleted, Conclusion: bad, CreatedAt: at, StartedAt: when(2), UpdatedAt: *when(700), CompletedAt: when(700), ObservedAt: *when(700),
		Jobs: []model.Job{
			job(1, "build", 5, 320, ok, step(1, "Check out", 5, 9, ok), step(2, "Install dependencies", 9, 150, ok), step(3, "Pull the images", 150, 290, ok), step(4, "Build", 290, 325, ok)),
			job(2, "test", 330, 360, bad, step(1, "Check out", 330, 334, ok), step(2, "Run the tests", 334, 688, bad), step(3, "Upload the report", 688, 690, ok)),
			job(3, "lint", 65, 25, ok, step(1, "Check out", 65, 69, ok), step(2, "Lint", 69, 90, ok)),
		},
	}
	return model.Input{Run: run, Now: *when(710)}
}
