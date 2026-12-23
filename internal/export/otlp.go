package export

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Scope is the OTLP instrumentation scope name.
const Scope = "mitoshi"

type anyValue struct {
	String *string  `json:"stringValue,omitempty"`
	Int    *string  `json:"intValue,omitempty"`
	Double *float64 `json:"doubleValue,omitempty"`
	Bool   *bool    `json:"boolValue,omitempty"`
}

type keyValue struct {
	Key   string   `json:"key"`
	Value anyValue `json:"value"`
}

func str(k, v string) keyValue { return keyValue{k, anyValue{String: &v}} }
func num(k string, v int64) keyValue {
	s := strconv.FormatInt(v, 10)
	return keyValue{k, anyValue{Int: &s}}
}
func dbl(k string, v float64) keyValue { return keyValue{k, anyValue{Double: &v}} }

type spanEvent struct {
	Time       string     `json:"timeUnixNano"`
	Name       string     `json:"name"`
	Attributes []keyValue `json:"attributes,omitempty"`
}

type spanStatus struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
}

// Span is one OTLP/JSON span.
type Span struct {
	TraceID      string      `json:"traceId"`
	SpanID       string      `json:"spanId"`
	ParentSpanID string      `json:"parentSpanId,omitempty"`
	Name         string      `json:"name"`
	Kind         int         `json:"kind"`
	Start        string      `json:"startTimeUnixNano"`
	End          string      `json:"endTimeUnixNano"`
	Attributes   []keyValue  `json:"attributes,omitempty"`
	Events       []spanEvent `json:"events,omitempty"`
	Status       spanStatus  `json:"status"`
}

const (
	spanKindInternal = 1
	statusOK         = 1
	statusError      = 2
)

func hexID(n int, parts ...string) string {
	sum := sha256.Sum256([]byte("mitoshi|" + strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])[:n]
}

func nano(t time.Time) string { return strconv.FormatInt(t.UnixNano(), 10) }

func statusOf(c model.Conclusion) spanStatus {
	switch c {
	case model.ConclusionFailure, model.ConclusionTimedOut:
		return spanStatus{Code: statusError, Message: string(c)}
	case "":
		return spanStatus{}
	}
	return spanStatus{Code: statusOK}
}

func pick(t *time.Time, fallback time.Time) time.Time {
	if t != nil {
		return *t
	}
	return fallback
}

func footprintAttrs(prefix string, f *model.Footprint) []keyValue {
	if f == nil || f.Samples == 0 {
		return nil
	}
	return []keyValue{
		num(prefix+".samples", int64(f.Samples)),
		dbl(prefix+".cpu.avg_pct", f.CPUAvg),
		dbl(prefix+".cpu.p95_pct", f.CPUP95),
		dbl(prefix+".memory.peak_pct", f.MemPeakPct),
		num(prefix+".memory.peak_bytes", int64(f.MemPeak)),
		dbl(prefix+".iowait.avg_pct", f.IOWaitAvg),
	}
}

