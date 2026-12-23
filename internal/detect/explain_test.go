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
	if got, want := detect.RuleText("PAR001", def), "the slowest job of a split takes more than 25% longer than the average, and at least 30s more"; got != want {
		t.Errorf("default PAR001 rule = %q, want %q", got, want)
	}
	tuned := detect.Resolve(model.Config{ShardRatio: 1.5, ShardMinGapS: 60})
	if got := detect.RuleText("PAR001", tuned); !strings.Contains(got, "50% longer") || !strings.Contains(got, "1m 00s") {
		t.Errorf("tuned PAR001 rule = %q", got)
	}
	if got := detect.RuleText("PAR006", detect.Resolve(model.Config{QueueMinS: 90})); got != "a job waited 1m 30s or longer for a machine" {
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
			if f.Action.Text == "" || f.Happened == "" {
				t.Errorf("%s finding %s does not say what happened or what to do", id, f.ID)
			}
		}
	}
	split := byDetector(a, "PAR001")
	if len(split) != 2 {
		t.Fatalf("PAR001 = %+v", split)
	}
	for i, want := range [][2]string{
		{"It ran 30m 29s, the others 5m 54s on average, and the run waits for the slowest one (shards of one matrix).", " Evenly split, all 3 would end after about 14m 05s."},
		{"It ran 13m 42s, the others 2m 12s on average. Even with an even split the run would end at the same time, because this job is not among those that decide its end (shards of one matrix).", " Evenly split, all 4 would end after about 5m 05s."},
	} {
		if split[i].Happened != want[0] || !strings.HasSuffix(split[i].Action.Text, want[1]) {
			t.Errorf("PAR001 = %+v, want %q", split[i], want)
		}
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
	if !strings.HasPrefix(q.Savings.Method, "at most: ") {
		t.Errorf("method = %q", q.Savings.Method)
	}
}
