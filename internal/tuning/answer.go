package tuning

import (
	"slices"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxStepsShown = 24

// StepView is one step of the slowest machine of a job.
type StepView struct {
	Name string  `json:"name"`
	Kind string  `json:"kind"`
	S    float64 `json:"s"`
}

// RunnerView is a runner class a job can move to.
type RunnerView struct {
	Size
	RateMicros int64 `json:"rate_micros"`
}

// JobView is one job of a model with what can be changed about it; CeilingS is the most the run could gain if the job took no time.
type JobView struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	Needs      []string     `json:"needs"`
	Guessed    bool         `json:"guessed,omitempty"`
	Class      string       `json:"class"`
	Machines   int          `json:"machines"`
	WaitS      float64      `json:"wait_s"`
	DurationS  float64      `json:"duration_s"`
	CeilingS   float64      `json:"ceiling_s"`
	Critical   bool         `json:"critical"`
	Steps      []StepView   `json:"steps"`
	Shardable  bool         `json:"shardable"`
	CacheGainS float64      `json:"cache_gain_s"`
	Runners    []RunnerView `json:"runners"`
	Usage      *Usage       `json:"usage"`
}

// Answer is the body of GET /api/tuning/whatif: a workflow as its runs measured it and, when changes were asked for, what they would do.
// Reason says why there is no model; every time is in seconds and every price in micro-units.
type Answer struct {
	Repo          string       `json:"repo"`
	Workflow      string       `json:"workflow"`
	Newest        model.RunRef `json:"newest"`
	Reason        Reason       `json:"reason,omitempty"`
	Check         Check        `json:"check"`
	Jobs          []JobView    `json:"jobs"`
	Today         *Plan        `json:"today"`
	After         *Plan        `json:"after"`
	Edits         []string     `json:"edits"`
	Assumptions   []string     `json:"assumptions"`
	Ideas         []Idea       `json:"ideas"`
	MicrosPerUnit int          `json:"micros_per_unit"`
}

// Standing are the assumptions of every forecast, whatever the change.
var Standing = []string{
	"Every job waits for its runner as long as it does today: more machines at once can wait longer when the runners are at their limit.",
	"Prices are the ones set in Mitoshi, with every job rounded up to a full minute.",
}

// Ask answers a what-if question about a model; a change the model cannot make is an error in plain words.
func (m Model) Ask(edits []Edit, p cost.Prices) (Answer, error) {
	today := m.Plan(p)
	out := Answer{
		Repo: m.Repo, Workflow: m.Workflow, Newest: m.Newest, Check: m.Check, Today: &today, MicrosPerUnit: cost.MicrosPerUnit,
		Jobs: make([]JobView, 0, len(m.Jobs)), Edits: []string{}, Assumptions: []string{}, Ideas: m.Ideas(p),
	}
	for _, j := range m.Jobs {
		out.Jobs = append(out.Jobs, m.view(j, today, p))
	}
	if len(edits) == 0 {
		return out, nil
	}
	after, assumed, err := m.Apply(edits)
	if err != nil {
		return Answer{}, err
	}
	plan := after.Plan(p)
	out.After = &plan
	for _, e := range Canonical(edits) {
		out.Edits = append(out.Edits, e.String())
	}
	out.Assumptions = append(assumed, Standing...)
	return out, nil
}

// Refused is the answer for a workflow that has no model, with the reason and how many runs were looked at.
func Refused(repo, workflow string, m Model, why Reason) Answer {
	return Answer{
		Repo: repo, Workflow: workflow, Newest: m.Newest, Reason: why, Check: m.Check, MicrosPerUnit: cost.MicrosPerUnit,
		Jobs: []JobView{}, Edits: []string{}, Assumptions: []string{}, Ideas: []Idea{},
	}
}

func (m Model) view(j Job, today Plan, p cost.Prices) JobView {
	leg := j.slowest()
	v := JobView{
		ID: j.ID, Name: j.Name, Needs: slices.Clone(j.Needs), Guessed: j.Guessed, Class: j.Class(), Machines: len(j.Legs),
		WaitS: leg.WaitS, DurationS: leg.DurationS(), CeilingS: m.CeilingS(j.ID), Critical: slices.Contains(today.Critical, j.ID),
		Shardable: j.Shardable(), CacheGainS: j.CacheGainS(), Usage: j.Usage, Steps: []StepView{}, Runners: []RunnerView{},
	}
	if v.Needs == nil {
		v.Needs = []string{}
	}
	for _, s := range leg.Steps[:min(len(leg.Steps), maxStepsShown)] {
		if s.S > 0 {
			v.Steps = append(v.Steps, StepView{Name: s.Name, Kind: s.Kind, S: s.S})
		}
	}
	for _, s := range SizesOf(j.Class()) {
		v.Runners = append(v.Runners, RunnerView{Size: s, RateMicros: rateOf(p, s.Class)})
	}
	return v
}
