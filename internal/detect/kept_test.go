package detect_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func later(at *time.Time, by time.Duration) *time.Time {
	if at == nil {
		return nil
	}
	moved := at.Add(by)
	return &moved
}

func startedAgain(first model.Run, again func(model.Job) bool) model.Run {
	const by = 3 * time.Hour
	second := first
	second.Attempt, second.StartedAt, second.CompletedAt, second.Jobs = 2, later(&first.CreatedAt, by), later(first.CompletedAt, by), nil
	second.UpdatedAt, second.ObservedAt = first.UpdatedAt.Add(by), first.ObservedAt.Add(by)
	for _, j := range first.Jobs {
		j.ID, j.CreatedAt = j.ID+1, j.CreatedAt.Add(by)
		if again(j) {
			j.StartedAt, j.CompletedAt = later(j.StartedAt, by), later(j.CompletedAt, by)
			steps := slices.Clone(j.Steps)
			for i, s := range steps {
				steps[i].StartedAt, steps[i].CompletedAt = later(s.StartedAt, by), later(s.CompletedAt, by)
			}
			j.Steps = steps
		}
		second.Jobs = append(second.Jobs, j)
	}
	second.MarkJobs()
	return second
}

func recordedAgain(t *testing.T) model.Run {
	t.Helper()
	run, err := github.NewSource(github.NewClient("t", githubtest.Again(t).URL)).GetRun(t.Context(), githubtest.AgainRepo, githubtest.AgainID, 2)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func told(t *testing.T, run model.Run, history []model.Run) string {
	t.Helper()
	a := detect.Analyze(model.Input{Run: run, Now: run.ObservedAt, History: history}, detect.All())
	said, err := json.MarshalIndent(map[string]any{"findings": a.Findings, "totals": a.Totals}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(said)
}

func TestAKeptJobAddsNothingToAnyInsightAndToNoTotal(t *testing.T) {
	t.Parallel()
	first := loadRun(t)
	history := []model.Run{first, first, first, first}
	for i := range history {
		history[i].ID, history[i].CreatedAt = int64(i+1), first.CreatedAt.Add(-time.Duration(i+1)*time.Hour)
	}
	for name, run := range map[string]model.Run{
		"the recorded run of which two jobs ran again": recordedAgain(t),
		"every job of a large run but the shards":      startedAgain(first, func(j model.Job) bool { return !strings.Contains(j.Name, "shard") }),
		"only the shards of a large run":               startedAgain(first, func(j model.Job) bool { return strings.Contains(j.Name, "shard") }),
		"only the slowest job of a large run":          startedAgain(first, func(j model.Job) bool { return j.Name == "portability (windows-latest, windows, 4, 0)" }),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			alone := run
			alone.Jobs = run.Ran()
			if len(alone.Jobs) == 0 || len(alone.Jobs) == len(run.Jobs) {
				t.Fatalf("%d of %d jobs ran again: the case shows nothing", len(alone.Jobs), len(run.Jobs))
			}
			if got, want := told(t, run, history), told(t, alone, history); got != want {
				t.Errorf("with the kept jobs:\n%s\nwithout them:\n%s", got, want)
			}
		})
	}
}

func TestAPartialAttemptIsNoSampleOfHowLongARunTakes(t *testing.T) {
	t.Parallel()
	first := loadRun(t)
	partial := startedAgain(first, func(j model.Job) bool { return j.Name == "changes" })
	partial.ID, partial.CreatedAt = first.ID-1, first.CreatedAt.Add(-time.Hour)
	h := detect.HistoryDurations(model.Input{Run: first, History: []model.Run{partial}})
	if len(h.Runs) != 0 {
		t.Errorf("a run of which one job ran again counts as a run of %v s", h.Runs)
	}
	for _, j := range first.Jobs {
		took := model.Span(j.StartedAt, j.CompletedAt, time.Time{})
		if got := h.Jobs[j.Name]; j.Conclusion == model.ConclusionSuccess && took > 0 && !slices.Equal(got, []float64{took}) {
			t.Errorf("%s: history %v, want the %v s it took", j.Name, got, took)
		}
	}
}
