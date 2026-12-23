package cost

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxBands   = 8
	maxShares  = 200
	maxDays    = 400
	dayLength  = 24 * time.Hour
	otherLabel = "Other"
)

// RunCost is what one run cost and the minutes it was billed for, per runner class. Measured is false when its jobs were not read and both are the mean of its workflow.
type RunCost struct {
	Repo     string
	Workflow string
	At       time.Time
	Measured bool
	Classes  map[string]int64
	Minutes  map[string]int64
}

func (r RunCost) total() (micros int64) {
	for _, v := range r.Classes {
		micros += v
	}
	return micros
}

func (r RunCost) minutes() (billed int64) {
	for _, v := range r.Minutes {
		billed += v
	}
	return billed
}

// Unread is a finished run whose jobs were not read; one without a workflow was counted but not listed.
type Unread struct {
	Repo     string
	Workflow string
	At       time.Time
}

// OfRun prices the finished jobs of all attempts of a run at p.
func (p Prices) OfRun(r model.Run) RunCost {
	out := RunCost{Repo: r.Repo, Workflow: r.Workflow, At: r.CreatedAt, Measured: true, Classes: map[string]int64{}, Minutes: map[string]int64{}}
	for _, j := range r.Executions() {
		if j.Status != model.StatusCompleted {
			continue
		}
		c := p.Charge(j, time.Time{})
		if c.Minutes == 0 {
			continue
		}
		billed := c.Billable
		if c.SelfHosted {
			billed = c.Minutes
		}
		out.Classes[c.Class] += c.CostMicros
		out.Minutes[c.Class] += int64(billed)
	}
	return out
}

type meanCost struct {
	runs             int64
	classes, minutes map[string]int64
}

func (m *meanCost) add(r RunCost) {
	m.runs++
	for class, v := range r.Classes {
		m.classes[class] += v
	}
	for class, v := range r.Minutes {
		m.minutes[class] += v
	}
}

// Estimate prices the unread runs as the mean of the measured runs of their workflow, or of their repository when the workflow is not known, and adds them.
// left counts the runs that nothing measured can price.
func Estimate(measured []RunCost, unread []Unread) (all []RunCost, left int) {
	means := map[workflowKey]*meanCost{}
	for _, r := range measured {
		for _, k := range []workflowKey{{r.Repo, r.Workflow}, {r.Repo, ""}} {
			if means[k] == nil {
				means[k] = &meanCost{classes: map[string]int64{}, minutes: map[string]int64{}}
			}
			means[k].add(r)
		}
	}
	all = slices.Clone(measured)
	for _, u := range unread {
		m := means[workflowKey{u.Repo, u.Workflow}]
		if m == nil {
			left++
			continue
		}
		r := RunCost{Repo: u.Repo, Workflow: u.Workflow, At: u.At, Classes: map[string]int64{}, Minutes: map[string]int64{}}
		for class, v := range m.classes {
			r.Classes[class] = v / m.runs
		}
		for class, v := range m.minutes {
			r.Minutes[class] = v / m.runs
		}
		all = append(all, r)
	}
	return all, left
}

// Share is what one repository, workflow or runner class cost in the whole window; Estimated is the part of runs whose jobs were not read.
// Minutes are the billed ones: each job rounded up to a whole minute, times the multiplier of its runner class.
type Share struct {
	Repo          string `json:"repo,omitempty"`
	Workflow      string `json:"workflow,omitempty"`
	Runner        string `json:"runner,omitempty"`
	Runs          int    `json:"runs"`
	EstimatedRuns int    `json:"estimated_runs"`
	Micros        int64  `json:"cost_micros"`
	Estimated     int64  `json:"estimated_micros"`
	Minutes       int64  `json:"billed_minutes"`
}

// Tables are the shares of the window, largest first, one table for each way to split it.
type Tables struct {
	Repositories []Share `json:"repositories"`
	Workflows    []Share `json:"workflows"`
	Runners      []Share `json:"runners"`
}

// Band is the cost per day of one repository, workflow or runner class; the last one of a list may be the rest together.
type Band struct {
	Repo     string  `json:"repo,omitempty"`
	Workflow string  `json:"workflow,omitempty"`
	Runner   string  `json:"runner,omitempty"`
	Other    int     `json:"other,omitempty"`
	Micros   []int64 `json:"micros"`
	Total    int64   `json:"total_micros"`
}

type slice struct {
	Band
	runs, estimatedRuns int
	estimated, minutes  int64
}

