package trend

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

type noise struct {
	rng    *rand.Rand
	spread float64
	link   float64
	spikes float64
	last   float64
}

func (n *noise) next(level float64) float64 {
	n.last = n.link*n.last + math.Sqrt(1-n.link*n.link)*n.rng.NormFloat64()
	d := level * math.Exp(n.spread*n.last)
	if n.rng.Float64() < n.spikes {
		d *= 1.5 + 2*n.rng.Float64()
	}
	return math.Round(d)
}

func runsOf(workflow string, every time.Duration, seconds []float64) []Run {
	out := make([]Run, len(seconds))
	for i, s := range seconds {
		out[i] = Run{
			RunRef:   model.RunRef{Provider: "github", Repo: "o/r", ID: int64(i + 1), Attempt: 1},
			Workflow: workflow, Event: "push", Ref: model.RefDefault, Number: i + 1, SHA: "abc1234", At: t0.Add(time.Duration(i) * every),
			DurationS: s, Conclusion: model.ConclusionSuccess,
		}
	}
	return out
}

func levels(parts ...[2]float64) []float64 {
	var out []float64
	for _, p := range parts {
		for range int(p[0]) {
			out = append(out, p[1])
		}
	}
	return out
}

func drawn(n *noise, level []float64) []float64 {
	out := make([]float64, len(level))
	for i, l := range level {
		out[i] = n.next(l)
	}
	return out
}

func TestNoiseIsNotAChange(t *testing.T) {
	t.Parallel()
	const trials = 2000
	for name, n := range map[string]noise{
		"quiet":                  {spread: 0.08},
		"loud":                   {spread: 0.3},
		"loud with slow spikes":  {spread: 0.25, spikes: 0.1},
		"runs that resemble":     {spread: 0.2, link: 0.4},
		"steady with rare spike": {spread: 0.02, spikes: 0.05},
	} {
		n.rng = rand.New(rand.NewPCG(7, 11))
		wrong := 0
		for i := range trials {
			length := 12 + 9*(i%12)
			if len(Changes(runsOf("CI", 6*time.Hour, drawn(&n, levels([2]float64{float64(length), 300}))), model.Config{})) > 0 {
				wrong++
			}
		}
		if limit := trials / 100; wrong > limit {
			t.Errorf("%s: %d of %d steady workflows were said to have changed, at most %d may", name, wrong, trials, limit)
		}
	}
}

func TestAFleetOfSteadyWorkflowsStaysQuiet(t *testing.T) {
	t.Parallel()
	n := noise{rng: rand.New(rand.NewPCG(3, 5)), spread: 0.2, spikes: 0.05}
	wrong := 0
	for range 100 {
		var fleet []Run
		for _, w := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t"} {
			fleet = append(fleet, runsOf(w, 6*time.Hour, drawn(&n, levels([2]float64{60, 300})))...)
		}
		if len(Changes(fleet, model.Config{})) > 0 {
			wrong++
		}
	}
	if wrong > 1 {
		t.Errorf("%d of 100 steady fleets named a change", wrong)
	}
}

func TestAStepIsFoundSoonAfterItAmongOtherWorkflows(t *testing.T) {
	t.Parallel()
	n := noise{rng: rand.New(rand.NewPCG(17, 19)), spread: 0.04}
	hits := 0
	for range 100 {
		fleet := runsOf("slower", 6*time.Hour, drawn(&n, levels([2]float64{60, 300}, [2]float64{6, 390})))
		for w := range 19 {
			fleet = append(fleet, runsOf(string(rune('a'+w)), 6*time.Hour, drawn(&n, levels([2]float64{40, 300})))...)
		}
		if got := Changes(fleet, model.Config{}); len(got) == 1 && got[0].Workflow == "slower" {
			hits++
		}
	}
	if hits < 85 {
		t.Errorf("a step six runs old was found in %d of 100 fleets, want at least 85", hits)
	}
}

