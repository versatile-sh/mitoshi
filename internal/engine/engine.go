// Package engine joins a source, samples, detectors and the view builder into one call per run.
package engine

import (
	"context"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/view"
)

// Engine computes run views; every field but Source may be nil or zero. DefaultBranch must not block.
// DiagTimeout (default 10 s) bounds the failure diagnosis of a view; with AllAttempts a view also reads the attempts before its run, for what the whole run cost.
type Engine struct {
	Source        model.Source
	Samples       model.SampleSource
	Detectors     []model.Detector
	Store         model.Store
	Config        model.Config
	Now           func() time.Time
	DiagTimeout   time.Duration
	Prices        cost.Table
	OnReconfigure func()
	OnSourceError func(source string, err error)
	DefaultBranch func(repo string) string
	AllAttempts   bool

	diags  diagCache
	vtcs   vtcCache
	latest latestSummaries
	detMu  sync.RWMutex
}

const latestCap = 4096

type summaryOf struct {
	findings int
	top      string
	bill     []cost.Billed
	before   []cost.Billed
}

type latestSummaries struct {
	mu    sync.Mutex
	byRun map[model.RunRef]summaryOf
	order []model.RunRef
}

// Worst is the severity of the most severe of the findings, empty when there is none.
func Worst(findings []model.Finding) string {
	top := ""
	for _, f := range findings {
		if top == "" || model.SeverityRank(f.Severity) > model.SeverityRank(top) {
			top = f.Severity
		}
	}
	return top
}

func (l *latestSummaries) put(ref model.RunRef, a model.Analysis, bill, before []cost.Billed) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byRun == nil {
		l.byRun = map[model.RunRef]summaryOf{}
	}
	if _, ok := l.byRun[ref]; !ok {
		if len(l.order) >= latestCap {
			delete(l.byRun, l.order[0])
			l.order = l.order[1:]
		}
		l.order = append(l.order, ref)
	}
	l.byRun[ref] = summaryOf{findings: len(a.Findings), top: Worst(a.Findings), bill: bill, before: before}
}

func (l *latestSummaries) get(ref model.RunRef) (summaryOf, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.byRun[ref]
	return v, ok
}

func (e *Engine) sourceError(source string, err error) {
	if e.OnSourceError != nil {
		e.OnSourceError(source, err)
	}
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) detection() ([]model.Detector, model.Config) {
	e.detMu.RLock()
	defer e.detMu.RUnlock()
	if e.Detectors != nil {
		return e.Detectors, e.Config
	}
	return detect.All(), e.Config
}

// Reconfigure swaps the detectors and the thresholds used by the next View and calls OnReconfigure; it is safe while views are being built.
func (e *Engine) Reconfigure(ds []model.Detector, cfg model.Config) {
	e.detMu.Lock()
	e.Detectors, e.Config = ds, cfg
	notify := e.OnReconfigure
	e.detMu.Unlock()
	if notify != nil {
		notify()
	}
}

// SetPrices replaces the runner prices of the next View and Summary; it is safe while views are being built.
func (e *Engine) SetPrices(t cost.Table) {
	e.detMu.Lock()
	e.Prices = t
	e.detMu.Unlock()
}

// ConfigDigest names the configuration of the next View, as its Analysis will say.
func (e *Engine) ConfigDigest() string {
	e.detMu.RLock()
	defer e.detMu.RUnlock()
	return e.Config.Digest
}

// Price is what the jobs of this attempt of run cost with the prices of now, nil when it has none.
func (e *Engine) Price(run model.Run, now time.Time) *float64 {
	return e.PriceOf(cost.BillOf(run.Ran(), now))
}

// PriceOf is what a bill comes to with the prices of now, nil when nothing was billed.
func (e *Engine) PriceOf(bill []cost.Billed) *float64 {
	e.detMu.RLock()
	t := e.Prices
	e.detMu.RUnlock()
	return t.Of(bill)
}

// Bill is what the jobs of this attempt of run are billed for, and what those of the attempts before it were as far as they are known.
// What run does not say of them comes from its latest View.
func (e *Engine) Bill(run model.Run) (own, before []cost.Billed) {
	now := e.now()
	own, before = cost.BillOf(run.Ran(), now), cost.BillOf(jobsBefore(run), now)
	if v, ok := e.latest.get(run.RunRef); ok {
		before = cost.Fuller(before, v.before)
		if len(run.Jobs) == 0 {
			own = v.bill
		}
	}
	return own, before
}

// Analysed reports whether the latest analysis of ref is known, so that Summary has its findings.
func (e *Engine) Analysed(ref model.RunRef) bool {
	_, ok := e.latest.get(ref)
	return ok
}

