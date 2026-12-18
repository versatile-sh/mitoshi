package detect_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/versatile-actions/internal/detect"
	"github.com/versatile-sh/versatile-actions/internal/model"
)

func mkStep(n int, name string, from, to int, c model.Conclusion) model.Step {
	return model.Step{Number: n, Name: name, Status: model.StatusCompleted, Conclusion: c, StartedAt: at(from), CompletedAt: at(to)}
}

func ruleRun() model.Run {
	return model.Run{
		RunRef: model.RunRef{Provider: "github", Repo: "acme/app", ID: 1, Attempt: 1},
		Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CreatedAt: t0, ObservedAt: *at(900),
		Jobs: []model.Job{{
			ID: 10, Name: "build", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure,
			CreatedAt: t0, StartedAt: at(100), CompletedAt: at(700),
			Steps: []model.Step{
				mkStep(1, "Checkout", 100, 110, model.ConclusionSuccess),
				mkStep(2, "Docker build", 110, 410, model.ConclusionSuccess),
				mkStep(3, "Run tests", 410, 700, model.ConclusionFailure),
			},
		}},
	}
}

func compile(t *testing.T, spec detect.RuleSpec) model.Detector {
	t.Helper()
	if spec.ID == "" {
		spec.ID = "ORG001"
	}
	if spec.Title == "" {
		spec.Title = "custom"
	}
	if spec.Severity == "" {
		spec.Severity = model.SeverityMedium
	}
	d, err := detect.CompileRule(spec)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRuleFiresOnStepNameAndDuration(t *testing.T) {
	t.Parallel()
	d := compile(t, detect.RuleSpec{StepName: "(?i)docker build", Numeric: map[string]string{"duration_s": ">120"}, Action: "Use cache-from"})
	r := ruleRun()
	fs := d.Detect(model.Input{Run: r, Now: r.ObservedAt})
	if len(fs) != 1 {
		t.Fatalf("findings = %d, want 1", len(fs))
	}
	f := fs[0]
	if f.Detector != "ORG001" || f.Source != "rule" || f.Severity != model.SeverityMedium || f.Target != "build/2" || f.Step != 2 || f.JobID != 10 {
		t.Errorf("finding = %+v", f)
	}
	if f.Evidence["duration_s"].V != 300 || f.Action.Text != "Use cache-from" || f.Untrusted["step"] != "Docker build" {
		t.Errorf("finding = %+v", f)
	}
}

func TestRuleDoesNotFireBelowThresholdOrOnOtherStep(t *testing.T) {
	t.Parallel()
	r := ruleRun()
	for name, spec := range map[string]detect.RuleSpec{
		"too short":  {StepName: "Docker build", Numeric: map[string]string{"duration_s": ">300"}},
		"other step": {StepName: "(?i)lint", Numeric: map[string]string{"duration_s": ">1"}},
		"other job":  {JobName: "^deploy$", StepName: "Docker", Numeric: map[string]string{"duration_s": ">1"}},
		"conclusion": {StepName: "Docker", Conclusion: []string{"failure"}},
	} {
		if fs := compile(t, spec).Detect(model.Input{Run: r, Now: r.ObservedAt}); len(fs) != 0 {
			t.Errorf("%s: findings = %d, want 0", name, len(fs))
		}
	}
}

func TestRuleConclusionAndPctOfJob(t *testing.T) {
	t.Parallel()
	r := ruleRun()
	fs := compile(t, detect.RuleSpec{Conclusion: []string{"failure"}, Numeric: map[string]string{"pct_of_job": ">=40"}}).Detect(model.Input{Run: r, Now: r.ObservedAt})
	if len(fs) != 1 || fs[0].Target != "build/3" {
		t.Fatalf("findings = %+v", fs)
	}
	if got := fs[0].Evidence["pct_of_job"].V; got < 48 || got > 49 {
		t.Errorf("pct_of_job = %v, want about 48.3", got)
	}
}

func TestRuleJobScopeUsesJobDurationAndQueue(t *testing.T) {
	t.Parallel()
	r := ruleRun()
	d := compile(t, detect.RuleSpec{JobName: "build", Numeric: map[string]string{"duration_s": ">=600", "queue_s": "<=100"}})
	fs := d.Detect(model.Input{Run: r, Now: r.ObservedAt})
	if len(fs) != 1 || fs[0].Target != "build" || fs[0].Step != 0 {
		t.Fatalf("findings = %+v", fs)
	}
	if fs[0].Evidence["queue_s"].V != 100 {
		t.Errorf("queue_s = %v", fs[0].Evidence["queue_s"])
	}
}

func TestRuleSamplesNeedSamplesAndMatchWindow(t *testing.T) {
	t.Parallel()
	r := ruleRun()
	d := compile(t, detect.RuleSpec{StepName: "Run tests", Numeric: map[string]string{"cpu_p95": ">=90", "mem_peak_pct": ">80"}})
	if need := d.Needs(); len(need) != 2 || need[1] != "samples" {
		t.Fatalf("needs = %v", need)
	}
	var s []model.Sample
	for i := 0; i < 10; i++ {
		s = append(s, model.Sample{JobID: 10, Seq: int64(i), T: *at(420 + i*20), CPUPct: 95, MemTotal: 100, MemUsed: 85})
	}
	s = append(s, model.Sample{JobID: 10, Seq: 99, T: *at(150), CPUPct: 1, MemTotal: 100, MemUsed: 1})
	fs := d.Detect(model.Input{Run: r, Now: r.ObservedAt, Samples: map[int64][]model.Sample{10: s}})
	if len(fs) != 1 || fs[0].Evidence["mem_peak_pct"].V != 85 {
		t.Fatalf("findings = %+v", fs)
	}
	if fs := d.Detect(model.Input{Run: r, Now: r.ObservedAt}); len(fs) != 0 {
		t.Errorf("without samples a sample rule must not fire, got %d", len(fs))
	}
}

func TestCompileRuleRejectsInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		spec detect.RuleSpec
		want string
	}{
		{"bad id", detect.RuleSpec{ID: "x", Title: "t", Severity: "low", StepName: "a"}, "id"},
		{"no title", detect.RuleSpec{ID: "ORG002", Severity: "low", StepName: "a"}, "title"},
		{"bad severity", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "huge", StepName: "a"}, "severity"},
		{"bad regexp", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "low", StepName: "(["}, "regular expression"},
		{"no condition", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "low"}, "at least one"},
		{"bad field", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "low", Numeric: map[string]string{"nope": ">1"}}, "unknown field"},
		{"bare number", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "low", Numeric: map[string]string{"duration_s": "120"}}, "start with"},
		{"bad number", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "low", Numeric: map[string]string{"duration_s": ">abc"}}, "not a number"},
		{"bad conclusion", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "low", Conclusion: []string{"maybe"}}, "conclusion"},
		{"long pattern", detect.RuleSpec{ID: "ORG002", Title: "t", Severity: "low", StepName: strings.Repeat("a", 300)}, "longer"},
	}
	for _, tc := range tests {
		_, err := detect.CompileRule(tc.spec)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestParseCond(t *testing.T) {
	t.Parallel()
	for expr, want := range map[string]detect.Cond{
		">120": {Op: ">", V: 120}, ">= 10.5": {Op: ">=", V: 10.5}, "<5": {Op: "<", V: 5},
		"<=5": {Op: "<=", V: 5}, "==3": {Op: "==", V: 3}, "!=3": {Op: "!=", V: 3},
	} {
		got, err := detect.ParseCond(expr)
		if err != nil || got != want {
			t.Errorf("ParseCond(%q) = %+v %v, want %+v", expr, got, err, want)
		}
	}
}
