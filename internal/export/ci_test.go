package export_test

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func render(c *export.CI, rates map[string]int) string {
	var b bytes.Buffer
	export.WritePrometheus(&b, c.Snapshot(), rates)
	return b.String()
}

func TestCISeriesCarryOnlyBoundedLabels(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	for i := range 50 {
		c.Observe(fixtureView(int64(9000+i), 1, model.ConclusionFailure), costOf(0.016))
	}
	out := render(c, map[string]int{"acme-app (7)": 4800})

	allowed := map[string]bool{"org": true, "repo": true, "workflow": true, "conclusion": true, "rule": true, "severity": true, "currency": true, "identity": true, "le": true}
	label := regexp.MustCompile(`(\w+)="`)
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		for _, m := range label.FindAllStringSubmatch(line, -1) {
			if !allowed[m[1]] {
				t.Fatalf("label %q is not in the bounded set: %s", m[1], line)
			}
		}
	}
	for _, id := range []string{"9000", "9049", "4242", `"11"`, `"12"`} {
		if strings.Contains(out, id) {
			t.Fatalf("a run or job id (%s) leaked into the labels:\n%s", id, out)
		}
	}
}

func TestCICountsRunsByConclusionAndDerivesTheRest(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(fixtureView(1, 1, model.ConclusionFailure), costOf(0.016))
	c.Observe(fixtureView(2, 1, model.ConclusionSuccess), nil)
	c.Observe(fixtureView(3, 2, model.ConclusionSuccess), costOf(0.016))
	out := render(c, nil)

	for _, want := range []string{
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",conclusion="failure"} 1`,
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",conclusion="success"} 2`,
		`mitoshi_ci_flaky_reruns_total{org="acme",repo="app",workflow="ci"} 1`,
		`mitoshi_ci_cost_minor_units_total{org="acme",repo="app",workflow="ci",currency="USD"} 4`,
		`mitoshi_ci_findings_total{org="acme",repo="app",rule="PAR001",severity="high"} 3`,
		`mitoshi_ci_run_duration_seconds_bucket{org="acme",repo="app",workflow="ci",le="120"} 0`,
		`mitoshi_ci_run_duration_seconds_bucket{org="acme",repo="app",workflow="ci",le="300"} 3`,
		`mitoshi_ci_run_duration_seconds_bucket{org="acme",repo="app",workflow="ci",le="+Inf"} 3`,
		`mitoshi_ci_run_duration_seconds_count{org="acme",repo="app",workflow="ci"} 3`,
		`mitoshi_ci_run_duration_seconds_sum{org="acme",repo="app",workflow="ci"} 390`,
		`mitoshi_ci_run_queue_seconds_bucket{org="acme",repo="app",workflow="ci",le="5"} 3`,
		`mitoshi_ci_run_queue_seconds_sum{org="acme",repo="app",workflow="ci"} 12`,
		`mitoshi_ci_series_dropped_total 0`,
	} {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestCIReportsRateLimitPerIdentity(t *testing.T) {
	t.Parallel()
	out := render(export.NewCI(t0), map[string]int{"b-app (2)": 10, "a-app (1)": 20})
	a := strings.Index(out, `mitoshi_ci_rate_limit_remaining{identity="a-app (1)"} 20`)
	b := strings.Index(out, `mitoshi_ci_rate_limit_remaining{identity="b-app (2)"} 10`)
	if a < 0 || b < 0 || a > b {
		t.Fatalf("rate series missing or unsorted:\n%s", out)
	}
}

func TestCIEscapesLabelValues(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	v := fixtureView(1, 1, model.ConclusionSuccess)
	v.Run.Workflow = "say \"hi\"\\\nnow"
	c.Observe(v, nil)
	if out := render(c, nil); !strings.Contains(out, `workflow="say \"hi\"\\\nnow"`) {
		t.Fatalf("workflow label not escaped:\n%s", out)
	}
}

func TestCIFoldsUnknownConclusionsAndRepos(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	v := fixtureView(1, 1, model.Conclusion("startup_failure"))
	v.Run.Repo = "orphan"
	c.Observe(v, nil)
	out := render(c, nil)
	if !strings.Contains(out, `org="unknown",repo="orphan",workflow="ci",conclusion="other"`) {
		t.Fatalf("unexpected folding:\n%s", out)
	}
}

func TestCICapsTheSeriesAndCountsTheDropped(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	for i := range 12000 {
		v := fixtureView(int64(i), 1, model.ConclusionSuccess)
		v.Run.Repo = fmt.Sprintf("acme/repo-%d", i)
		c.Observe(v, nil)
	}
	s := c.Snapshot()
	total := len(s.Runs) + len(s.Duration) + len(s.Queue) + len(s.Flaky) + len(s.Cost) + len(s.Findings)
	if total > 10000 {
		t.Fatalf("series = %d, the cap is 10000", total)
	}
	if s.Dropped == 0 {
		t.Fatal("no drop was counted past the cap")
	}
	c.Observe(fixtureView(1, 1, model.ConclusionSuccess), nil)
	again := c.Snapshot()
	if again.Dropped == 0 {
		t.Fatal("the dropped counter must never reset")
	}
}