// Spans converts a completed attempt of a run into its trace: one run span, one span per job that ran in it and one per started step.
// Span ids derive from the run identity, so a retried delivery carries the same ids. costUSD may be nil.
func Spans(v model.RunView, costUSD *float64) []Span {
	r := v.Run
	trace := hexID(32, r.Repo, strconv.FormatInt(r.ID, 10), strconv.Itoa(r.Attempt))
	runID := hexID(16, trace, "run")
	start, end := detect.RunStart(r), detect.RunEnd(r, v.At)
	if end.Before(start) {
		end = start
	}
	attrs := []keyValue{
		str("cicd.pipeline.name", r.Workflow),
		num("cicd.pipeline.run.id", r.ID),
		num("cicd.pipeline.run.attempt", int64(r.Attempt)),
		str("cicd.pipeline.result", string(r.Conclusion)),
		str("vcs.repository.name", r.Repo),
		str("vcs.ref.head.name", r.Branch),
		str("mitoshi.run.event", r.Event),
		str("mitoshi.run.url", r.URL),
	}
	if !v.Analysis.Unread() {
		attrs = append(attrs, num("mitoshi.findings.count", int64(len(v.Analysis.Findings))))
	}
	if q, ok := queueSeconds(v); ok {
		attrs = append(attrs, dbl("mitoshi.queue.seconds", q))
	}
	if costUSD != nil {
		attrs = append(attrs, num("mitoshi.cost.minor_units", minorUnits(*costUSD)), str("mitoshi.cost.currency", CostCurrency))
	}
	root := Span{
		TraceID: trace, SpanID: runID, Name: r.Workflow, Kind: spanKindInternal,
		Start: nano(start), End: nano(end), Attributes: attrs, Status: statusOf(r.Conclusion),
	}
	for _, f := range v.Analysis.Findings {
		said := []keyValue{
			str("mitoshi.finding.rule", f.Detector), str("mitoshi.finding.severity", f.Severity),
			str("mitoshi.finding.title", f.Title), str("mitoshi.finding.target", f.Target),
		}
		if f.Happened != "" {
			said = append(said, str("mitoshi.finding.happened", f.Happened))
		}
		root.Events = append(root.Events, spanEvent{Time: nano(end), Name: "finding", Attributes: said})
	}
	out := []Span{root}
	for _, j := range v.Ran() {
		js := pick(j.StartedAt, j.CreatedAt)
		je := pick(j.CompletedAt, js)
		jid := hexID(16, trace, "job", strconv.FormatInt(j.ID, 10))
		ja := []keyValue{
			num("mitoshi.job.id", j.ID),
			str("cicd.worker.name", j.RunnerName),
			str("cicd.worker.group", j.RunnerGroup),
			str("os.type", j.OS),
			str("mitoshi.job.labels", strings.Join(j.Labels, ",")),
			str("cicd.pipeline.task.run.result", string(j.Conclusion)),
			dbl("mitoshi.queue.seconds", j.QueueS),
			num("mitoshi.billed.minutes", int64(j.BilledMin)),
		}
		ja = append(ja, footprintAttrs("mitoshi.runner", j.Footprint)...)
		out = append(out, Span{
			TraceID: trace, SpanID: jid, ParentSpanID: runID, Name: j.Name, Kind: spanKindInternal,
			Start: nano(js), End: nano(je), Attributes: ja, Status: statusOf(j.Conclusion),
		})
		for _, st := range j.StepViews {
			if st.StartedAt == nil {
				continue
			}
			ss := *st.StartedAt
			se := pick(st.CompletedAt, ss)
			sa := []keyValue{
				num("mitoshi.step.number", int64(st.Number)),
				str("cicd.pipeline.task.run.result", string(st.Conclusion)),
				str("cicd.worker.name", j.RunnerName),
				str("mitoshi.step.kind", st.Kind),
			}
			sa = append(sa, footprintAttrs("mitoshi.runner", st.Footprint)...)
			out = append(out, Span{
				TraceID: trace, SpanID: hexID(16, trace, "step", strconv.FormatInt(j.ID, 10), strconv.Itoa(st.Number)),
				ParentSpanID: jid, Name: st.Name, Kind: spanKindInternal,
				Start: nano(ss), End: nano(se), Attributes: sa, Status: statusOf(st.Conclusion),
			})
		}
	}
	return out
}

type resource struct {
	Attributes []keyValue `json:"attributes"`
}

type scope struct {
	Name string `json:"name"`
}

type scopeSpans struct {
	Scope scope  `json:"scope"`
	Spans []Span `json:"spans"`
}

type resourceSpans struct {
	Resource   resource     `json:"resource"`
	ScopeSpans []scopeSpans `json:"scopeSpans"`
}

type tracesRequest struct {
	ResourceSpans []resourceSpans `json:"resourceSpans"`
}