// View reads what it needs beside run at the same time, runs every detector and builds the RunView.
// A failing source is recorded in Coverage.Skipped and passed to OnSourceError, one whose time was over makes the view Late; View fails only when ctx ends.
func (e *Engine) View(ctx context.Context, run model.Run) (model.RunView, error) {
	ds, raw := e.detection()
	cfg := detect.Resolve(raw)
	in := model.Input{Run: run, Now: e.now(), Config: cfg}
	got := e.read(ctx, run, cfg.HistoryRuns)
	in.History, in.Samples, in.VTC = got.history, got.samples, got.vtc
	notes, late := e.missing(got)
	if err := ctx.Err(); err != nil {
		return model.RunView{}, err
	}
	in.Diagnosis = e.withQuarantine(ctx, run.Repo, e.diagnosis(run, got.history, got.failed))
	ain := in
	ain.Diagnosis = withInferredDelivery(in.Diagnosis, run, in.Now)
	analysis := detect.Analyze(ain, ds)
	analysis.Config = cfg.Digest
	known := run
	known.Earlier = got.earlier
	before := cost.BillOf(jobsBefore(known), in.Now)
	if run.Attempt > 1 && len(got.earlier) == run.Attempt-1 {
		analysis.Totals.EarlierUSD = e.PriceOf(before)
	}
	analysis.Coverage.Skipped = append(analysis.Coverage.Skipped, notes...)
	if e.Store != nil {
		if err := e.Store.PutAnalysis(ctx, analysis); err != nil {
			analysis.Coverage.Skipped = append(analysis.Coverage.Skipped, model.Skipped{ID: "store", Reason: "what was found could not be saved"})
			e.sourceError("store", err)
		}
	}
	e.latest.put(run.RunRef, analysis, cost.BillOf(run.Ran(), e.now()), before)
	rv := view.Build(in, analysis.Findings)
	rv.Analysis = analysis
	rv.Diagnosis = in.Diagnosis
	rv.Late = late
	return rv, nil
}

// Summary builds the runs-list row of run without fetching anything: its times and jobs are those of the attempt, CostUSD is what all attempts cost that are known.
// Findings, TopSeverity and the cost of a run without jobs come from the latest View of the same attempt.
func (e *Engine) Summary(run model.Run) model.RunSummary {
	ran := run.Ran()
	s := model.RunSummary{
		RunRef:     run.RunRef,
		Number:     run.Number,
		Workflow:   run.Workflow,
		Branch:     run.Branch,
		SHA:        run.SHA,
		Event:      run.Event,
		RefClass:   e.refClass(run),
		Title:      run.Title,
		Actor:      run.Actor,
		URL:        run.URL,
		Status:     run.Status,
		Conclusion: run.Conclusion,
		CreatedAt:  run.CreatedAt,
		JobsTotal:  len(ran),
	}
	now, start := e.now(), detect.RunStart(run)
	s.DurationS = math.Max(0, detect.RunEnd(run, now).Sub(start).Seconds())
	if run.Attempt > 1 {
		s.StartedAt = start
	}
	for _, j := range ran {
		if j.Status == model.StatusCompleted {
			s.JobsDone++
		}
	}
	s.QueueS = firstStartWait(run)
	if v, ok := e.latest.get(run.RunRef); ok {
		s.Findings, s.TopSeverity = v.findings, v.top
	}
	if len(run.Jobs) > 0 {
		s.MaxQueueS = longestWait(run, now)
	}
	bill, before := e.Bill(run)
	s.CostUSD = e.PriceOf(slices.Concat(before, bill))
	return s
}

func jobsBefore(run model.Run) []model.Job {
	attempts := run.Attempts()
	var out []model.Job
	for _, a := range attempts[:len(attempts)-1] {
		out = append(out, a.Jobs...)
	}
	return out
}

func (e *Engine) refClass(run model.Run) string {
	def := ""
	if e.DefaultBranch != nil {
		def = e.DefaultBranch(run.Repo)
	}
	return model.RefClassOf(run, def)
}

// New returns an engine with every built-in detector and the default configuration.
func New(src model.Source, samples model.SampleSource) *Engine {
	return &Engine{Source: src, Samples: samples, Detectors: detect.All(), Config: detect.DefaultConfig(), Now: time.Now}
}

func firstStartWait(run model.Run) float64 {
	start := detect.RunStart(run)
	var first time.Time
	for _, j := range run.Ran() {
		if j.StartedAt != nil && (first.IsZero() || j.StartedAt.Before(first)) {
			first = *j.StartedAt
		}
	}
	if first.IsZero() || start.IsZero() {
		return 0
	}
	return math.Max(0, first.Sub(start).Seconds())
}

func longestWait(run model.Run, now time.Time) *float64 {
	longest := 0.0
	for _, j := range run.Ran() {
		longest = math.Max(longest, detect.QueueS(j, now))
	}
	return &longest
}

func withInferredDelivery(d *model.Diagnosis, run model.Run, now time.Time) *model.Diagnosis {
	issues := diag.Inferred(run, nil, now, false)
	if len(issues) == 0 {
		return d
	}
	out := model.Diagnosis{Failures: []model.Failure{}, Annotations: []model.Annotation{}}
	if d != nil {
		out.Failures, out.Annotations = d.Failures, d.Annotations
		out.Delivery = append(out.Delivery, d.Delivery...)
	}
	out.Delivery = append(out.Delivery, issues...)
	return &out
}
