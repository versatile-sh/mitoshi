// Package export ships the CI data of completed runs to the observability stack: Prometheus text and OTLP over HTTP.
// Everything is opt-in, never blocks the analysis that raised it, and keeps metric labels free of run ids and of unbounded job names.
package export

import (
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Metric names, shared by the Prometheus and OTLP outputs.
const (
	MetricRuns          = "mitoshi_ci_runs_total"
	MetricDuration      = "mitoshi_ci_run_duration_seconds"
	MetricQueue         = "mitoshi_ci_run_queue_seconds"
	MetricFlaky         = "mitoshi_ci_flaky_reruns_total"
	MetricFlakyPRs      = "mitoshi_ci_flaky_prs_total"
	MetricCost          = "mitoshi_ci_cost_minor_units_total"
	MetricFindings      = "mitoshi_ci_findings_total"
	MetricRate          = "mitoshi_ci_rate_limit_remaining"
	MetricDropped       = "mitoshi_ci_series_dropped_total"
	MetricJobDuration   = "mitoshi_ci_job_duration_seconds"
	MetricJobRuns       = "mitoshi_ci_job_runs_total"
	MetricTimeToGreen   = "mitoshi_ci_time_to_green_seconds"
	MetricDefaultRed    = "mitoshi_ci_default_branch_red"
	MetricWasted        = "mitoshi_ci_wasted_runner_seconds_total"
	MetricRunnerSeconds = "mitoshi_ci_runner_seconds_total"
	MetricRunnerBilled  = "mitoshi_ci_runner_billed_minutes_total"
	MetricRunnerCost    = "mitoshi_ci_runner_cost_minor_units_total"
	MetricInFlight      = "mitoshi_ci_runs_in_flight"
	MetricExportStart   = "mitoshi_ci_export_start_timestamp_seconds"
	MetricLastRun       = "mitoshi_ci_last_run_timestamp_seconds"
	CostCurrency        = "USD"
	maxSeries           = 10000
	unknownLabel        = "unknown"
	otherConclusion     = "other"
	otherJob            = "other"
	maxJobLabels        = 12
	maxJobLabelLen      = 64
	wasteCancelled      = "cancelled"
	wasteRerun          = "rerun"
	stateQueued         = "queued"
	stateRunning        = "running"
	flakyPRMemory       = 4096
)

// DurationBounds, QueueBounds and TimeToGreenBounds are the histogram bucket upper bounds in seconds.
var (
	DurationBounds    = []float64{15, 30, 45, 60, 90, 120, 180, 240, 300, 420, 600, 900, 1200, 1800, 2700, 3600, 5400, 7200, 14400}
	QueueBounds       = []float64{1, 2, 5, 10, 20, 30, 45, 60, 90, 120, 180, 300, 600, 900, 1800}
	TimeToGreenBounds = []float64{60, 300, 900, 1800, 3600, 7200, 14400, 28800, 86400, 259200, 604800}
)

var conclusions = map[string]bool{
	string(model.ConclusionSuccess):   true,
	string(model.ConclusionFailure):   true,
	string(model.ConclusionCancelled): true,
	string(model.ConclusionSkipped):   true,
	string(model.ConclusionTimedOut):  true,
	string(model.ConclusionNeutral):   true,
}

type baseKey struct{ org, repo, workflow string }

type repoKey struct{ org, repo string }

type wfKey struct{ org, repo, workflow, ref string }

func (k wfKey) base() baseKey { return baseKey{k.org, k.repo, k.workflow} }

type runsKey struct {
	wf         wfKey
	conclusion string
}

type jobKey struct {
	wf  wfKey
	job string
}

type jobRunsKey struct {
	job        jobKey
	conclusion string
}

type wasteKey struct {
	base   baseKey
	reason string
}

type runnerKey struct{ org, repo, runner, os string }

type findKey struct{ org, repo, rule, severity string }

type runnerTotals struct{ seconds, billed, cost uint64 }

type redState struct {
	red    bool
	since  time.Time
	lastAt time.Time
}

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
	mu          sync.Mutex
	runs        map[runsKey]uint64
	duration    map[wfKey]*Hist
	queue       map[wfKey]*Hist
	flaky       map[wfKey]uint64
	cost        map[wfKey]int64
	findings    map[findKey]uint64
	jobDuration map[jobKey]*Hist
	jobRuns     map[jobRunsKey]uint64
	ttg         map[baseKey]*Hist
	red         map[baseKey]*redState
	flakyPRs    map[repoKey]uint64
	wasted      map[wasteKey]uint64
	runners     map[runnerKey]*runnerTotals
	jobNames    map[baseKey]map[string]struct{}
	prSeen      map[string]struct{}
	prOrder     []string
	dropped     uint64
	since       time.Time
	lastRun     time.Time
	branchOf    func(repo string) string
	prices      cost.Table
}