func serviceResource() resource {
	return resource{Attributes: []keyValue{str("service.name", "mitoshi")}}
}

// TracesBody is the OTLP/HTTP JSON body of POST /v1/traces for spans.
func TracesBody(spans []Span) []byte {
	b, _ := json.Marshal(tracesRequest{ResourceSpans: []resourceSpans{{
		Resource: serviceResource(), ScopeSpans: []scopeSpans{{Scope: scope{Scope}, Spans: spans}},
	}}})
	return b
}

type numberPoint struct {
	Attributes []keyValue `json:"attributes"`
	Start      string     `json:"startTimeUnixNano,omitempty"`
	Time       string     `json:"timeUnixNano"`
	AsInt      string     `json:"asInt"`
}

type histPoint struct {
	Attributes []keyValue `json:"attributes"`
	Start      string     `json:"startTimeUnixNano"`
	Time       string     `json:"timeUnixNano"`
	Count      string     `json:"count"`
	Sum        float64    `json:"sum"`
	Buckets    []string   `json:"bucketCounts"`
	Bounds     []float64  `json:"explicitBounds"`
}

type sumData struct {
	Points      []numberPoint `json:"dataPoints"`
	Temporality int           `json:"aggregationTemporality"`
	Monotonic   bool          `json:"isMonotonic"`
}

type gaugeData struct {
	Points []numberPoint `json:"dataPoints"`
}

type histData struct {
	Points      []histPoint `json:"dataPoints"`
	Temporality int         `json:"aggregationTemporality"`
}

type metric struct {
	Name      string     `json:"name"`
	Unit      string     `json:"unit,omitempty"`
	Sum       *sumData   `json:"sum,omitempty"`
	Gauge     *gaugeData `json:"gauge,omitempty"`
	Histogram *histData  `json:"histogram,omitempty"`
}

type scopeMetrics struct {
	Scope   scope    `json:"scope"`
	Metrics []metric `json:"metrics"`
}

type resourceMetrics struct {
	Resource     resource       `json:"resource"`
	ScopeMetrics []scopeMetrics `json:"scopeMetrics"`
}

type metricsRequest struct {
	ResourceMetrics []resourceMetrics `json:"resourceMetrics"`
}

const temporalityCumulative = 2

func attrsOf(ls []Label) []keyValue {
	out := make([]keyValue, 0, len(ls))
	for _, l := range ls {
		out = append(out, str(l.Name, l.Value))
	}
	return out
}

func counterMetric(name string, pts []numberPoint) metric {
	return metric{Name: name, Sum: &sumData{Points: pts, Temporality: temporalityCumulative, Monotonic: true}}
}

func counterPoints(pts []CountPoint, start, at string) []numberPoint {
	out := make([]numberPoint, 0, len(pts))
	for _, p := range pts {
		out = append(out, numberPoint{attrsOf(p.Labels), start, at, strconv.FormatUint(p.Value, 10)})
	}
	return out
}

func gaugePoints(pts []CountPoint, at string) []numberPoint {
	out := make([]numberPoint, 0, len(pts))
	for _, p := range pts {
		out = append(out, numberPoint{Attributes: attrsOf(p.Labels), Time: at, AsInt: strconv.FormatUint(p.Value, 10)})
	}
	return out
}

func histMetric(name string, pts []HistPoint, start, at string) metric {
	m := metric{Name: name, Unit: "s", Histogram: &histData{Temporality: temporalityCumulative}}
	for _, p := range pts {
		buckets := make([]string, len(p.Hist.Counts))
		for i, c := range p.Hist.Counts {
			buckets[i] = strconv.FormatUint(c, 10)
		}
		m.Histogram.Points = append(m.Histogram.Points, histPoint{
			Attributes: attrsOf(p.Labels), Start: start, Time: at,
			Count: strconv.FormatUint(p.Hist.Count, 10), Sum: p.Hist.Sum, Buckets: buckets, Bounds: p.Hist.Bounds,
		})
	}
	return m
}

