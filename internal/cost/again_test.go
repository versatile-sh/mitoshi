package cost_test

import (
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const minuteMicros = 6000

func TestARunCostsEachJobAsOftenAsItRan(t *testing.T) {
	t.Parallel()
	src := github.NewSource(github.NewClient("t", githubtest.Again(t).URL))
	alone, err := src.GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, 2)
	if err != nil {
		t.Fatal(err)
	}
	whole := alone
	whole.Earlier = model.AttemptsBefore(t.Context(), src, alone.RunRef)
	p := cost.DefaultPrices()
	for name, c := range map[string]struct {
		run     model.Run
		minutes int64
		shards  int
	}{
		"both attempts are known":        {whole, 30, 3},
		"only the second attempt is":     {alone, 28, 2},
		"the first attempt, on its own":  {whole.Earlier[0], 28, 2},
		"the second attempt, on its own": {model.Run{RunRef: model.RunRef{Repo: alone.Repo}, Workflow: alone.Workflow, Jobs: alone.Ran()}, 2, 1},
	} {
		billed, spent := int64(0), int64(0)
		got := p.OfRun(c.run)
		for class := range got.Minutes {
			billed, spent = billed+got.Minutes[class], spent+got.Classes[class]
		}
		if billed != c.minutes || spent != c.minutes*minuteMicros {
			t.Errorf("%s: %d minutes for %d, want %d", name, billed, spent, c.minutes)
		}
		at := slices.IndexFunc(p.TopJobs([]model.Run{c.run}, nil), func(j cost.JobShare) bool {
			return j.Job == "rerun-shard" && j.Jobs == c.shards && j.Micros == int64(c.shards)*minuteMicros
		})
		if at < 0 {
			t.Errorf("%s: rerun-shard is not in the list with %d jobs", name, c.shards)
		}
	}
	for name, run := range map[string]model.Run{"both attempts are known": whole, "only the second attempt is": alone} {
		lost := p.LostIn([]model.Run{run}, nil)
		if lost.Reruns.Jobs != 2 || lost.Reruns.Runs != 1 || lost.Reruns.Micros != 2*minuteMicros {
			t.Errorf("%s: jobs that ran again = %+v, want 2 jobs of 1 run for 2 minutes", name, lost.Reruns)
		}
	}
	if lost := p.LostIn(whole.Earlier, nil); lost.Reruns.Jobs != 0 {
		t.Errorf("a first attempt runs no job again: %+v", lost.Reruns)
	}
}

func TestAJobThatRunsForTheFirstTimeInALaterAttemptDidNotRunAgain(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 22, 2, 0, 0, 0, time.UTC)
	end := start.Add(time.Minute)
	job := func(id int64, name string, conclusion model.Conclusion) model.Job {
		return model.Job{ID: id, Name: name, Status: model.StatusCompleted, Conclusion: conclusion, Labels: []string{"ubuntu-latest"}, StartedAt: &start, CompletedAt: &end}
	}
	first := model.Run{RunRef: model.RunRef{Attempt: 1}, Conclusion: model.ConclusionFailure, Jobs: []model.Job{
		job(1, "test", model.ConclusionFailure), {ID: 2, Name: "deploy", Status: model.StatusCompleted, Conclusion: model.ConclusionSkipped},
	}}
	second := model.Run{RunRef: model.RunRef{Attempt: 2}, Conclusion: model.ConclusionSuccess, Jobs: []model.Job{
		job(11, "test", model.ConclusionSuccess), job(12, "deploy", model.ConclusionSuccess),
	}, Earlier: []model.Run{first}}
	if again := cost.Again(second); len(again) != 1 || !again[11] {
		t.Errorf("ran again: %v, want only the tests", again)
	}
}
