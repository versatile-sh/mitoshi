package tuning

import (
	"math"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/cost"
)

// PlanLeg is one machine of a planned run, with its times in seconds from the creation of the run.
type PlanLeg struct {
	Job      string  `json:"job"`
	Name     string  `json:"name"`
	Class    string  `json:"class"`
	ReadyS   float64 `json:"ready_s"`
	StartS   float64 `json:"start_s"`
	EndS     float64 `json:"end_s"`
	Critical bool    `json:"critical"`
}

// Plan is one run of a model: its wall time, runner time, price and the jobs that set its end.
type Plan struct {
	WallS       float64   `json:"wall_s"`
	RunnerS     float64   `json:"runner_s"`
	Minutes     int       `json:"minutes"`
	CostMicros  int64     `json:"cost_micros"`
	MachinesMax int       `json:"machines_max"`
	Critical    []string  `json:"critical"`
	Legs        []PlanLeg `json:"legs"`
}

func minutes(durationS float64) int { return max(1, int(math.Ceil(durationS/60))) }

func rateOf(p cost.Prices, class string) int64 {
	if class == selfHosted {
		return p.SelfHostedRateMicros
	}
	return p.RateOf(class).RateMicros
}

const selfHosted = "self-hosted"

// Plan schedules one run of the model: every leg starts when the jobs it waits for ended and its usual wait for a runner is over.
func (m Model) Plan(p cost.Prices) Plan {
	out := Plan{Critical: []string{}, Legs: []PlanLeg{}}
	ends := map[string]float64{}
	first := map[string]int{}
	for _, j := range m.Jobs {
		ready := m.HoldS
		for _, n := range j.Needs {
			ready = math.Max(ready, ends[n])
		}
		first[j.ID] = len(out.Legs)
		ends[j.ID] = ready
		for _, l := range j.Legs {
			d := l.DurationS()
			leg := PlanLeg{Job: j.ID, Name: l.Name, Class: l.Class, ReadyS: ready, StartS: ready + l.WaitS, EndS: ready + l.WaitS + d}
			out.Legs = append(out.Legs, leg)
			ends[j.ID] = math.Max(ends[j.ID], leg.EndS)
			out.WallS = math.Max(out.WallS, leg.EndS)
			out.RunnerS += d
			out.Minutes += minutes(d)
			out.CostMicros += int64(minutes(d)) * rateOf(p, l.Class)
		}
	}
	out.MachinesMax = busiest(out.Legs)
	m.markCritical(&out, ends, first)
	return out
}

func (m Model) markCritical(p *Plan, ends map[string]float64, first map[string]int) {
	var at *Job
	for i := range m.Jobs {
		if at == nil || ends[m.Jobs[i].ID] > ends[at.ID] {
			at = &m.Jobs[i]
		}
	}
	for at != nil {
		p.Critical = append(p.Critical, at.ID)
		last := first[at.ID]
		for i := first[at.ID]; i < first[at.ID]+len(at.Legs); i++ {
			if p.Legs[i].EndS > p.Legs[last].EndS {
				last = i
			}
		}
		p.Legs[last].Critical = true
		var next *Job
		for _, n := range at.Needs {
			if j := m.job(n); j != nil && (next == nil || ends[n] > ends[next.ID]) {
				next = j
			}
		}
		at = next
	}
	slices.Reverse(p.Critical)
}

func busiest(legs []PlanLeg) int {
	type edge struct {
		at float64
		by int
	}
	edges := make([]edge, 0, 2*len(legs))
	for _, l := range legs {
		edges = append(edges, edge{l.StartS, 1}, edge{l.EndS, -1})
	}
	slices.SortFunc(edges, func(a, b edge) int {
		if c := cmpFloat(a.at, b.at); c != 0 {
			return c
		}
		return a.by - b.by
	})
	now, most := 0, 0
	for _, e := range edges {
		now += e.by
		most = max(most, now)
	}
	return most
}

// CeilingS is the most the wall time could fall if the job took no time at all: past it another job sets the end.
func (m Model) CeilingS(id string) float64 {
	free := m.clone()
	j := free.job(id)
	if j == nil {
		return 0
	}
	for i := range j.Legs {
		j.Legs[i] = Leg{Name: j.Legs[i].Name}
	}
	return math.Max(0, m.Plan(cost.Prices{}).WallS-free.Plan(cost.Prices{}).WallS)
}
