package export_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	var pretty strings.Builder
	var v any
	if err := json.Unmarshal(got, &v); err != nil {
		t.Fatalf("%s is not JSON: %v", name, err)
	}
	enc := json.NewEncoder(&pretty)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if pretty.String() != string(want) {
		t.Fatalf("%s differs from the golden file:\n%s", name, pretty.String())
	}
}

func TestTracesBodyMatchesTheGolden(t *testing.T) {
	t.Parallel()
	spans := export.Spans(fixtureView(4242, 2, model.ConclusionFailure), costOf(0.016))
	golden(t, "traces.golden.json", export.TracesBody(spans))
}

func TestMetricsBodyMatchesTheGolden(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(fixtureView(1, 1, model.ConclusionFailure), costOf(0.016))
	c.Observe(fixtureView(2, 2, model.ConclusionSuccess), nil)
	body := export.MetricsBody(c.Snapshot(), map[string]int{"acme-app (7) @acme": 4800}, t0.Add(5*time.Minute))
	golden(t, "metrics.golden.json", keepMetrics(t, body,
		export.MetricRuns, export.MetricFlaky, export.MetricCost, export.MetricFindings,
		export.MetricDuration, export.MetricQueue, export.MetricRate))
}

func metricList(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	rm := doc["resourceMetrics"].([]any)[0].(map[string]any)
	sm := rm["scopeMetrics"].([]any)[0].(map[string]any)
	var out []map[string]any
	for _, m := range sm["metrics"].([]any) {
		out = append(out, m.(map[string]any))
	}
	return out
}

func keepMetrics(t *testing.T, body []byte, names ...string) []byte {
	t.Helper()
	keep := map[string]bool{}
	for _, n := range names {
		keep[n] = true
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	sm := doc["resourceMetrics"].([]any)[0].(map[string]any)["scopeMetrics"].([]any)[0].(map[string]any)
	kept := []any{}
	for _, m := range sm["metrics"].([]any) {
		if keep[m.(map[string]any)["name"].(string)] {
			kept = append(kept, m)
		}
	}
	sm["metrics"] = kept
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func attributeKeys(point any) []string {
	var keys []string
	list, _ := point.(map[string]any)["attributes"].([]any)
	for _, a := range list {
		keys = append(keys, a.(map[string]any)["key"].(string))
	}
	return keys
}

func TestMetricsBodyCarriesTheV2Series(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(fixtureView(1, 1, model.ConclusionFailure), costOf(0.016))
	c.Observe(fixtureView(2, 2, model.ConclusionSuccess), nil)
	s := c.Snapshot()
	s.InFlight = []export.CountPoint{{Labels: []export.Label{{Name: "org", Value: "acme"}, {Name: "repo", Value: "app"}, {Name: "state", Value: "queued"}}, Value: 3}}
	want := map[string][]string{
		export.MetricRuns:          {"org", "repo", "workflow", "ref_class", "conclusion"},
		export.MetricJobRuns:       {"org", "repo", "workflow", "job", "ref_class", "conclusion"},
		export.MetricJobDuration:   {"org", "repo", "workflow", "job", "ref_class"},
		export.MetricTimeToGreen:   {"org", "repo", "workflow"},
		export.MetricDefaultRed:    {"org", "repo", "workflow"},
		export.MetricWasted:        {"org", "repo", "workflow", "reason"},
		export.MetricRunnerSeconds: {"org", "repo", "runner", "os"},
		export.MetricRunnerBilled:  {"org", "repo", "runner", "os"},
		export.MetricRunnerCost:    {"org", "repo", "runner", "os", "currency"},
		export.MetricInFlight:      {"org", "repo", "state"},
		export.MetricExportStart:   {},
		export.MetricLastRun:       {},
	}
	seen := map[string]bool{}
	for _, m := range metricList(t, export.MetricsBody(s, nil, t0.Add(5*time.Minute))) {
		name := m["name"].(string)
		keys, ok := want[name]
		if !ok {
			continue
		}
		seen[name] = true
		var points []any
		for _, kind := range []string{"sum", "gauge", "histogram"} {
			if body, has := m[kind]; has {
				points = body.(map[string]any)["dataPoints"].([]any)
			}
		}
		if len(points) == 0 {
			t.Errorf("%s has no data points", name)
			continue
		}
		if got := attributeKeys(points[0]); strings.Join(got, ",") != strings.Join(keys, ",") {
			t.Errorf("%s attributes = %v, want %v", name, got, keys)
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("metric %s is missing from the OTLP body", name)
		}
	}
}

func TestSpansFormATreeWithStableIDs(t *testing.T) {
	t.Parallel()
	v := fixtureView(4242, 2, model.ConclusionFailure)
	a, b := export.Spans(v, nil), export.Spans(v, nil)
	if len(a) != 5 {
		t.Fatalf("spans = %d, want run + 2 jobs + 2 started steps", len(a))
	}
	byID := map[string]export.Span{}
	for i, s := range a {
		if len(s.TraceID) != 32 || len(s.SpanID) != 16 || s.TraceID != a[0].TraceID {
			t.Fatalf("span %d ids = %q %q", i, s.TraceID, s.SpanID)
		}
		if s.SpanID != b[i].SpanID || s.TraceID != b[i].TraceID {
			t.Fatalf("span %d ids change between conversions", i)
		}
		if _, dup := byID[s.SpanID]; dup {
			t.Fatalf("span id %s is used twice", s.SpanID)
		}
		byID[s.SpanID] = s
	}
	if a[0].ParentSpanID != "" {
		t.Fatal("the run span must be the root")
	}
	for _, s := range a[1:] {
		if _, ok := byID[s.ParentSpanID]; !ok {
			t.Fatalf("span %q has no parent in the trace", s.Name)
		}
	}
	other := export.Spans(fixtureView(4243, 2, model.ConclusionFailure), nil)
	if other[0].TraceID == a[0].TraceID {
		t.Fatal("two runs share a trace id")
	}
	retry := export.Spans(fixtureView(4242, 3, model.ConclusionFailure), nil)
	if retry[0].TraceID == a[0].TraceID {
		t.Fatal("two attempts share a trace id")
	}
}

func TestSpansCarryRunnerConclusionAndFindings(t *testing.T) {
	t.Parallel()
	raw, _ := json.Marshal(export.Spans(fixtureView(4242, 2, model.ConclusionFailure), costOf(0.016)))
	for _, want := range []string{
		`"cicd.worker.name"`, `"runner-1"`, `"cicd.pipeline.result"`, `"failure"`,
		`"mitoshi.finding.rule"`, `"PAR001"`, `"mitoshi.runner.cpu.avg_pct"`, `"mitoshi.runner.memory.peak_pct"`,
		`"mitoshi.cost.minor_units"`, `"code":2`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("spans lack %s", want)
		}
	}
}

func TestMetricsBodySkipsSeriesWithoutPoints(t *testing.T) {
	t.Parallel()
	empty := string(export.MetricsBody(export.NewCI(t0).Snapshot(), nil, t0))
	if strings.Contains(empty, "null") || !strings.Contains(empty, `"metrics":[]`) {
		t.Fatalf("an empty snapshot must serialize no null and no empty series: %s", empty)
	}
	c := export.NewCI(t0)
	c.Observe(fixtureView(1, 1, model.ConclusionSuccess), nil)
	body := string(export.MetricsBody(c.Snapshot(), nil, t0))
	if strings.Contains(body, "null") || strings.Contains(body, export.MetricCost) || strings.Contains(body, export.MetricFlaky) {
		t.Fatalf("series without a single point must be left out: %s", body)
	}
}
