// Package tuning models a workflow from its measured runs and says what a change to it would do to its time and its cost.
// It is pure: it reads no network, no store and no clock.
package tuning

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// MinRuns is the fewest runs a model is fitted on.
	MinRuns = 3
	// MaxRuns is the most runs a model is fitted on, newest first.
	MaxRuns = 40
	maxLegs = 256
	maxStep = 100
)

// Reason says why a workflow has no model; it is empty when it has one.
type Reason string

// Why a workflow has no model.
const (
	ReasonNoRuns      Reason = "no_runs"
	ReasonFewRuns     Reason = "few_runs"
	ReasonTooLarge    Reason = "too_large"
	ReasonUnexplained Reason = "unexplained"
)

// Step is one step of a leg: S is its median and FastS the slowest time among the fastest quarter of the runs, both in seconds.
type Step struct {
	Name  string
	Kind  string
	S     float64
	FastS float64
}

// Leg is one machine of a job: the job itself, or one expansion of its matrix.
// WaitS is the time from being ready to running, OutsideS the time of the job outside of its steps.
type Leg struct {
	Name     string
	Class    string
	WaitS    float64
	OutsideS float64
	Steps    []Step
}

// DurationS is how long the machine is in use.
func (l Leg) DurationS() float64 {
	d := l.OutsideS
	for _, s := range l.Steps {
		d += s.S
	}
	return d
}

// Job is one job of the workflow with the jobs it waits for. Sharded is true when its legs are numbered slices of one suite,
// and Guessed when its dependencies were read from the times of the runs and not from the workflow file.
type Job struct {
	ID      string
	Name    string
	Needs   []string
	Legs    []Leg
	Sharded bool
	Guessed bool
	Usage   *Usage
}

// MixedClass is the class of a job whose machines are not all of one kind, such as a matrix over operating systems.
const MixedClass = "mixed"

// Class is the runner class of the machines of the job.
func (j Job) Class() string {
	for _, l := range j.Legs {
		if l.Class != j.Legs[0].Class {
			return MixedClass
		}
	}
	return j.Legs[0].Class
}

func (j Job) slowest() Leg {
	return slices.MaxFunc(j.Legs, func(a, b Leg) int { return cmpFloat(a.DurationS(), b.DurationS()) })
}

func (j Job) typicalS() float64 {
	spans := make([]float64, len(j.Legs))
	for i, l := range j.Legs {
		spans[i] = l.DurationS()
	}
	return detect.Median(spans)
}

// Model is a workflow as its recent runs measured it. HoldS is the time from the creation of a run to its first job.
type Model struct {
	Repo     string
	Workflow string
	Newest   model.RunRef
	HoldS    float64
	Jobs     []Job
	Check    Check
}

func (m Model) job(id string) *Job {
	for i := range m.Jobs {
		if m.Jobs[i].ID == id {
			return &m.Jobs[i]
		}
	}
	return nil
}

func (m Model) clone() Model {
	out := m
	out.Jobs = slices.Clone(m.Jobs)
	for i := range out.Jobs {
		j := &out.Jobs[i]
		j.Needs = slices.Clone(j.Needs)
		j.Legs = slices.Clone(j.Legs)
		for k := range j.Legs {
			j.Legs[k].Steps = slices.Clone(j.Legs[k].Steps)
		}
	}
	return out
}

var shardSuffix = regexp.MustCompile(`^\d+(\s*(/|,|-|of)\s*\d+)?$`)

func suffixOf(name string) string {
	open := strings.LastIndex(name, " (")
	if open < 0 || !strings.HasSuffix(name, ")") {
		return ""
	}
	return name[open+2 : len(name)-1]
}

func numbered(names []string) bool {
	return len(names) > 1 && !slices.ContainsFunc(names, func(n string) bool { return !shardSuffix.MatchString(suffixOf(n)) })
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func percentile(vs []float64, p float64) float64 {
	s := slices.Clone(vs)
	slices.Sort(s)
	return detect.Percentile(s, p)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
