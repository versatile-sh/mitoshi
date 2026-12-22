package e2estats

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func laneTexts(t model.E2ETimeline) (out []string) {
	for _, l := range t.Lanes {
		s := l.Spans[0]
		out = append(out, fmt.Sprintf("%s | %s | from %d | %s%s at %d for %d", l.ID, l.Label, l.FromAttempt, s.Test, s.Spec, s.OffsetMS, l.BusyMS))
	}
	return out
}

func TestAnAttemptOfARunHasItsOwnTimeInTheTimeline(t *testing.T) {
	t.Parallel()
	slot, later := 0, at.Add(48*time.Hour)
	worker := func(test string, shard, from int, start time.Time, ms int64) model.E2ETestDetail {
		return model.E2ETestDetail{Framework: "playwright", Test: model.E2ETest{ID: test}, Attempts: []model.E2EAttempt{
			{Shard: shard, Parallel: &slot, StartedAt: &start, DurationMS: &ms, Status: "passed", FromAttempt: from},
		}}
	}
	suite := model.E2ERunReport{Runs: []model.E2ERun{{Framework: "playwright"}}}
	details := []model.E2ETestDetail{
		worker("kept", 1, 1, at.Add(time.Second), 1000), worker("late", 3, 1, at.Add(3*time.Second), 2000), worker("again", 2, 0, later, 500), worker("second", 4, 2, at.Add(24*time.Hour), 700),
	}
	got := Timeline(suite, details)
	want := []string{
		"playwright-1--0-from-1 | Shard 1, worker slot 0 | from 1 | kept at 0 for 1000",
		"playwright-2--0 | Shard 2, worker slot 0 | from 0 | again at 0 for 500",
		"playwright-3--0-from-1 | Shard 3, worker slot 0 | from 1 | late at 2000 for 2000",
		"playwright-4--0-from-2 | Shard 4, worker slot 0 | from 2 | second at 0 for 700",
	}
	if texts := laneTexts(got); !slices.Equal(texts, want) {
		t.Errorf("lanes = %q", texts)
	}
	if got.StartedAt == nil || !got.StartedAt.Equal(later) || got.DurationMS != 500 {
		t.Errorf("this attempt started at %v and took %d ms", got.StartedAt, got.DurationMS)
	}
	earlier := []model.E2EEarlierAttempt{{FromAttempt: 1, StartedAt: at.Add(time.Second), DurationMS: 4000}, {FromAttempt: 2, StartedAt: at.Add(24 * time.Hour), DurationMS: 700}}
	if !slices.Equal(got.Earlier, earlier) {
		t.Errorf("earlier attempts = %+v", got.Earlier)
	}
	if kept := Timeline(suite, details[:2]); kept.StartedAt != nil || kept.DurationMS != 0 || kept.Unavailable || len(kept.Lanes) != 2 || len(kept.Earlier) != 1 {
		t.Errorf("an attempt that ran nothing = %+v", kept)
	}
	if first := Timeline(suite, details[2:3]); first.Earlier != nil {
		t.Errorf("an attempt that kept nothing = %+v", first.Earlier)
	}
}

func TestAMachineHasALaneForWhatItRanAndOneForWhatItKept(t *testing.T) {
	t.Parallel()
	again := at.Add(time.Hour)
	spec := func(path string, runs ...model.E2ESpecRun) model.E2ESpec {
		for i := range runs {
			runs[i].Machine, runs[i].DurationMS = fmt.Sprintf("cypress-%d", runs[i].Shard), 1000
		}
		return model.E2ESpec{Path: path, Runs: runs}
	}
	got := Timeline(model.E2ERunReport{Runs: []model.E2ERun{{Framework: "cypress", Specs: []model.E2ESpec{
		spec("a", model.E2ESpecRun{Shard: 1, StartedAt: at, FromAttempt: 1}), spec("b", model.E2ESpecRun{Shard: 1, StartedAt: again}),
		spec("c", model.E2ESpecRun{Shard: 1, StartedAt: at.Add(time.Second), FromAttempt: 1}, model.E2ESpecRun{Shard: 2, StartedAt: again.Add(time.Second)}),
	}}}}, nil)
	want := []string{
		"cypress-1-cypress-1-0 | Shard 1 | from 0 | b at 0 for 1000",
		"cypress-1-cypress-1-0-from-1 | Shard 1 | from 1 | a at 0 for 2000",
		"cypress-2-cypress-2-0 | Shard 2 | from 0 | c at 1000 for 1000",
	}
	if texts := laneTexts(got); !slices.Equal(texts, want) || got.DurationMS != 2000 || got.Unit != "spec" {
		t.Errorf("%d ms of %s, lanes = %q", got.DurationMS, got.Unit, texts)
	}
}

func TestFilesThatAllRunAtOnceTakeALimitedNumberOfLanes(t *testing.T) {
	t.Parallel()
	run := model.E2ERun{Framework: model.StackJava}
	for i := range 40_000 {
		run.Specs = append(run.Specs, model.E2ESpec{Path: fmt.Sprintf("shop.Part%dTest", i), Runs: []model.E2ESpecRun{{Machine: "junit", StartedAt: at, DurationMS: 1000}}})
	}
	began := time.Now()
	got := Timeline(model.E2ERunReport{Runs: []model.E2ERun{run}}, nil)
	if len(got.Lanes) != maxLanes || got.Truncated != 40_000-maxLanes || got.Unit != "spec" {
		t.Errorf("%d lanes, %d files left out, unit %s", len(got.Lanes), got.Truncated, got.Unit)
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Errorf("40,000 files at one moment took %s", took)
	}
}
