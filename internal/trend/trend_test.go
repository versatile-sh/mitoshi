package trend

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func window(runs []Run, reach map[string]time.Time) Report {
	return Build(Input{Runs: runs, Since: t0.Add(7 * 24 * time.Hour), Until: t0.Add(14 * 24 * time.Hour), Reach: reach})
}

func TestTheReportComparesWithThePeriodBefore(t *testing.T) {
	t.Parallel()
	runs := runsOf("CI", 6*time.Hour, levels([2]float64{28, 300}, [2]float64{28, 360}))
	runs[30].Conclusion, runs[31].Conclusion, runs[32].Conclusion = model.ConclusionFailure, model.ConclusionTimedOut, model.ConclusionCancelled
	runs = append(runs, runsOf("Old", 6*time.Hour, levels([2]float64{8, 60}))...)
	rep := window(runs, nil)
	if len(rep.Workflows) != 1 || len(rep.Repositories) != 1 || rep.PartialBefore != nil {
		t.Fatalf("report = %+v", rep)
	}
	g := rep.Workflows[0]
	if g.Now.Runs != 28 || g.Now.Success != 25 || g.Now.Failure != 2 || g.Now.Cancelled != 1 || *g.Now.P50S != 360 || *g.Now.SuccessPct != 92.6 {
		t.Errorf("now = %+v", g.Now)
	}
	if g.Before == nil || g.Before.Runs != 28 || *g.DeltaS != 60 || *g.DeltaPct != 20 || *g.SuccessDeltaPt != -7.4 {
		t.Errorf("group = %+v before %+v", g, g.Before)
	}
	if len(rep.Changes) != 1 || rep.Changes[0].First.ID != 29 {
		t.Errorf("changes = %+v", rep.Changes)
	}
	runsIn, successes := 0, 0
	for _, b := range rep.Buckets {
		runsIn, successes = runsIn+b.Runs, successes+b.Success
		if b.Runs == 0 && (b.P50S != nil || b.P95S != nil || b.SuccessPct != nil) {
			t.Errorf("an empty bucket has figures: %+v", b)
		}
	}
	if runsIn != 28 || successes != 25 || rep.BucketS != 3*3600 || !rep.Buckets[0].At.Equal(rep.Since) {
		t.Errorf("buckets: %d runs, %d successes, %d s, first %v", runsIn, successes, rep.BucketS, rep.Buckets[0].At)
	}
}

func TestAPeriodThatWasNotReadWholeIsNotCompared(t *testing.T) {
	t.Parallel()
	runs := runsOf("CI", 6*time.Hour, levels([2]float64{56, 300}))
	reach := map[string]time.Time{"o/r": t0.Add(3 * 24 * time.Hour)}
	rep := window(runs, reach)
	if rep.Workflows[0].Before != nil || rep.Workflows[0].DeltaS != nil || rep.Totals.Before != nil || rep.PartialBefore != nil {
		t.Errorf("report = %+v", rep)
	}
	reach["o/r"] = t0.Add(9 * 24 * time.Hour)
	if rep := window(runs, reach); rep.PartialBefore == nil || !rep.PartialBefore.Equal(reach["o/r"]) {
		t.Errorf("partial = %v", rep.PartialBefore)
	}
	reach["o/r"] = t0.Add(-time.Hour)
	if rep := window(runs, reach); rep.Workflows[0].Before == nil {
		t.Error("the period before was read whole")
	}
}

func TestFewRunsHaveFiguresButNoComparison(t *testing.T) {
	t.Parallel()
	runs := append(runsOf("CI", time.Hour, levels([2]float64{4, 300})), runsOf("CI", 6*time.Hour, levels([2]float64{40, 300}))[28:]...)
	g := window(runs, nil).Workflows[0]
	if g.Now.P50S == nil || g.Before == nil || g.DeltaS != nil || g.SuccessDeltaPt != nil {
		t.Errorf("group = %+v", g)
	}
	empty := window(nil, nil)
	if empty.Workflows == nil || empty.Repositories == nil || empty.Changes == nil || empty.Totals.Now.P50S != nil || len(empty.Buckets) == 0 {
		t.Errorf("empty = %+v", empty)
	}
}

func TestBucketsStayReadable(t *testing.T) {
	t.Parallel()
	for span, want := range map[time.Duration]time.Duration{
		time.Hour: 15 * time.Minute, 24 * time.Hour: 30 * time.Minute, 7 * 24 * time.Hour: 3 * time.Hour, 30 * 24 * time.Hour: 12 * time.Hour,
		90 * 24 * time.Hour: 48 * time.Hour, 366 * 24 * time.Hour: 7 * 24 * time.Hour,
	} {
		if got := bucketSize(span); got != want {
			t.Errorf("%v = %v, want %v", span, got, want)
		}
	}
}
