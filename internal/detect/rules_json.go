package detect

import (
	"bytes"
	"encoding/json"
)

type ruleJSON struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	When     whenJSON `json:"when"`
	Severity string   `json:"severity"`
	Action   string   `json:"action,omitempty"`
}

type whenJSON struct {
	StepName   string   `json:"step_name,omitempty"`
	JobName    string   `json:"job_name,omitempty"`
	Conclusion []string `json:"conclusion,omitempty"`
	CPUP95     string   `json:"cpu_p95,omitempty"`
	DurationS  string   `json:"duration_s,omitempty"`
	MemPeakPct string   `json:"mem_peak_pct,omitempty"`
	PctOfJob   string   `json:"pct_of_job,omitempty"`
	QueueS     string   `json:"queue_s,omitempty"`
}

func (w *whenJSON) numbers() map[string]*string {
	return map[string]*string{"cpu_p95": &w.CPUP95, "duration_s": &w.DurationS, "mem_peak_pct": &w.MemPeakPct, "pct_of_job": &w.PctOfJob, "queue_s": &w.QueueS}
}

// MarshalJSON writes r in the form that a configuration file has.
func (r RuleSpec) MarshalJSON() ([]byte, error) {
	doc := ruleJSON{ID: r.ID, Title: r.Title, Severity: r.Severity, Action: r.Action, When: whenJSON{StepName: r.StepName, JobName: r.JobName, Conclusion: r.Conclusion}}
	for name, v := range doc.When.numbers() {
		*v = r.Numeric[name]
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// UnmarshalJSON reads the form that a configuration file has and refuses a key it does not know.
func (r *RuleSpec) UnmarshalJSON(body []byte) error {
	var doc ruleJSON
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return err
	}
	*r = RuleSpec{ID: doc.ID, Title: doc.Title, Severity: doc.Severity, Action: doc.Action, StepName: doc.When.StepName, JobName: doc.When.JobName, Conclusion: doc.When.Conclusion, Numeric: map[string]string{}}
	for name, v := range doc.When.numbers() {
		if *v != "" {
			r.Numeric[name] = *v
		}
	}
	return nil
}