// NewCI returns an empty aggregate whose series start counting at since.
func NewCI(since time.Time) *CI {
	return &CI{
		runs: map[runsKey]uint64{}, duration: map[wfKey]*Hist{}, queue: map[wfKey]*Hist{},
		flaky: map[wfKey]uint64{}, cost: map[wfKey]int64{}, findings: map[findKey]uint64{},
		jobDuration: map[jobKey]*Hist{}, jobRuns: map[jobRunsKey]uint64{}, ttg: map[baseKey]*Hist{},
		red: map[baseKey]*redState{}, flakyPRs: map[repoKey]uint64{}, wasted: map[wasteKey]uint64{},
		runners: map[runnerKey]*runnerTotals{}, jobNames: map[baseKey]map[string]struct{}{},
		prSeen: map[string]struct{}{}, since: since,
	}
}

// SetDefaultBranch installs the lookup that names the default branch of a repository for the ref class; it must never block.
func (c *CI) SetDefaultBranch(f func(repo string) string) {
	c.mu.Lock()
	c.branchOf = f
	c.mu.Unlock()
}

// SetPrices installs the price table that prices the runner minutes of each runner class.
func (c *CI) SetPrices(t cost.Table) {
	c.mu.Lock()
	c.prices = t
	c.mu.Unlock()
}

func (c *CI) size() int {
	return len(c.runs) + len(c.duration) + len(c.queue) + len(c.flaky) + len(c.cost) + len(c.findings) +
		len(c.jobDuration) + len(c.jobRuns) + len(c.ttg) + len(c.red) + len(c.flakyPRs) + len(c.wasted) + len(c.runners)
}

func minorUnits(usd float64) int64 { return int64(math.Round(usd * 100)) }

func seconds(v float64) uint64 { return uint64(math.Round(math.Max(0, v))) }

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
	for _, j := range v.Ran() {
		if j.StartedAt == nil {
			continue
		}
		if !ok || j.QueueS < best {
			best, ok = j.QueueS, true
		}
	}
	return best, ok
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func (c *CI) jobLabel(base baseKey, j model.Job) string {
	name := label(cut(model.JobKey(j), maxJobLabelLen))
	names := c.jobNames[base]
	if _, ok := names[name]; ok {
		return name
	}
	if len(names) >= maxJobLabels || c.size() >= maxSeries {
		return otherJob
	}
	if names == nil {
		names = map[string]struct{}{}
		c.jobNames[base] = names
	}
	names[name] = struct{}{}
	return name
}

// Observe records one completed run; costUSD is its price in dollars, nil when unpriced.
func (c *CI) Observe(v model.RunView, costUSD *float64) {
	r := v.Run
	org, repo := splitRepo(r.Repo)
	dur := math.Max(0, detect.RunEnd(r, v.At).Sub(detect.RunStart(r)).Seconds())
	q, hasQ := queueSeconds(v)
	end := completedAt(r)
	c.mu.Lock()
	defer c.mu.Unlock()
	def := ""
	if c.branchOf != nil {
		def = c.branchOf(r.Repo)
	}
	ref := model.RefClassOf(r, def)
	wf := wfKey{org, repo, label(r.Workflow), ref}
	rk := runsKey{wf, conclusionLabel(r.Conclusion)}
	if admit(c, c.runs, rk) {
		c.runs[rk]++
	}
	if h, ok := hist(c, c.duration, wf, DurationBounds); ok {
		h.observe(dur)
	}
	if hasQ {
		if h, ok := hist(c, c.queue, wf, QueueBounds); ok {
			h.observe(math.Max(0, q))
		}
	}
	rerunPassed := r.Attempt > 1 && r.Conclusion == model.ConclusionSuccess
	if rerunPassed && admit(c, c.flaky, wf) {
		c.flaky[wf]++
	}
	if rerunPassed && ref == model.RefPR {
		c.noteFlakyPR(repoKey{org, repo}, r.Branch)
	}
	if costUSD != nil && *costUSD > 0 && admit(c, c.cost, wf) {
		c.cost[wf] += minorUnits(*costUSD)
	}
	if end.After(c.lastRun) {
		c.lastRun = end
	}
	c.observeJobs(wf, v)
	c.observeWaste(wf.base(), v)
	c.observeRunners(org, repo, v)
	if ref == model.RefDefault {
		c.trackRecovery(wf.base(), r.Conclusion, end)
	}
	for _, f := range v.Analysis.Findings {
		fk := findKey{org, repo, label(f.Detector), label(f.Severity)}
		if admit(c, c.findings, fk) {
			c.findings[fk]++
		}
	}
}

