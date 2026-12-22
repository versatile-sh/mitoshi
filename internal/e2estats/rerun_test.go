package e2estats

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestAnAttemptThatKeptResultsHasTheSizeOfTheWholeSuite(t *testing.T) {
	t.Parallel()
	again := sized(1, 0, 4, 10, false)
	again.RunAttempt, again.Carried = 2, 96
	if d := Fleet([]model.E2ERunSummary{again}, Daily).Trend[0]; d.Tests == nil || *d.Tests != 100 || *d.Specs != 10 {
		t.Errorf("size = %+v", d)
	}
}

func TestARunThatIsNotTheWholeSuiteHasNoForecast(t *testing.T) {
	t.Parallel()
	whole := func() *rig {
		return newRig(2).job("browser (1/2)", 0, 100).job("browser (2/2)", 0, 100).try(1, 0, "a", "a1", 10, 80).try(2, 0, "b", "b1", 10, 80)
	}
	whole().forecast(t)
	kept, stopped := whole(), whole()
	kept.run.Carried = []model.E2ECarried{{FromAttempt: 1, Shards: []int{1}, Tests: 1}}
	stopped.run.Specs = []model.E2ESpec{{Path: "c", NotRunReason: "deadline"}}
	for name, x := range map[string]struct {
		rig  *rig
		want string
	}{"kept results": {kept, model.E2EMachinesRerun}, "files never started": {stopped, model.E2EMachinesPartial}} {
		if got := x.rig.machines(); got.Forecast != nil || got.Reason != x.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
