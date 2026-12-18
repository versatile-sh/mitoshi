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
	golden(t, "metrics.golden.json", export.MetricsBody(c.Snapshot(), map[string]int{"acme-app (7) @acme": 4800}, t0.Add(5*time.Minute)))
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
