package cost

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// JobShare is what one job of a workflow cost in the window, its matrix expansions together.
type JobShare struct {
	Repo     string `json:"repo"`
	Workflow string `json:"workflow"`
	Job      string `json:"job"`
	Jobs     int    `json:"jobs"`
	Micros   int64  `json:"cost_micros"`
	ShareBps int    `json:"share_bps"`
}

// TopJobs lists the jobs that cost the most at p, largest first.
func (p Prices) TopJobs(runs []model.Run, weight Weight) []JobShare {
	type sum struct{ jobs, micros float64 }
	at := map[jobKey]*sum{}
	total := 0.0
	for _, r := range runs {
		w := weight.of(r)
		for _, j := range r.Executions() {
			if j.Status != model.StatusCompleted {
				continue
			}
			c := p.Charge(j, time.Time{})
			if c.CostMicros == 0 {
				continue
			}
			k := jobKey{r.Repo, r.Workflow, model.JobKey(j)}
			if at[k] == nil {
				at[k] = &sum{}
			}
			at[k].jobs += w
			at[k].micros += w * float64(c.CostMicros)
			total += w * float64(c.CostMicros)
		}
	}
	out := make([]JobShare, 0, len(at))
	for k, s := range at {
		out = append(out, JobShare{Repo: k.repo, Workflow: k.workflow, Job: k.job, Jobs: int(math.Round(s.jobs)), Micros: int64(math.Round(s.micros)), ShareBps: int(10000 * s.micros / total)})
	}
	slices.SortFunc(out, func(a, b JobShare) int {
		return cmp.Or(cmp.Compare(b.Micros, a.Micros), strings.Compare(a.Repo+"\x00"+a.Workflow+"\x00"+a.Job, b.Repo+"\x00"+b.Workflow+"\x00"+b.Job))
	})
	return out[:min(len(out), driverRows)]
}

// RepoPulls is the cost of a repository spread over the pull requests it merged; PerPullMicros is null when it merged none.
type RepoPulls struct {
	Repo          string `json:"repo"`
	Merged        int    `json:"merged"`
	Micros        int64  `json:"cost_micros"`
	PerPullMicros *int64 `json:"per_pull_micros"`
}

// Pulls is the cost of the repositories whose merged pull requests are known, spread over those pull requests.
type Pulls struct {
	Merged        int         `json:"merged"`
	Micros        int64       `json:"cost_micros"`
	PerPullMicros *int64      `json:"per_pull_micros"`
	Repositories  []RepoPulls `json:"repositories"`
}

func perPull(micros int64, merged int) *int64 {
	if merged == 0 {
		return nil
	}
	v := micros / int64(merged)
	return &v
}

// PerPull divides what each repository cost by the pull requests it merged; one that is absent from merged is left out.
func PerPull(repos []Share, merged map[string]int) Pulls {
	out := Pulls{Repositories: []RepoPulls{}}
	for _, s := range repos {
		n, known := merged[s.Repo]
		if !known {
			continue
		}
		out.Merged += n
		out.Micros += s.Micros
		out.Repositories = append(out.Repositories, RepoPulls{Repo: s.Repo, Merged: n, Micros: s.Micros, PerPullMicros: perPull(s.Micros, n)})
	}
	out.PerPullMicros = perPull(out.Micros, out.Merged)
	return out
}

// Window is the body of GET /api/cost/window: what every run of the window cost, those whose jobs were not read priced as the mean of their workflow.
// Unpriced counts the runs nothing measured can price, and PartialBefore is the time before which some runs are not known.
type Window struct {
	Since         time.Time `json:"since"`
	Until         time.Time `json:"until"`
	MicrosPerUnit int       `json:"micros_per_unit"`
	PricesVersion int       `json:"prices_version"`
	Daily
	Jobs          []JobShare          `json:"jobs"`
	Lost          Lost                `json:"lost"`
	Pulls         Pulls               `json:"pulls"`
	PullReads     model.ReadState     `json:"pull_reads"`
	Unpriced      int                 `json:"unpriced"`
	PartialBefore *time.Time          `json:"partial_before"`
	Coverage      model.StatsCoverage `json:"coverage"`
	Reads         model.ReadState     `json:"reads"`
}

// RepoMonth is the month of one repository that has a budget of its own.
type RepoMonth struct {
	Repo        string       `json:"repo"`
	SoFarMicros int64        `json:"so_far_micros"`
	Forecast    *Forecast    `json:"forecast"`
	Budget      *BudgetState `json:"budget"`
}

// MonthReport is the body of GET /api/cost/month: the calendar month in UTC with its forecast and budget, together and for each repository that has a budget of its own.
type MonthReport struct {
	Month
	MicrosPerUnit int                 `json:"micros_per_unit"`
	Unpriced      int                 `json:"unpriced"`
	Repositories  []RepoMonth         `json:"repositories"`
	Coverage      model.StatsCoverage `json:"coverage"`
	Reads         model.ReadState     `json:"reads"`
}
