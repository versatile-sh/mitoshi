package detect_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestRuleTextUsesTheThresholdsInForce(t *testing.T) {
	t.Parallel()
	def := detect.Resolve(model.Config{})
	if got, want := detect.RuleText("PAR001", def), "slowest job above 1.25x the mean of its matrix group and at least 30 s longer"; got != want {
		t.Errorf("default PAR001 rule = %q, want %q", got, want)
	}
	tuned := detect.Resolve(model.Config{ShardRatio: 1.5, ShardMinGapS: 60})
	if got := detect.RuleText("PAR001", tuned); !strings.Contains(got, "1.5x") || !strings.Contains(got, "60 s") {
		t.Errorf("tuned PAR001 rule = %q", got)
	}
	if got := detect.RuleText("PAR006", detect.Resolve(model.Config{QueueMinS: 90})); got != "a job waited 90 s or more for a runner" {
		t.Errorf("PAR006 rule = %q", got)
	}
	if detect.RuleText("FAIL001", def) != "" || detect.RuleText("NOPE", def) != "" {
		t.Error("detectors without a threshold rule must return an empty rule")
	}
}

func TestFixtureFindingsCarryTheirRuleAndMeasuredAction(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	for _, id := range []string{"PAR001", "PAR002", "PAR004", "PAR005", "PAR006", "CAC001", "REL003", "CST001"} {
		for _, f := range byDetector(a, id) {
			if f.Rule == "" {
				t.Errorf("%s finding %s has no rule", id, f.ID)
			}
			if f.Action.Text == "" {
				t.Errorf("%s finding %s has no action", id, f.ID)
			}
		}
	}
	win := byDetector(a, "PAR001")
	if len(win) == 0 || !strings.Contains(win[0].Action.Text, "sibling jobs") || !strings.Contains(win[0].Action.Text, " s against a mean of ") {
		t.Errorf("PAR001 action = %+v", win)
	}
}

func TestFixtureQueueWaitSavesTheLongestWait(t *testing.T) {
	t.Parallel()
	a := analyzeFixture(t)
	q := byDetector(a, "PAR006")[0]
	if q.Savings.Seconds == nil {
		t.Fatal("queue finding has no savings estimate")
	}
	near(t, "queue saving", *q.Savings.Seconds, q.Evidence["worst_s"].V, 0.01)
	if !strings.Contains(q.Savings.Method, "upper bound") {
		t.Errorf("method = %q", q.Savings.Method)
	}
}