func TestAStepStaysFoundAsMoreRunsFollowIt(t *testing.T) {
	t.Parallel()
	for _, since := range []int{8, 11, 12, 20, 50} {
		n := noise{rng: rand.New(rand.NewPCG(17, 19)), spread: 0.04}
		hits := 0
		for range 100 {
			fleet := runsOf("slower", 6*time.Hour, drawn(&n, levels([2]float64{60, 300}, [2]float64{float64(since), 390})))
			for w := range 19 {
				fleet = append(fleet, runsOf(string(rune('a'+w)), 6*time.Hour, drawn(&n, levels([2]float64{40, 300})))...)
			}
			if got := Changes(fleet, model.Config{}); len(got) == 1 && got[0].Workflow == "slower" {
				hits++
			}
		}
		if hits < 97 {
			t.Errorf("a step %d runs old was found in %d of 100 fleets, want at least 97", since, hits)
		}
	}
}

func TestARealStepIsFoundWhereItHappened(t *testing.T) {
	t.Parallel()
	const trials = 300
	for name, c := range map[string]struct {
		noise noise
		level []float64
		at    int
		least int
	}{
		"slower by 25%":      {noise{spread: 0.06}, levels([2]float64{30, 300}, [2]float64{12, 375}), 30, 285},
		"faster by 30%":      {noise{spread: 0.08}, levels([2]float64{40, 600}, [2]float64{15, 420}), 40, 285},
		"twice as slow":      {noise{spread: 0.15, spikes: 0.05}, levels([2]float64{20, 200}, [2]float64{8, 400}), 20, 240},
		"runs that resemble": {noise{spread: 0.08, link: 0.3}, levels([2]float64{40, 300}, [2]float64{20, 420}), 40, 285},
	} {
		c.noise.rng = rand.New(rand.NewPCG(17, 19))
		hits := 0
		for range trials {
			got := Changes(runsOf("CI", 6*time.Hour, drawn(&c.noise, c.level)), model.Config{})
			if len(got) == 1 && math.Abs(float64(got[0].First.ID-1-int64(c.at))) <= 2 && got[0].Standing {
				hits++
			}
		}
		if hits < c.least {
			t.Errorf("%s: found in %d of %d, want at least %d", name, hits, trials, c.least)
		}
	}
}

func TestAStepSaysWhatChanged(t *testing.T) {
	t.Parallel()
	runs := runsOf("CI", 6*time.Hour, []float64{
		300, 301, 299, 302, 300, 298, 300, 303, 299, 300, 301, 300, 354, 353, 355, 354, 356, 352, 354, 355,
	})
	got := Changes(runs, model.Config{})
	if len(got) != 1 {
		t.Fatalf("changes = %+v", got)
	}
	c := got[0]
	if c.First.ID != 13 || c.BeforeS != 300 || c.AfterS != 354 || c.DeltaS != 54 || c.DeltaPct != 18 || c.RunsBefore != 12 || c.RunsAfter != 8 {
		t.Errorf("change = %+v", c)
	}
	if !c.At.Equal(runs[12].At) || c.SHA != "abc1234" || c.Number != 13 || !c.Standing || c.P >= Alpha {
		t.Errorf("change = %+v", c)
	}
}

func TestATimeThatCameAndWentIsTwoChanges(t *testing.T) {
	t.Parallel()
	n := noise{rng: rand.New(rand.NewPCG(1, 2)), spread: 0.04}
	got := Changes(runsOf("CI", 6*time.Hour, drawn(&n, levels([2]float64{25, 300}, [2]float64{12, 450}, [2]float64{25, 300}))), model.Config{})
	if len(got) != 2 || !got[0].Standing || got[1].Standing || got[0].DeltaS > 0 || got[1].DeltaS < 0 {
		t.Errorf("changes = %+v", got)
	}
	if blip := Changes(runsOf("CI", time.Hour, drawn(&n, levels([2]float64{25, 300}, [2]float64{8, 450}, [2]float64{25, 300}))), model.Config{}); len(blip) != 0 {
		t.Errorf("a few hours are not a change: %+v", blip)
	}
}