func (c *CI) observeJobs(wf wfKey, v model.RunView) {
	base := wf.base()
	for _, jv := range v.Ran() {
		if jv.Status != model.StatusCompleted {
			continue
		}
		jk := jobKey{wf, c.jobLabel(base, jv.Job)}
		if jv.StartedAt != nil && jv.Conclusion != model.ConclusionSkipped {
			if h, ok := hist(c, c.jobDuration, jk, DurationBounds); ok {
				h.observe(math.Max(0, jv.DurationS))
			}
		}
		rk := jobRunsKey{jk, conclusionLabel(jv.Conclusion)}
		if admit(c, c.jobRuns, rk) {
			c.jobRuns[rk]++
		}
	}
}

func (c *CI) observeWaste(base baseKey, v model.RunView) {
	var all, cancelled float64
	for _, jv := range v.Ran() {
		if jv.StartedAt == nil {
			continue
		}
		all += jv.DurationS
		if jv.Conclusion == model.ConclusionCancelled {
			cancelled += jv.DurationS
		}
	}
	if v.Run.Attempt > 1 {
		c.addWaste(base, wasteRerun, all)
	}
	c.addWaste(base, wasteCancelled, cancelled)
}

func (c *CI) addWaste(base baseKey, reason string, secs float64) {
	n := seconds(secs)
	if n == 0 {
		return
	}
	k := wasteKey{base, reason}
	if admit(c, c.wasted, k) {
		c.wasted[k] += n
	}
}

func (c *CI) observeRunners(org, repo string, v model.RunView) {
	for _, jv := range v.Ran() {
		if jv.StartedAt == nil || jv.Conclusion == model.ConclusionSkipped {
			continue
		}
		k := runnerKey{org, repo, cost.Class(jv.Job), model.JobOS(jv.Job)}
		if !admit(c, c.runners, k) {
			continue
		}
		t := c.runners[k]
		if t == nil {
			t = &runnerTotals{}
			c.runners[k] = t
		}
		t.seconds += seconds(jv.DurationS)
		t.billed += uint64(max(0, jv.BilledMin))
		t.cost += uint64(max(0, minorUnits(c.prices.Job(jv.Job, v.At))))
	}
}

func (c *CI) trackRecovery(base baseKey, conclusion model.Conclusion, at time.Time) {
	failed := conclusion == model.ConclusionFailure || conclusion == model.ConclusionTimedOut
	if !failed && conclusion != model.ConclusionSuccess {
		return
	}
	st, ok := c.red[base]
	if !ok {
		if c.size() >= maxSeries {
			c.dropped++
			return
		}
		st = &redState{}
		c.red[base] = st
	}
	if at.Before(st.lastAt) {
		return
	}
	st.lastAt = at
	switch {
	case failed && !st.red:
		st.red, st.since = true, at
	case !failed && st.red:
		st.red = false
		if h, ok := hist(c, c.ttg, base, TimeToGreenBounds); ok {
			h.observe(math.Max(0, at.Sub(st.since).Seconds()))
		}
	}
}

func (c *CI) noteFlakyPR(rk repoKey, branch string) {
	key := rk.org + "/" + rk.repo + "|" + branch
	if _, seen := c.prSeen[key]; seen {
		return
	}
	if len(c.prOrder) >= flakyPRMemory {
		delete(c.prSeen, c.prOrder[0])
		c.prOrder = c.prOrder[1:]
	}
	c.prSeen[key] = struct{}{}
	c.prOrder = append(c.prOrder, key)
	if admit(c, c.flakyPRs, rk) {
		c.flakyPRs[rk]++
	}
}

func admit[K comparable, V any](c *CI, m map[K]V, key K) bool {
	if _, has := m[key]; has || c.size() < maxSeries {
		return true
	}
	c.dropped++
	return false
}

func hist[K comparable](c *CI, m map[K]*Hist, k K, bounds []float64) (*Hist, bool) {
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
