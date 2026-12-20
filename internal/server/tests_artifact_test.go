package server

import (
	"context"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type jobArtifactSource struct {
	model.Source
	every *bool
}

func (j jobArtifactSource) RunTests(ctx context.Context, _ string, _ int64, _ []string) (model.RunTests, error) {
	*j.every = model.EveryJobTests(ctx)
	return model.RunTests{ByJob: map[int64][]model.TestCase{
		3: {
			{Suite: "ex/a", Name: "TestSlow", DurationS: 23, Status: model.TestPassed},
			{Suite: "ex/a", Name: "TestBroken", DurationS: 1, Status: model.TestFailed},
			{Suite: "ex/a", Name: "TestQuick", DurationS: 0.1, Status: model.TestPassed},
		},
		4: {{Suite: "ex/b", Name: "TestLive", DurationS: 2, Status: model.TestPassed}},
	}}, nil
}

func TestRunTestsFallsBackToTheJobsSamplerArtifact(t *testing.T) {
	t.Parallel()
	var every bool
	hub := newFakeHub()
	hub.view = model.RunView{
		Run: model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 5, Attempt: 1}, Status: model.StatusCompleted},
		Jobs: []model.JobView{
			{Job: model.Job{ID: 3, Name: "test (test-12)", Status: model.StatusCompleted}},
			{Job: model.Job{ID: 4, Name: "test (test-13)", Status: model.StatusCompleted}},
		},
	}
	hub.liveTests = []model.JobTests{{JobID: 4, Runner: "go test", Running: []model.LiveTest{}}}
	srv := New(Deps{Hub: hub, Store: &fakeStore{}, Source: jobArtifactSource{every: &every}, UI: testUI}, Options{Repos: []string{"o/r"}})
	out := getJSON[model.RunLiveTests](t, srv.Handler(), "/api/run/tests?repo=o/r&id=5&attempt=1")
	if !every || len(out.Jobs) != 2 {
		t.Fatalf("every=%v jobs=%+v", every, out.Jobs)
	}
	var job model.JobTests
	for _, j := range out.Jobs {
		if j.JobID == 4 && j.Runner != "go test" {
			t.Fatalf("live job replaced: %+v", j)
		}
		if j.JobID == 3 {
			job = j
		}
	}
	if job.Runner != "artifact" || job.Done != 3 || job.Failed != 1 || len(job.Finished) != 3 {
		t.Fatalf("job 3 = %+v", job)
	}
	if last := job.Finished[2]; last.Name != "TestSlow" || last.DurationS != 23 || last.Outcome != model.OutcomePass {
		t.Fatalf("slowest last = %+v", last)
	}
}