func TestSmallOrShortStepsAreNotNamed(t *testing.T) {
	t.Parallel()
	for name, seconds := range map[string][]float64{
		"under 15%":       levels([2]float64{20, 300}, [2]float64{20, 330}),
		"under 20 s":      levels([2]float64{20, 40}, [2]float64{20, 55}),
		"four runs":       levels([2]float64{30, 300}, [2]float64{4, 900}),
		"too few in all":  levels([2]float64{4, 300}, [2]float64{5, 900}),
		"always the same": levels([2]float64{40, 300}),
	} {
		if got := Changes(runsOf("CI", 6*time.Hour, seconds), model.Config{}); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	bigger := model.Config{RegressionPct: 60, RegressionMinS: 20}
	step := runsOf("CI", 6*time.Hour, levels([2]float64{20, 300}, [2]float64{20, 420}))
	if got := Changes(step, bigger); len(got) != 0 {
		t.Errorf("the threshold of the configuration was not used: %+v", got)
	}
}

func TestOnlyFirstAttemptsThatSucceededAreCompared(t *testing.T) {
	t.Parallel()
	runs := runsOf("CI", 6*time.Hour, levels([2]float64{20, 300}, [2]float64{20, 60}))
	for i := 20; i < 40; i++ {
		if i%2 == 0 {
			runs[i].Conclusion = model.ConclusionFailure
		} else {
			runs[i].Attempt = 2
		}
	}
	if got := Changes(runs, model.Config{}); len(got) != 0 {
		t.Errorf("changes = %+v", got)
	}
	if got := Changes(runsOf(model.Dependabot, 6*time.Hour, levels([2]float64{20, 300}, [2]float64{20, 600})), model.Config{}); len(got) != 0 {
		t.Errorf("an update of something else is not a slower one: %+v", got)
	}
	mixed := runsOf("CI", 6*time.Hour, levels([2]float64{20, 300}, [2]float64{20, 600}))
	for i := range mixed {
		if i >= 20 {
			mixed[i].Event = "schedule"
		}
	}
	if got := Changes(mixed, model.Config{}); len(got) != 0 {
		t.Errorf("a nightly run is not a slower push: %+v", got)
	}
}

func TestTheExactRankTest(t *testing.T) {
	t.Parallel()
	if p := exactP(5, 5, 25); math.Abs(p-2.0/252) > 1e-12 {
		t.Errorf("full separation = %v", p)
	}
	if p := exactP(3, 4, 6); p != 1 {
		t.Errorf("no separation = %v", p)
	}
	if p := exactP(2, 3, 1); math.Abs(p-0.4) > 1e-12 {
		t.Errorf("p = %v", p)
	}
	if p := exactP(30, 30, 450); p != 1 {
		t.Errorf("equal values = %v", p)
	}
	if p := exactP(60, 60, 0); p <= 0 || p > 3e-35 {
		t.Errorf("full separation of the longest series = %v", p)
	}
	for _, c := range []struct {
		n, m int
		u    float64
	}{{4, 5, 2}, {5, 4, 17.5}, {6, 6, 7}, {3, 7, 0}} {
		if p, want := exactP(c.n, c.m, c.u), counted(c.n, c.m, c.u); math.Abs(p-want) > 1e-12 {
			t.Errorf("exactP(%d, %d, %v) = %v, counting every order gives %v", c.n, c.m, c.u, p, want)
		}
	}
}

func counted(n, m int, u float64) float64 {
	far := math.Max(u, float64(n*m)-u)
	hits, all := 0, 0
	for set := range 1 << (n + m) {
		if bits.OnesCount(uint(set)) != n {
			continue
		}
		all++
		pairs, seen := 0, 0
		for i := range n + m {
			if set>>i&1 == 1 {
				pairs += seen
			} else {
				seen++
			}
		}
		if float64(pairs) >= math.Floor(far) {
			hits++
		}
	}
	return math.Min(1, 2*float64(hits)/float64(all))
}