// Daily is the cost per UTC day, stacked three ways that add up to the same totals. Estimated is the part of runs whose jobs were not read.
type Daily struct {
	Days            []string `json:"days"`
	Measured        []int64  `json:"measured_micros"`
	Estimated       []int64  `json:"estimated_micros"`
	Runs            int      `json:"runs"`
	EstimatedRuns   int      `json:"estimated_runs"`
	TotalMicros     int64    `json:"total_micros"`
	EstimatedMicros int64    `json:"estimated_total_micros"`
	Minutes         int64    `json:"billed_minutes"`
	Repositories    []Band   `json:"repositories"`
	Workflows       []Band   `json:"workflows"`
	Runners         []Band   `json:"runners"`
	Tables          Tables   `json:"tables"`
}

// ByDay spreads the runs created from since to until over the days between, one entry per day even when it has no run.
func ByDay(runs []RunCost, since, until time.Time) Daily {
	first := since.UTC().Truncate(dayLength)
	count := max(1, min(maxDays, int(until.UTC().Sub(first)/dayLength)+1))
	out := Daily{Days: make([]string, count), Measured: make([]int64, count), Estimated: make([]int64, count)}
	for i := range out.Days {
		out.Days[i] = first.Add(time.Duration(i) * dayLength).Format(time.DateOnly)
	}
	repos, flows, runners := map[string]*slice{}, map[workflowKey]*slice{}, map[string]*slice{}
	for _, r := range runs {
		day := int(r.At.UTC().Sub(first) / dayLength)
		if r.At.Before(since) || r.At.After(until) || day >= count {
			continue
		}
		total, minutes := r.total(), r.minutes()
		out.Runs++
		out.Minutes += minutes
		out.TotalMicros += total
		if r.Measured {
			out.Measured[day] += total
		} else {
			out.EstimatedRuns++
			out.EstimatedMicros += total
			out.Estimated[day] += total
		}
		band(repos, r.Repo, Band{Repo: r.Repo}, count).add(day, total, minutes, r.Measured)
		band(flows, workflowKey{r.Repo, r.Workflow}, Band{Repo: r.Repo, Workflow: r.Workflow}, count).add(day, total, minutes, r.Measured)
		for class, v := range r.Classes {
			band(runners, class, Band{Runner: class}, count).add(day, v, r.Minutes[class], r.Measured)
		}
	}
	out.Repositories, out.Tables.Repositories = largest(repos, count)
	out.Workflows, out.Tables.Workflows = largest(flows, count)
	out.Runners, out.Tables.Runners = largest(runners, count)
	return out
}

func (b *slice) add(day int, micros, minutes int64, measured bool) {
	b.Micros[day] += micros
	b.Total += micros
	b.minutes += minutes
	b.runs++
	if !measured {
		b.estimatedRuns++
		b.estimated += micros
	}
}

func band[K comparable](m map[K]*slice, k K, seed Band, days int) *slice {
	b := m[k]
	if b == nil {
		seed.Micros = make([]int64, days)
		b = &slice{Band: seed}
		m[k] = b
	}
	return b
}

func largest[K comparable](m map[K]*slice, days int) ([]Band, []Share) {
	list := make([]*slice, 0, len(m))
	for _, b := range m {
		list = append(list, b)
	}
	slices.SortFunc(list, func(a, b *slice) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), strings.Compare(a.Repo+"\x00"+a.Workflow+"\x00"+a.Runner, b.Repo+"\x00"+b.Workflow+"\x00"+b.Runner))
	})
	bands, table := make([]Band, 0, maxBands), make([]Share, 0, len(list))
	rest := Band{Other: len(list) - maxBands + 1, Micros: make([]int64, days)}
	for i, b := range list {
		if i < maxShares {
			table = append(table, Share{Repo: b.Repo, Workflow: b.Workflow, Runner: b.Runner, Runs: b.runs, EstimatedRuns: b.estimatedRuns, Micros: b.Total, Estimated: b.estimated, Minutes: b.minutes})
		}
		if len(list) <= maxBands || i < maxBands-1 {
			bands = append(bands, b.Band)
			continue
		}
		rest.Total += b.Total
		for day, v := range b.Micros {
			rest.Micros[day] += v
		}
	}
	if len(list) > maxBands {
		bands = append(bands, rest)
	}
	return bands, table
}

// Label names the band for a person.
func (b Band) Label() string {
	switch {
	case b.Other > 0:
		return otherLabel
	case b.Workflow != "":
		return b.Repo + " " + b.Workflow
	case b.Repo != "":
		return b.Repo
	}
	return b.Runner
}
