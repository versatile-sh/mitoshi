package queue

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func burst(n, bursts, gap, exec, runners int) []Entry {
	var out []Entry
	id := int64(1)
	for b := range bursts {
		free := make([]int, runners)
		for i := range free {
			free[i] = b * gap
		}
		for range n {
			first := 0
			for i := range free {
				if free[i] < free[first] {
					first = i
				}
			}
			start := free[first] + 5
			free[first] = start + exec
			out = append(out, Entry{Repo: "o/r", Job: job(id, []string{"ubuntu-latest"}, "", b*gap, at(start), at(start+exec))})
			id++
		}
	}
	return out
}

func TestTheReplayGivesTheWaitThatWasMeasured(t *testing.T) {
	t.Parallel()
	c := Capacity(burst(12, 5, 3600, 300, 4), Inventory{}, false)
	if len(c) != 1 || c[0].Label != "linux" || c[0].Jobs != 60 || c[0].AtLeast {
		t.Fatalf("capacity = %+v", c)
	}
	got := c[0]
	if got.Now == nil || *got.Now != 4 || got.NowSource != model.CapacitySeen || got.StartS != 5 || got.BusiestJobs != 12 {
		t.Errorf("capacity = %+v", got)
	}
	if got.MeasuredS != 615 || got.ReplayP95S == nil || *got.ReplayP95S != 615 {
		t.Errorf("measured %v, replayed %v", got.MeasuredS, got.ReplayP95S)
	}
	if len(got.Curve) != 12 || got.Curve[11].WaitP95S != 5 || got.Curve[5].WaitP95S != 310 {
		t.Errorf("curve = %+v", got.Curve)
	}
	for i := 1; i < len(got.Curve); i++ {
		if got.Curve[i].WaitP95S > got.Curve[i-1].WaitP95S {
			t.Errorf("one more runner made the wait longer: %+v", got.Curve[i-1:i+1])
		}
	}
}

func TestOneLateJobIsNoSignOfALimit(t *testing.T) {
	t.Parallel()
	late := Entry{Repo: "o/r", Job: job(99, []string{"ubuntu-latest"}, "", 100, at(290), at(500))}
	c := Capacity(append(burst(4, 10, 3600, 300, 4), late), Inventory{}, false)
	if len(c) != 1 || c[0].Jobs != 41 || c[0].MeasuredS != 5 || c[0].Now != nil || c[0].ReplayP95S != nil {
		t.Errorf("capacity = %+v", c)
	}
}

func TestSelfHostedRunnersAreCountedNotGuessed(t *testing.T) {
	t.Parallel()
	entries := burst(12, 2, 3600, 300, 4)
	for i := range entries {
		entries[i].Job.Labels = []string{"self-hosted", "gpu"}
	}
	inv := Inventory{Read: true, Runners: []model.RunnerInfo{{ID: 1, Online: true, Labels: []string{"self-hosted", "gpu"}}, {ID: 2, Online: true, Labels: []string{"self-hosted", "gpu"}}, {ID: 3, Labels: []string{"self-hosted", "gpu"}}}}
	if c := Capacity(entries, inv, true); c[0].Now == nil || *c[0].Now != 2 || c[0].NowSource != model.CapacityOnline || !c[0].AtLeast {
		t.Errorf("capacity = %+v", c[0])
	}
	if c := Capacity(entries, Inventory{}, false); c[0].Now != nil || c[0].ReplayP95S != nil {
		t.Errorf("runners that could not be listed are not known: %+v", c[0])
	}
}

func TestALabelWithFewJobsIsNotReplayed(t *testing.T) {
	t.Parallel()
	if c := Capacity(burst(MinReplay-1, 1, 0, 60, 2), Inventory{}, false); c == nil || len(c) != 0 {
		t.Errorf("capacity = %+v", c)
	}
	free := Capacity(burst(1, 20, 3600, 60, 1), Inventory{}, false)
	if len(free) != 1 || free[0].Now != nil || len(free[0].Curve) != 1 {
		t.Errorf("nobody waited, so no limit was seen: %+v", free)
	}
}

func TestTheHeatIsReadInTheTimeOfTheReader(t *testing.T) {
	t.Parallel()
	entries := []Entry{
		{Repo: "o/r", Job: job(1, nil, "", 0, at(30), at(90))},
		{Repo: "o/r", Job: job(1, nil, "", 0, at(30), at(90))},
		{Repo: "o/r", Job: job(2, nil, "", 60, at(160), at(190))},
		{Repo: "o/r", Job: job(3, nil, "", 0, nil, nil)},
	}
	h := Heat(entries, 0)
	if h.Jobs[1][10] != 2 || *h.P50S[1][10] != 30 || *h.P95S[1][10] != 100 || h.P50S[1][11] != nil || len(h.Jobs) != 7 || len(h.Jobs[0]) != 24 {
		t.Errorf("heat = %+v", h)
	}
	if h := Heat(entries, -11*time.Hour); h.Jobs[0][23] != 2 || h.OffsetMin != -660 {
		t.Errorf("shifted = %+v", h.Jobs)
	}
}
