package tuning

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxMachines = 200

// Readings is what the sampler saw of each run: the reading of a machine by the id of its job.
type Readings map[model.RunRef]map[int64]Reading

// Machine is one job of a workflow on one class of runner: how long a machine of it works, what it used, and the runner that fits.
// Legs is how many machines a run of it has. MonthCostMicros is what the runner that fits saves in 30 days, null when no rate or no price is known.
type Machine struct {
	Repo            string  `json:"repo"`
	Workflow        string  `json:"workflow"`
	Job             string  `json:"job"`
	Class           string  `json:"class"`
	Runs            int     `json:"runs"`
	Legs            int     `json:"legs"`
	RunnerS         float64 `json:"runner_s"`
	Usage           *Usage  `json:"usage"`
	Sizing          Sizing  `json:"sizing"`
	MonthCostMicros *int64  `json:"month_cost_micros"`
}

var verdictOrder = []string{VerdictMemory, VerdictSmaller, VerdictLarger, VerdictRight, VerdictNoSamples}

type bench struct {
	spans   []float64
	seen    []Reading
	legs    int
	runs    int
	sampled int
}

// Machines sums up each job of the workflows: the ones short of memory first, then those a smaller or a larger runner suits, by the money at stake.
func Machines(flows []Flow, seen Readings, p cost.Prices) []Machine {
	type key struct{ job, class string }
	out := []Machine{}
	for _, f := range flows {
		jobs := map[key]*bench{}
		for _, r := range f.Runs {
			most, saw := map[key]int{}, map[key]bool{}
			for _, a := range r.Attempts() {
				legs := map[key]int{}
				for _, j := range a.Jobs {
					if !finished(j) {
						continue
					}
					k := key{model.JobKey(j), cost.Class(j)}
					b := jobs[k]
					if b == nil {
						b = &bench{}
						jobs[k] = b
					}
					b.spans = append(b.spans, detect.JobDurationS(j, time.Time{}))
					legs[k]++
					most[k] = max(most[k], legs[k])
					if reading, ok := seen[a.RunRef][j.ID]; ok {
						b.seen = append(b.seen, reading)
						saw[k] = true
					}
				}
			}
			for k, n := range most {
				jobs[k].runs++
				jobs[k].legs += n
			}
			for k := range saw {
				jobs[k].sampled++
			}
		}
		for k, b := range jobs {
			m := Machine{Repo: f.Repo, Workflow: f.Workflow, Job: k.job, Class: k.class, Runs: b.runs, Legs: max(1, int(math.Round(float64(b.legs)/float64(b.runs)))), Usage: UsageOf(b.seen, b.sampled)}
			for _, s := range b.spans {
				m.RunnerS += s * f.scale()
			}
			m.Sizing = Judge(m.Usage, k.class, detect.Median(b.spans), p)
			if saved := m.Sizing.CostMicros - m.Sizing.AfterCost; m.Sizing.Class != "" && f.Rate.PerMonth > 0 {
				month := int64(math.Round(float64(saved) * float64(len(b.spans)) / float64(len(f.Runs)) * f.Rate.PerMonth))
				m.MonthCostMicros = &month
			}
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b Machine) int {
		return cmp.Or(
			cmp.Compare(slices.Index(verdictOrder, a.Sizing.Verdict), slices.Index(verdictOrder, b.Sizing.Verdict)),
			cmp.Compare(math.Abs(float64(monthOf(b))), math.Abs(float64(monthOf(a)))), cmp.Compare(b.RunnerS, a.RunnerS),
			strings.Compare(a.Repo+"\x00"+a.Workflow+"\x00"+a.Job+"\x00"+a.Class, b.Repo+"\x00"+b.Workflow+"\x00"+b.Job+"\x00"+b.Class),
		)
	})
	return out[:min(len(out), maxMachines)]
}

func monthOf(m Machine) int64 {
	if m.MonthCostMicros == nil {
		return 0
	}
	return *m.MonthCostMicros
}

// Sampled gives the jobs of the model what the sampler saw of them in runs.
func (m *Model) Sampled(runs []model.Run, seen Readings) {
	for i := range m.Jobs {
		legs := map[string]bool{}
		for _, l := range m.Jobs[i].Legs {
			legs[l.Name] = true
		}
		var got []Reading
		sampled := 0
		for _, r := range runs {
			before := len(got)
			for _, a := range r.Attempts() {
				for _, j := range a.Jobs {
					if reading, ok := seen[a.RunRef][j.ID]; ok && legs[j.Name] {
						got = append(got, reading)
					}
				}
			}
			if len(got) > before {
				sampled++
			}
		}
		m.Jobs[i].Usage = UsageOf(got, sampled)
	}
}
