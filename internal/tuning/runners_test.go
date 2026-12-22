package tuning

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func samples(n, cores int, cpu func(i int) float64, usedGB, totalGB int) []model.Sample {
	out := make([]model.Sample, n)
	for i := range out {
		out[i] = model.Sample{
			Seq: int64(i), T: at(i), Cores: cores, CPUPct: cpu(i), CPUIOWait: -1, PSICPU: -1, PSIMemory: -1, PSIIO: -1,
			MemTotal: uint64(totalGB) * gib, MemUsed: uint64(usedGB) * gib,
		}
	}
	return out
}

func usageOf(machines ...[]model.Sample) *Usage {
	var seen []Reading
	for _, m := range machines {
		if r, ok := Read(m); ok {
			seen = append(seen, r)
		}
	}
	return UsageOf(seen, 1)
}

func busy(cores int, pct float64, n int) []model.Sample {
	return samples(n, cores, func(int) float64 { return pct }, 2, 4*cores)
}

func TestAnIdleRunnerMovesToTheCheapestThatKeepsItsTime(t *testing.T) {
	t.Parallel()
	u := usageOf(busy(8, 20, 60))
	got := Judge(u, "linux-8-cores", 600, cost.DefaultPrices())
	if got.Verdict != VerdictSmaller || got.Class != "linux" {
		t.Fatalf("sizing = %+v", got)
	}
	if got.CostMicros != 220000 || got.AfterCost != 60000 || got.AfterS != 600 || got.BestCase {
		t.Errorf("sizing = %+v", got)
	}
}

func TestPeaksOfWorkStretchASmallerRunner(t *testing.T) {
	t.Parallel()
	bursts := samples(100, 8, func(i int) float64 {
		if i < 30 {
			return 100
		}
		return 10
	}, 4, 32)
	u := usageOf(bursts)
	near(t, "stretch on 4 cores", u.Stretch(4), 0.7+0.3*2, 1e-9)
	near(t, "stretch on 2 cores", u.Stretch(2), 0.7+0.3*4, 1e-9)
	near(t, "best case on 16 cores", u.Stretch(16), 0.7+0.3/2, 1e-9)
	if got := Judge(u, "linux-8-cores", 600, cost.DefaultPrices()); got.Verdict != VerdictRight || got.AfterCost != got.CostMicros {
		t.Errorf("sizing = %+v", got)
	}
}

func TestMemoryDecidesBeforeTheProcessor(t *testing.T) {
	t.Parallel()
	u := usageOf(samples(60, 4, func(int) float64 { return 10 }, 15, 16))
	got := Judge(u, "linux-4-cores", 300, cost.DefaultPrices())
	if got.Verdict != VerdictMemory || got.Class != "linux-8-cores" || got.NeedMemGB != 19 {
		t.Errorf("sizing = %+v", got)
	}
	roomy := usageOf(samples(60, 8, func(int) float64 { return 10 }, 14, 32))
	if got := Judge(roomy, "linux-8-cores", 300, cost.DefaultPrices()); got.Verdict != VerdictRight {
		t.Errorf("14 GB in use must not move to 16 GB: %+v", got)
	}
}

func TestAFullProcessorGainsAtBestWhatItsCoresAdd(t *testing.T) {
	t.Parallel()
	got := Judge(usageOf(busy(2, 98, 60)), "linux", 600, cost.DefaultPrices())
	if got.Verdict != VerdictLarger || got.Class != "linux-4-cores" || got.AfterS != 300 || !got.BestCase {
		t.Errorf("sizing = %+v", got)
	}
}

func TestWithoutEnoughSamplesNothingIsClaimed(t *testing.T) {
	t.Parallel()
	for name, u := range map[string]*Usage{"none": UsageOf(nil, 0), "few": usageOf(busy(8, 5, MinSamples-1))} {
		got := Judge(u, "linux-8-cores", 600, cost.DefaultPrices())
		if got.Verdict != VerdictNoSamples || got.Class != "" || got.NeedCores != 0 || got.AfterCost != got.CostMicros {
			t.Errorf("%s: %+v", name, got)
		}
	}
	missing := samples(20, 4, func(int) float64 { return -1 }, 1, 16)
	if u := usageOf(missing); u != nil {
		t.Errorf("readings without a CPU figure count as none: %+v", u)
	}
}

func TestSelfHostedRunnersGetASizeAndNoClass(t *testing.T) {
	t.Parallel()
	got := Judge(usageOf(busy(16, 10, 60)), "self-hosted", 600, cost.DefaultPrices())
	if got.Verdict != VerdictSmaller || got.Class != "" || got.NeedCores != 2 {
		t.Errorf("sizing = %+v", got)
	}
	if got := Judge(usageOf(busy(3, 10, 60)), "macos", 600, cost.DefaultPrices()); got.Class != "" {
		t.Errorf("a macOS job has no other size to move to: %+v", got)
	}
}

func TestManySamplesAreThinnedWithoutLosingThePeakOfMemory(t *testing.T) {
	t.Parallel()
	long := samples(5000, 8, func(i int) float64 {
		if i >= 4000 {
			return 100
		}
		return 0
	}, 3, 32)
	long[4321].MemUsed = 20 * gib
	r, ok := Read(long)
	if !ok || len(r.cpu) != maxPoints || r.Samples != 5000 || r.MemPeak != 20*gib {
		t.Fatalf("reading = %d points of %d samples, peak %d", len(r.cpu), r.Samples, r.MemPeak)
	}
	u := usageOf(long, busy(8, 0, 5000))
	near(t, "average", u.CPUAvgPct, 10, 0.1)
	near(t, "time with a full processor", u.CPUHotPct, 10, 0.1)
	near(t, "stretch on 4 cores", u.Stretch(4), 1.1, 0.01)
}

func TestShortMachinesWeighLessThanLongOnes(t *testing.T) {
	t.Parallel()
	u := usageOf(busy(4, 100, 20), busy(4, 0, 1980))
	near(t, "average", u.CPUAvgPct, 1, 0.05)
}
