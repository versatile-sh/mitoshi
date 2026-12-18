// Package export ships the CI data of completed runs to the observability stack: Prometheus text and OTLP over HTTP.
// Everything is opt-in, never blocks the analysis that raised it, and keeps metric labels free of run and job ids.
package export

import (
	"math"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Metric names, shared by the Prometheus and OTLP outputs.
const (
	MetricRuns      = "mitoshi_ci_runs_total"
	MetricDuration  = "mitoshi_ci_run_duration_seconds"
	MetricQueue     = "mitoshi_ci_run_queue_seconds"
	MetricFlaky     = "mitoshi_ci_flaky_reruns_total"
	MetricCost      = "mitoshi_ci_cost_minor_units_total"
	MetricFindings  = "mitoshi_ci_findings_total"
	MetricRate      = "mitoshi_ci_rate_limit_remaining"
	MetricDropped   = "mitoshi_ci_series_dropped_total"
	CostCurrency    = "USD"
	maxSeries       = 10000
	unknownLabel    = "unknown"
	otherConclusion = "other"
)

// DurationBounds and QueueBounds are the histogram bucket upper bounds in seconds.
var (
	DurationBounds = []float64{15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200}
	QueueBounds    = []float64{1, 5, 10, 30, 60, 120, 300, 600, 1800}
)

var conclusions = map[string]bool{
	string(model.ConclusionSuccess):   true,
	string(model.ConclusionFailure):   true,
	string(model.ConclusionCancelled): true,
	string(model.ConclusionSkipped):   true,
	string(model.ConclusionTimedOut):  true,
	string(model.ConclusionNeutral):   true,
}

type wfKey struct{ org, repo, workflow string }

type runsKey struct {
	wf         wfKey
	conclusion string
}

type findKey struct{ org, repo, rule, severity string }

// Hist is a cumulative histogram: Counts holds one non-cumulative count per bound plus the overflow bucket.
type Hist struct {
	Bounds []float64
	Counts []uint64
	Sum    float64
	Count  uint64
}

func newHist(bounds []float64) *Hist {
	return &Hist{Bounds: bounds, Counts: make([]uint64, len(bounds)+1)}
}

func (h *Hist) observe(v float64) {
	i := 0
	for i < len(h.Bounds) && v > h.Bounds[i] {
		i++
	}
	h.Counts[i]++
	h.Sum += v
	h.Count++
}

func (h *Hist) clone() *Hist {
	c := *h
	c.Counts = append([]uint64(nil), h.Counts...)
	return &c
}

// CI aggregates the completed runs into low-cardinality series; its zero value is not usable, call NewCI.
type CI struct {
	mu       sync.Mutex
	runs     map[runsKey]uint64
	duration map[wfKey]*Hist
	queue    map[wfKey]*Hist
	flaky    map[wfKey]uint64
	cost     map[wfKey]int64
	findings map[findKey]uint64
	dropped  uint64
	since    time.Time
}

// NewCI returns an empty aggregate whose series start counting at since.
func NewCI(since time.Time) *CI {
	return &CI{
		runs: map[runsKey]uint64{}, duration: map[wfKey]*Hist{}, queue: map[wfKey]*Hist{},
		flaky: map[wfKey]uint64{}, cost: map[wfKey]int64{}, findings: map[findKey]uint64{}, since: since,
	}
}

func (c *CI) size() int {
	return len(c.runs) + len(c.duration) + len(c.queue) + len(c.flaky) + len(c.cost) + len(c.findings)
}

func minorUnits(usd float64) int64 { return int64(math.Round(usd * 100)) }

func splitRepo(repo string) (org, name string) {
	org, name, ok := strings.Cut(repo, "/")
	if !ok || org == "" || name == "" {
		return unknownLabel, repo
	}
	return org, name
}

func label(s string) string {
	if s == "" {
		return unknownLabel
	}
	return s
}

func conclusionLabel(c model.Conclusion) string {
	switch {
	case c == "":
		return unknownLabel
	case conclusions[string(c)]:
		return string(c)
	}
	return otherConclusion
}

func queueSeconds(v model.RunView) (float64, bool) {
	best, ok := 0.0, false
	for _, j := range v.Jobs {
		if j.StartedAt == nil {
			continue
		}
		if !ok || j.QueueS < best {
			best, ok = j.QueueS, true
		}
	}
	return best, ok
}

// Observe records one completed run; costUSD is its price in dollars, nil when unpriced.
func (c *CI) Observe(v model.RunView, costUSD *float64) {
	org, repo := splitRepo(v.Run.Repo)
	wf := wfKey{org, repo, label(v.Run.Workflow)}
	dur := math.Max(0, detect.RunEnd(v.Run, v.At).Sub(detect.RunStart(v.Run)).Seconds())
	q, hasQ := queueSeconds(v)
	c.mu.Lock()
	defer c.mu.Unlock()
	rk := runsKey{wf, conclusionLabel(v.Run.Conclusion)}
	if admit(c, c.runs, rk) {
		c.runs[rk]++
	}
	if h, ok := c.hist(c.duration, wf, DurationBounds); ok {
		h.observe(dur)
	}
	if hasQ {
		if h, ok := c.hist(c.queue, wf, QueueBounds); ok {
			h.observe(math.Max(0, q))
		}
	}
	if v.Run.Attempt > 1 && v.Run.Conclusion == model.ConclusionSuccess && admit(c, c.flaky, wf) {
		c.flaky[wf]++
	}
	if costUSD != nil && *costUSD > 0 && admit(c, c.cost, wf) {
		c.cost[wf] += minorUnits(*costUSD)
	}
	for _, f := range v.Analysis.Findings {
		fk := findKey{org, repo, label(f.Detector), label(f.Severity)}
		if admit(c, c.findings, fk) {
			c.findings[fk]++
		}
	}
}

func admit[K comparable, V any](c *CI, m map[K]V, key K) bool {
	if _, has := m[key]; has || c.size() < maxSeries {
		return true
	}
	c.dropped++
	return false
}

func (c *CI) hist(m map[wfKey]*Hist, k wfKey, bounds []float64) (*Hist, bool) {
	if h, ok := m[k]; ok {
		return h, true
	}
	if c.size() >= maxSeries {
		c.dropped++
		return nil, false
	}
	h := newHist(bounds)
	m[k] = h
	return h, true
}

// Snapshot is a consistent copy of the aggregate.
type Snapshot struct {
	Since    time.Time
	Runs     []RunsPoint
	Duration []HistPoint
	Queue    []HistPoint
	Flaky    []CountPoint
	Cost     []CountPoint
	Findings []FindingPoint
	Dropped  uint64
}

// RunsPoint is one runs_total series.
type RunsPoint struct {
	Org, Repo, Workflow, Conclusion string
	Value                           uint64
}

// CountPoint is one counter series labelled by org, repo and workflow.
type CountPoint struct {
	Org, Repo, Workflow string
	Value               uint64
}

// HistPoint is one histogram series labelled by org, repo and workflow.
type HistPoint struct {
	Org, Repo, Workflow string
	Hist                *Hist
}

// FindingPoint is one findings_total series.
type FindingPoint struct {
	Org, Repo, Rule, Severity string
	Value                     uint64
}

// Snapshot copies the aggregate, every list sorted by its labels.
func (c *CI) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := Snapshot{Since: c.since, Dropped: c.dropped}
	for k, v := range c.runs {
		s.Runs = append(s.Runs, RunsPoint{k.wf.org, k.wf.repo, k.wf.workflow, k.conclusion, v})
	}
	for k, h := range c.duration {
		s.Duration = append(s.Duration, HistPoint{k.org, k.repo, k.workflow, h.clone()})
	}
	for k, h := range c.queue {
		s.Queue = append(s.Queue, HistPoint{k.org, k.repo, k.workflow, h.clone()})
	}
	for k, v := range c.flaky {
		s.Flaky = append(s.Flaky, CountPoint{k.org, k.repo, k.workflow, v})
	}
	for k, v := range c.cost {
		s.Cost = append(s.Cost, CountPoint{k.org, k.repo, k.workflow, uint64(v)})
	}
	for k, v := range c.findings {
		s.Findings = append(s.Findings, FindingPoint{k.org, k.repo, k.rule, k.severity, v})
	}
	s.sort()
	return s
}
