package export

import (
	"sort"
	"strings"
	"time"
)

// Label is one label name and value of a series.
type Label struct{ Name, Value string }

// CountPoint is one counter or gauge series.
type CountPoint struct {
	Labels []Label
	Value  uint64
}

// HistPoint is one histogram series.
type HistPoint struct {
	Labels []Label
	Hist   *Hist
}

// FindingPoint is one findings_total series.
type FindingPoint struct {
	Org, Repo, Rule, Severity string
	Value                     uint64
}

// Snapshot is a consistent copy of the aggregate; InFlight is filled by the Exporter at scrape time.
type Snapshot struct {
	Since         time.Time
	LastRun       time.Time
	Runs          []CountPoint
	Duration      []HistPoint
	Queue         []HistPoint
	Flaky         []CountPoint
	FlakyPRs      []CountPoint
	Cost          []CountPoint
	Findings      []FindingPoint
	JobDuration   []HistPoint
	JobRuns       []CountPoint
	TimeToGreen   []HistPoint
	Red           []CountPoint
	Wasted        []CountPoint
	RunnerSeconds []CountPoint
	RunnerBilled  []CountPoint
	RunnerCost    []CountPoint
	InFlight      []CountPoint
	Dropped       uint64
}

// Series counts the stored series of the aggregate, a histogram or a runner as one; the cap applies to this number.
func (s Snapshot) Series() int {
	return len(s.Runs) + len(s.Duration) + len(s.Queue) + len(s.Flaky) + len(s.FlakyPRs) + len(s.Cost) + len(s.Findings) +
		len(s.JobDuration) + len(s.JobRuns) + len(s.TimeToGreen) + len(s.Red) + len(s.Wasted) + len(s.RunnerSeconds)
}

func lab(pairs ...string) []Label {
	out := make([]Label, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Label{pairs[i], pairs[i+1]})
	}
	return out
}

func wfLabels(k wfKey, extra ...string) []Label {
	return lab(append([]string{"org", k.org, "repo", k.repo, "workflow", k.workflow, "ref_class", k.ref}, extra...)...)
}

func baseLabels(k baseKey, extra ...string) []Label {
	return lab(append([]string{"org", k.org, "repo", k.repo, "workflow", k.workflow}, extra...)...)
}

func runnerLabels(k runnerKey, extra ...string) []Label {
	return lab(append([]string{"org", k.org, "repo", k.repo, "runner", k.runner, "os", k.os}, extra...)...)
}

func labelsKey(ls []Label) string {
	var b strings.Builder
	for _, l := range ls {
		b.WriteString(l.Value)
		b.WriteByte(0)
	}
	return b.String()
}

func sortCounts(pts []CountPoint) {
	sort.Slice(pts, func(i, j int) bool { return labelsKey(pts[i].Labels) < labelsKey(pts[j].Labels) })
}

func sortHists(pts []HistPoint) {
	sort.Slice(pts, func(i, j int) bool { return labelsKey(pts[i].Labels) < labelsKey(pts[j].Labels) })
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// Snapshot copies the aggregate, every list sorted by its labels.
func (c *CI) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Snapshot{Since: c.since, LastRun: c.lastRun, Dropped: c.dropped}
	for k, v := range c.runs {
		s.Runs = append(s.Runs, CountPoint{wfLabels(k.wf, "conclusion", k.conclusion), v})
	}
	for k, h := range c.duration {
		s.Duration = append(s.Duration, HistPoint{wfLabels(k), h.clone()})
	}
	for k, h := range c.queue {
		s.Queue = append(s.Queue, HistPoint{wfLabels(k), h.clone()})
	}
	for k, v := range c.flaky {
		s.Flaky = append(s.Flaky, CountPoint{wfLabels(k), v})
	}
	for k, v := range c.flakyPRs {
		s.FlakyPRs = append(s.FlakyPRs, CountPoint{lab("org", k.org, "repo", k.repo), v})
	}
	for k, v := range c.cost {
		s.Cost = append(s.Cost, CountPoint{wfLabels(k, "currency", CostCurrency), uint64(v)})
	}
	for k, v := range c.findings {
		s.Findings = append(s.Findings, FindingPoint{k.org, k.repo, k.rule, k.severity, v})
	}
	for k, h := range c.jobDuration {
		s.JobDuration = append(s.JobDuration, HistPoint{jobLabels(k), h.clone()})
	}
	for k, v := range c.jobRuns {
		s.JobRuns = append(s.JobRuns, CountPoint{jobLabels(k.job, "conclusion", k.conclusion), v})
	}
	for k, h := range c.ttg {
		s.TimeToGreen = append(s.TimeToGreen, HistPoint{baseLabels(k), h.clone()})
	}
	for k, st := range c.red {
		s.Red = append(s.Red, CountPoint{baseLabels(k), b2u(st.red)})
	}
	for k, v := range c.wasted {
		s.Wasted = append(s.Wasted, CountPoint{baseLabels(k.base, "reason", k.reason), v})
	}
	for k, t := range c.runners {
		s.RunnerSeconds = append(s.RunnerSeconds, CountPoint{runnerLabels(k), t.seconds})
		s.RunnerBilled = append(s.RunnerBilled, CountPoint{runnerLabels(k), t.billed})
		s.RunnerCost = append(s.RunnerCost, CountPoint{runnerLabels(k, "currency", CostCurrency), t.cost})
	}
	s.sort()
	return s
}

func jobLabels(k jobKey, extra ...string) []Label {
	return lab(append([]string{"org", k.wf.org, "repo", k.wf.repo, "workflow", k.wf.workflow, "job", k.job, "ref_class", k.wf.ref}, extra...)...)
}
