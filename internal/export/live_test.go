package export_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestExportsStartChangeAndStopWhileRunsComplete(t *testing.T) {
	t.Parallel()
	a, b := newCollector(t), newCollector(t)
	path := filepath.Join(t.TempDir(), "endpoint")
	write := func(v string) {
		if err := os.WriteFile(path, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(a.srv.URL)
	x, err := export.New(context.Background(), export.Spec{}, export.Options{Now: func() time.Time { return t0 }, Live: true, Attempts: 1})
	if err != nil || x == nil {
		t.Fatalf("%v %v", x, err)
	}
	t.Cleanup(x.Close)
	apply := func(s export.Spec) error {
		put, err := x.Prepare(s, cost.Table{})
		if err == nil {
			put()
		}
		return err
	}
	series := func() string {
		var out strings.Builder
		x.WritePrometheus(&out)
		return out.String()
	}
	x.Observe(fixtureView(1, 1, model.ConclusionSuccess), nil)
	if s := series(); s != "" || x.Wants(fixtureView(1, 1, model.ConclusionSuccess).Run) {
		t.Fatalf("an exporter that is off exports: %s", s)
	}
	otlp := &export.OTLPSpec{EndpointFile: path, Traces: true, Batch: 1, FlushS: 1}
	if err := apply(export.Spec{Prometheus: true, OTLP: otlp}); err != nil {
		t.Fatal(err)
	}
	x.Observe(fixtureView(2, 1, model.ConclusionSuccess), nil)
	a.next(t)
	before := series()
	write(b.srv.URL)
	x.Observe(fixtureView(3, 1, model.ConclusionSuccess), nil)
	b.next(t)

	bad := *otlp
	bad.EndpointFile = path + ".missing"
	if err := apply(export.Spec{OTLP: &bad}); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("err = %v", err)
	}
	if err := apply(export.Spec{Prometheus: true}); err != nil {
		t.Fatal(err)
	}
	if s := series(); s == "" || len(s) < len(before) {
		t.Errorf("the series started again when OTLP went away")
	}
	if err := apply(export.Spec{}); err != nil {
		t.Fatal(err)
	}
	if st := x.Status(); st.Prometheus || st.OTLP || series() != "" {
		t.Errorf("status = %+v", st)
	}
}
