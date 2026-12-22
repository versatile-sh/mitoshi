package detect_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/detect"
)

func TestARuleIsTheSameAfterJSON(t *testing.T) {
	t.Parallel()
	for name, rule := range map[string]detect.RuleSpec{
		"a job":   {ID: "A", Title: "Slow <job> & \"more\"", Severity: "low", JobName: "^e2e", Conclusion: []string{"failure"}, Numeric: map[string]string{"duration_s": ">600", "queue_s": ">=30"}},
		"a step":  {ID: "B", Title: "é", Severity: "high", Action: "Do\nthis", StepName: "(?i)docker <build>", Numeric: map[string]string{"pct_of_job": ">50", "cpu_p95": "<10", "mem_peak_pct": ">90"}},
		"nothing": {Numeric: map[string]string{}},
	} {
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(rule); err != nil {
			t.Fatal(err)
		}
		var back detect.RuleSpec
		if err := json.Unmarshal(out.Bytes(), &back); err != nil || !reflect.DeepEqual(back, rule) {
			t.Errorf("%s: %s became %+v, %v", name, out.Bytes(), back, err)
		}
		if strings.Contains(out.String(), `\u003`) {
			t.Errorf("%s: a sign is written as a number: %s", name, out.Bytes())
		}
	}
}

func TestARuleOfAnotherFormIsRefused(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"a key of a rule":      `{"id":"A","title":"A","severity":"low","when":{},"run":"rm -rf /"}`,
		"a key of a condition": `{"id":"A","title":"A","severity":"low","when":{"duration":">1"}}`,
		"a number":             `{"id":"A","title":"A","severity":"low","when":{"duration_s":600}}`,
		"a list":               `[]`,
	} {
		var r detect.RuleSpec
		if err := json.Unmarshal([]byte(body), &r); err == nil {
			t.Errorf("%s is accepted: %+v", name, r)
		}
	}
}

func TestAMistakeInARuleNamesItsField(t *testing.T) {
	t.Parallel()
	good := func() detect.RuleSpec {
		return detect.RuleSpec{ID: "AB", Title: "A", Severity: "low", Numeric: map[string]string{"duration_s": ">1"}}
	}
	for field, change := range map[string]func(*detect.RuleSpec){
		"id":         func(r *detect.RuleSpec) { r.ID = "a b" },
		"title":      func(r *detect.RuleSpec) { r.Title = "" },
		"severity":   func(r *detect.RuleSpec) { r.Severity = "loud" },
		"step_name":  func(r *detect.RuleSpec) { r.StepName = "(" },
		"job_name":   func(r *detect.RuleSpec) { r.JobName = "[" },
		"duration_s": func(r *detect.RuleSpec) { r.Numeric["duration_s"] = "soon" },
		"when":       func(r *detect.RuleSpec) { r.Numeric = nil },
	} {
		r := good()
		change(&r)
		_, err := detect.CompileRule(r)
		var at *detect.FieldError
		if !errors.As(err, &at) || at.Field != field {
			t.Errorf("%s: the mistake is %v at %+v", field, err, at)
		}
	}
}