func findingPoints(pts []FindingPoint, start, at string) []numberPoint {
	out := make([]numberPoint, 0, len(pts))
	for _, p := range pts {
		out = append(out, numberPoint{[]keyValue{str("org", p.Org), str("repo", p.Repo), str("rule", p.Rule), str("severity", p.Severity)}, start, at, strconv.FormatUint(p.Value, 10)})
	}
	return out
}

func timestampGauge(name string, t time.Time, at string) metric {
	pt := numberPoint{Attributes: []keyValue{}, Time: at, AsInt: strconv.FormatInt(t.Unix(), 10)}
	return metric{Name: name, Unit: "s", Gauge: &gaugeData{Points: []numberPoint{pt}}}
}

// MetricsBody is the OTLP/HTTP JSON body of POST /v1/metrics for a snapshot taken at now; names and labels match the Prometheus output.
func MetricsBody(s Snapshot, rates map[string]int, now time.Time) []byte {
	start, at := nano(s.Since), nano(now)
	ms := []metric{}
	for _, c := range []struct {
		name string
		pts  []numberPoint
	}{
		{MetricRuns, counterPoints(s.Runs, start, at)},
		{MetricFlaky, counterPoints(s.Flaky, start, at)},
		{MetricCost, counterPoints(s.Cost, start, at)},
		{MetricFindings, findingPoints(s.Findings, start, at)},
	} {
		if len(c.pts) > 0 {
			ms = append(ms, counterMetric(c.name, c.pts))
		}
	}
	for _, h := range []metric{histMetric(MetricDuration, s.Duration, start, at), histMetric(MetricQueue, s.Queue, start, at)} {
		if len(h.Histogram.Points) > 0 {
			ms = append(ms, h)
		}
	}
	if len(rates) > 0 {
		var pts []numberPoint
		for _, n := range sortedKeys(rates) {
			pts = append(pts, numberPoint{Attributes: []keyValue{str("identity", n)}, Time: at, AsInt: strconv.Itoa(rates[n])})
		}
		ms = append(ms, metric{Name: MetricRate, Gauge: &gaugeData{Points: pts}})
	}
	for _, c := range []struct {
		name string
		pts  []CountPoint
	}{
		{MetricJobRuns, s.JobRuns},
		{MetricFlakyPRs, s.FlakyPRs},
		{MetricWasted, s.Wasted},
		{MetricRunnerSeconds, s.RunnerSeconds},
		{MetricRunnerBilled, s.RunnerBilled},
		{MetricRunnerCost, s.RunnerCost},
	} {
		if len(c.pts) > 0 {
			ms = append(ms, counterMetric(c.name, counterPoints(c.pts, start, at)))
		}
	}
	for _, h := range []metric{histMetric(MetricJobDuration, s.JobDuration, start, at), histMetric(MetricTimeToGreen, s.TimeToGreen, start, at)} {
		if len(h.Histogram.Points) > 0 {
			ms = append(ms, h)
		}
	}
	for _, g := range []struct {
		name string
		pts  []CountPoint
	}{
		{MetricDefaultRed, s.Red},
		{MetricInFlight, s.InFlight},
	} {
		if len(g.pts) > 0 {
			ms = append(ms, metric{Name: g.name, Gauge: &gaugeData{Points: gaugePoints(g.pts, at)}})
		}
	}
	if !s.LastRun.IsZero() {
		ms = append(ms,
			timestampGauge(MetricExportStart, s.Since, at),
			timestampGauge(MetricLastRun, s.LastRun, at),
		)
	}
	b, _ := json.Marshal(metricsRequest{ResourceMetrics: []resourceMetrics{{
		Resource: serviceResource(), ScopeMetrics: []scopeMetrics{{Scope: scope{Scope}, Metrics: ms}},
	}}})
	return b
}
