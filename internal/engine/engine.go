// Package engine joins a source, samples, detectors and the view builder into one call per run.
package engine

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/view"
)

// Engine computes run views; every field but Source may be nil or zero.
// When Source also serves job logs and annotations, DiagTimeout (default 10 s) bounds the failure diagnosis of a view; DefaultBranch must not block.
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

	diags  diagCache
	vtcs   vtcCache
	latest latestSummaries
	detMu  sync.RWMutex
}

const latestCap = 4096

type summaryOf struct {
	findings int
	top      string
	cost     *float64
}

type latestSummaries struct {
	mu    sync.Mutex
	byRun map[model.RunRef]summaryOf
	order []model.RunRef
}

func (l *latestSummaries) put(ref model.RunRef, a model.Analysis, usd *float64) {
	top := ""
	for _, f := range a.Findings {
		if top == "" || model.SeverityRank(f.Severity) > model.SeverityRank(top) {
			top = f.Severity
		}
	}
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
	l.byRun[ref] = summaryOf{findings: len(a.Findings), top: top, cost: usd}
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

// Price is what run cost with the prices of now, nil when it has none.
func (e *Engine) Price(run model.Run, now time.Time) *float64 {
	e.detMu.RLock()
	t := e.Prices
	e.detMu.RUnlock()
	return t.Run(run, now)
}

// View fetches history and samples for run, runs every detector and builds the RunView.
// A failing source is recorded in Coverage.Skipped and passed to OnSourceError; View fails only when ctx ends.
func (e *Engine) View(ctx context.Context, run model.Run) (model.RunView, error) {
	ds, raw := e.detection()
	cfg := detect.Resolve(raw)
	in := model.Input{Run: run, Now: e.now(), Config: cfg}
	var notes []model.Skipped
	if e.Source != nil {
		h, err := e.Source.History(ctx, run, cfg.HistoryRuns)
		var partial *model.PartialError
		switch {
		case errors.As(err, &partial):
			notes = append(notes, model.Skipped{ID: "history", Reason: partial.Reason})
		case err != nil:
			notes = append(notes, model.Skipped{ID: "history", Reason: "history unavailable"})
			e.sourceError("history", err)
		}
		in.History = h
	}
	if e.Samples != nil {
		s, err := e.Samples.Samples(ctx, run)
		if err != nil {
			notes = append(notes, model.Skipped{ID: "samples", Reason: "samples unavailable"})
			e.sourceError("samples", err)
		}
		in.Samples = s
	}
	if err := ctx.Err(); err != nil {
		return model.RunView{}, err
	}
	in.Diagnosis = e.diagnosis(ctx, run, in.History)
	in.VTC = e.vtcRecords(ctx, run)
	ain := in
	ain.Diagnosis = withInferredDelivery(in.Diagnosis, run, in.Now)
	analysis := detect.Analyze(ain, ds)
	analysis.Config = cfg.Digest
	analysis.Coverage.Skipped = append(analysis.Coverage.Skipped, notes...)
	if e.Store != nil {
		if err := e.Store.PutAnalysis(ctx, analysis); err != nil {
			analysis.Coverage.Skipped = append(analysis.Coverage.Skipped, model.Skipped{ID: "store", Reason: "analysis not persisted"})
			e.sourceError("store", err)
		}
	}
	e.latest.put(run.RunRef, analysis, e.Price(run, e.now()))
	rv := view.Build(in, analysis.Findings)
	rv.Analysis = analysis
	rv.Diagnosis = in.Diagnosis
	return rv, nil
}

// Summary builds the runs-list row of run without fetching anything; CostUSD is priced from the jobs of run, else from the latest view.
// Findings and TopSeverity come from the latest analysis View computed for the same run, and stay zero before that.
func (e *Engine) Summary(run model.Run) model.RunSummary {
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
		JobsTotal:  len(run.Jobs),
	}
	now := e.now()
	s.DurationS = math.Max(0, detect.RunEnd(run, now).Sub(detect.RunStart(run)).Seconds())
	for _, j := range run.Jobs {
		if j.Status == model.StatusCompleted {
			s.JobsDone++
		}
	}
	s.QueueS = firstStartWait(run)
	if v, ok := e.latest.get(run.RunRef); ok {
		s.Findings, s.TopSeverity, s.CostUSD = v.findings, v.top, v.cost
	}
	if len(run.Jobs) > 0 {
		s.CostUSD = e.Price(run, now)
	}
	return s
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
	for _, j := range run.Jobs {
		if j.StartedAt != nil && (first.IsZero() || j.StartedAt.Before(first)) {
			first = *j.StartedAt
		}
	}
	if first.IsZero() || start.IsZero() {
		return 0
	}
	return math.Max(0, first.Sub(start).Seconds())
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
