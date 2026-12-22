package tuning

import (
	"math"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
)

const (
	aboutBest     = 1.10
	worthS        = 10
	worthShare    = 0.05
	shortJobS     = 60
	maxIdeas      = 12
	dominantShare = 0.5
)

// Idea is one change with its measured effect on the model: the time, runner time and money it saves per run, negative when it costs more.
type Idea struct {
	Kind       string   `json:"kind"`
	Job        string   `json:"job"`
	Arg        string   `json:"arg,omitempty"`
	N          int      `json:"n,omitempty"`
	Edits      []string `json:"edits"`
	WallS      float64  `json:"wall_s"`
	RunnerS    float64  `json:"runner_s"`
	CostMicros int64    `json:"cost_micros"`
	BestCase   bool     `json:"best_case,omitempty"`
	Linked     bool     `json:"linked,omitempty"`
}

func (m Model) try(p cost.Prices, today Plan, e Edit) (Idea, bool) {
	after, _, err := m.Apply([]Edit{e})
	if err != nil {
		return Idea{}, false
	}
	plan := after.Plan(p)
	return Idea{
		Kind: e.Kind, Job: e.Job, Arg: e.Arg, N: e.N, Edits: []string{e.String()},
		WallS: today.WallS - plan.WallS, RunnerS: today.RunnerS - plan.RunnerS, CostMicros: today.CostMicros - plan.CostMicros,
	}, true
}

func (i Idea) faster(today Plan) bool {
	return i.WallS >= worthS && i.WallS >= worthShare*today.WallS
}

func (i Idea) cheaper(today Plan) bool {
	return i.CostMicros > 0 && float64(i.CostMicros) >= worthShare*float64(today.CostMicros)
}

// Ideas tries every single change the runs support and returns those that make a run at least a twentieth faster or cheaper, best first.
func (m Model) Ideas(p cost.Prices) []Idea {
	today := m.Plan(p)
	out := []Idea{}
	keep := func(i Idea, ok bool) {
		if ok && (i.faster(today) || i.cheaper(today)) {
			out = append(out, i)
		}
	}
	for _, j := range m.Jobs {
		critical := slices.Contains(today.Critical, j.ID)
		if critical && j.Shardable() {
			keep(m.bestShards(p, today, j))
		}
		if j.CacheGainS() > 0 {
			keep(m.try(p, today, Edit{Kind: EditCache, Job: j.ID}))
		}
		if critical {
			for _, n := range j.Needs {
				if slices.Contains(today.Critical, n) {
					i, ok := m.try(p, today, Edit{Kind: EditUndep, Job: j.ID, Arg: n})
					i.Linked = m.linked(n, j.ID)
					keep(i, ok && !i.Linked)
				}
			}
			if step := j.dominant(); step != "" {
				i, ok := m.try(p, today, Edit{Kind: EditSplit, Job: j.ID, Arg: step})
				keep(i, ok && i.faster(today))
			}
		}
		if s := Judge(j.Usage, j.Class(), j.slowest().DurationS(), p); s.Class != "" && s.Verdict != VerdictMemory {
			i, ok := m.try(p, today, Edit{Kind: EditRunner, Job: j.ID, Arg: s.Class})
			i.BestCase = s.BestCase
			keep(i, ok)
		}
	}
	if i, ok := m.bestMerge(p, today); ok {
		out = append(out, i)
	}
	slices.SortStableFunc(out, func(a, b Idea) int {
		if c := cmpFloat(math.Max(0, b.WallS), math.Max(0, a.WallS)); c != 0 {
			return c
		}
		return cmpFloat(float64(b.CostMicros), float64(a.CostMicros))
	})
	return out[:min(len(out), maxIdeas)]
}

func (m Model) bestShards(p cost.Prices, today Plan, j Job) (Idea, bool) {
	limit := min(MaxShards, max(8, 3*len(j.Legs)))
	walls := make([]Idea, 0, limit)
	best := math.Inf(1)
	for n := 2; n <= limit; n++ {
		i, ok := m.try(p, today, Edit{Kind: EditShards, Job: j.ID, N: n})
		if !ok {
			return Idea{}, false
		}
		walls = append(walls, i)
		best = math.Min(best, today.WallS-i.WallS)
	}
	for _, i := range walls {
		if today.WallS-i.WallS <= best*aboutBest {
			return i, i.N != len(j.Legs)
		}
	}
	return Idea{}, false
}

func (m Model) bestMerge(p cost.Prices, today Plan) (Idea, bool) {
	var short []Job
	for _, j := range m.Jobs {
		if len(j.Legs) == 1 && j.Legs[0].DurationS() < shortJobS && rateOf(p, j.Class()) > 0 {
			short = append(short, j)
		}
	}
	best, found := Idea{}, false
	for _, a := range short {
		for _, b := range short {
			if a.ID == b.ID || a.Class() != b.Class() || !slices.Equal(sortedNeeds(a), sortedNeeds(b)) {
				continue
			}
			i, ok := m.try(p, today, Edit{Kind: EditMerge, Job: a.ID, Arg: b.ID})
			if ok && i.CostMicros > 0 && i.WallS > -worthS && (!found || i.CostMicros > best.CostMicros) {
				best, found = i, true
			}
		}
	}
	return best, found
}

func sortedNeeds(j Job) []string {
	out := slices.Clone(j.Needs)
	slices.Sort(out)
	return out
}

func (m Model) linked(from, to string) bool {
	gives := slices.ContainsFunc(m.job(from).slowest().Steps, func(s Step) bool { return s.Kind == detect.KindUpload })
	takes := slices.ContainsFunc(m.job(to).slowest().Steps, func(s Step) bool {
		return strings.Contains(strings.ToLower(s.Name), "download")
	})
	return gives || takes
}

func (j Job) dominant() string {
	if len(j.Legs) != 1 {
		return ""
	}
	work := 0.0
	var top Step
	for _, s := range j.Legs[0].Steps {
		if fixed(s.Kind) {
			continue
		}
		work += s.S
		if s.S > top.S {
			top = s
		}
	}
	if work == 0 || top.S == work || top.S < dominantShare*work {
		return ""
	}
	return top.Name
}
