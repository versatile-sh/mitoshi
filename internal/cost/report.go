package cost

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const driverRows = 10

// Line is one priced job with where and when it ran; Job is the workflow job name with matrix expansions merged.
type Line struct {
	Repo     string
	Workflow string
	Job      string
	At       time.Time
	Charge
}

// Row is the roll-up of the lines of one repository, workflow, runner class or job; the key fields that do not apply are empty.
type Row struct {
	Repo                 string `json:"repo,omitempty"`
	Workflow             string `json:"workflow,omitempty"`
	Job                  string `json:"job,omitempty"`
	Runner               string `json:"runner,omitempty"`
	Jobs                 int    `json:"jobs"`
	Minutes              int    `json:"minutes"`
	BillableMinutes      int    `json:"billable_minutes"`
	CostMicros           int64  `json:"cost_micros"`
	SelfHostedMinutes    int    `json:"self_hosted_minutes"`
	SelfHostedCostMicros int64  `json:"self_hosted_cost_micros"`
}

// Total is the cost of the row, hosted and self-hosted together, in micro-USD.
func (r Row) Total() int64 { return r.CostMicros + r.SelfHostedCostMicros }

func (r *Row) add(l Line) {
	r.Jobs++
	if l.SelfHosted {
		r.SelfHostedMinutes += l.Minutes
		r.SelfHostedCostMicros += l.CostMicros
		return
	}
	r.Minutes += l.Minutes
	r.BillableMinutes += l.Billable
	r.CostMicros += l.CostMicros
}

// Point is one UTC day of the trend.
type Point struct {
	Day string `json:"day"`
	Row
}

// Driver is a job that spends a share of the total, in basis points.
type Driver struct {
	Row
	ShareBps int `json:"share_bps"`
}

// Report is the cost of a set of priced jobs rolled up per repository, workflow and runner class, with a daily trend and the jobs that spend the most.
type Report struct {
	Currency     string   `json:"currency"`
	Totals       Row      `json:"totals"`
	Repositories []Row    `json:"repositories"`
	Workflows    []Row    `json:"workflows"`
	Runners      []Row    `json:"runners"`
	Trend        []Point  `json:"trend"`
	Drivers      []Driver `json:"drivers"`
}

func rank(a, b Row, ka, kb string) int {
	return cmp.Or(cmp.Compare(b.Total(), a.Total()), cmp.Compare(b.BillableMinutes+b.SelfHostedMinutes, a.BillableMinutes+a.SelfHostedMinutes), strings.Compare(ka, kb))
}

func sorted[K comparable](m map[K]*Row, key func(K) string) []Row {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b K) int { return rank(*m[a], *m[b], key(a), key(b)) })
	out := make([]Row, len(keys))
	for i, k := range keys {
		out[i] = *m[k]
	}
	return out
}

type workflowKey struct{ repo, workflow string }

type jobKey struct{ repo, workflow, job string }

func acc[K comparable](m map[K]*Row, k K, seed Row) *Row {
	r := m[k]
	if r == nil {
		r = &seed
		m[k] = r
	}
	return r
}

// BuildReport rolls lines up; it never returns nil slices and orders every list by total cost, then minutes, then name.
func BuildReport(lines []Line) Report {
	repos := map[string]*Row{}
	flows := map[workflowKey]*Row{}
	runners := map[string]*Row{}
	days := map[string]*Row{}
	jobs := map[jobKey]*Row{}
	rep := Report{Currency: Currency}
	for _, l := range lines {
		rep.Totals.add(l)
		acc(repos, l.Repo, Row{Repo: l.Repo}).add(l)
		acc(flows, workflowKey{l.Repo, l.Workflow}, Row{Repo: l.Repo, Workflow: l.Workflow}).add(l)
		acc(runners, l.Class, Row{Runner: l.Class}).add(l)
		acc(days, l.At.UTC().Format(time.DateOnly), Row{}).add(l)
		acc(jobs, jobKey{l.Repo, l.Workflow, l.Job}, Row{Repo: l.Repo, Workflow: l.Workflow, Job: l.Job}).add(l)
	}
	rep.Repositories = sorted(repos, func(k string) string { return k })
	rep.Workflows = sorted(flows, func(k workflowKey) string { return k.repo + "\x00" + k.workflow })
	rep.Runners = sorted(runners, func(k string) string { return k })
	rep.Trend = make([]Point, 0, len(days))
	for day, r := range days {
		rep.Trend = append(rep.Trend, Point{Day: day, Row: *r})
	}
	slices.SortFunc(rep.Trend, func(a, b Point) int { return strings.Compare(a.Day, b.Day) })
	top := sorted(jobs, func(k jobKey) string { return k.repo + "\x00" + k.workflow + "\x00" + k.job })
	rep.Drivers = make([]Driver, 0, min(driverRows, len(top)))
	for _, r := range top[:min(driverRows, len(top))] {
		d := Driver{Row: r}
		if total := rep.Totals.Total(); total > 0 {
			d.ShareBps = int(r.Total() * 10000 / total)
		}
		rep.Drivers = append(rep.Drivers, d)
	}
	return rep
}

// Response is the answer of GET /api/cost: the report, the unit of its money fields, the version of the prices that made it and how many runs fed it.
type Response struct {
	Report
	MicrosPerUnit int                 `json:"micros_per_unit"`
	PricesVersion int                 `json:"prices_version"`
	Coverage      model.StatsCoverage `json:"coverage"`
}
