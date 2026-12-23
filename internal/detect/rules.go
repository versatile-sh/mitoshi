package detect

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// RuleFields are the numeric fields a user rule may compare.
var RuleFields = []string{"cpu_p95", "duration_s", "mem_peak_pct", "pct_of_job", "queue_s"}

var ruleFieldUnit = map[string]string{
	"duration_s":   "s",
	"pct_of_job":   "pct",
	"cpu_p95":      "pct",
	"mem_peak_pct": "pct",
	"queue_s":      "s",
}

var ruleID = regexp.MustCompile(`^[A-Z][A-Za-z0-9_-]{1,31}$`)

const maxPattern = 256

// Cond is one numeric comparison of a rule.
type Cond struct {
	Op string
	V  float64
}

// ParseCond parses ">120", ">=10", "<5", "<=5", "==3" or "!=3"; a bare number is rejected.
func ParseCond(expr string) (Cond, error) {
	e := strings.TrimSpace(expr)
	for _, op := range []string{">=", "<=", "==", "!=", ">", "<"} {
		rest, ok := strings.CutPrefix(e, op)
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return Cond{}, fmt.Errorf("%q: %q is not a number", expr, strings.TrimSpace(rest))
		}
		return Cond{Op: op, V: v}, nil
	}
	return Cond{}, fmt.Errorf("%q: start with one of >, >=, <, <=, ==, !=", expr)
}

func (c Cond) holds(v float64) bool {
	switch c.Op {
	case ">":
		return v > c.V
	case ">=":
		return v >= c.V
	case "<":
		return v < c.V
	case "<=":
		return v <= c.V
	case "==":
		return v == c.V
	default:
		return v != c.V
	}
}

// RuleSpec is the declarative form of a user rule; empty When fields do not constrain.
type RuleSpec struct {
	ID         string
	Title      string
	Severity   string
	Action     string
	StepName   string
	JobName    string
	Conclusion []string
	Numeric    map[string]string
}

type rule struct {
	id, title, severity, action string
	step, job                   *regexp.Regexp
	conclusion                  []model.Conclusion
	conds                       map[string]Cond
	fields                      []string
	stepScope                   bool
	needsSamples                bool
}

// FieldError is a mistake in the field of a rule that a person fills in; Msg says it on its own.
type FieldError struct{ Field, Msg string }

// Error returns the message without the name of the field.
func (e *FieldError) Error() string { return e.Msg }

func badField(field, format string, a ...any) error {
	return &FieldError{Field: field, Msg: fmt.Sprintf(format, a...)}
}

func compilePattern(name, p string) (*regexp.Regexp, error) {
	if len(p) > maxPattern {
		return nil, badField(name, "%s is longer than %d characters", name, maxPattern)
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, badField(name, "%s is not a valid regular expression: %v", name, err)
	}
	return re, nil
}

// CompileRule validates spec and returns the detector that evaluates it per step, or per job when no step field is used.
func CompileRule(spec RuleSpec) (model.Detector, error) {
	if !ruleID.MatchString(spec.ID) {
		return nil, badField("id", "id %q must be 2 to 32 letters, digits, - or _, and start with a capital letter", spec.ID)
	}
	if spec.Title == "" || len(spec.Title) > 120 {
		return nil, badField("title", "title must be 1 to 120 characters")
	}
	if model.SeverityRank(spec.Severity) == 0 {
		return nil, badField("severity", "severity %q must be one of critical, high, medium, low, info", spec.Severity)
	}
	if len(spec.Action) > 300 {
		return nil, badField("action", "action is longer than 300 characters")
	}
	r := &rule{id: spec.ID, title: spec.Title, severity: spec.Severity, action: spec.Action, conds: map[string]Cond{}}
	if r.action == "" {
		r.action = "Look at what your own rule " + spec.ID + " is there for."
	}
	var err error
	if spec.StepName != "" {
		if r.step, err = compilePattern("step_name", spec.StepName); err != nil {
			return nil, err
		}
	}
	if spec.JobName != "" {
		if r.job, err = compilePattern("job_name", spec.JobName); err != nil {
			return nil, err
		}
	}
	for _, c := range spec.Conclusion {
		switch model.Conclusion(c) {
		case model.ConclusionSuccess, model.ConclusionFailure, model.ConclusionCancelled, model.ConclusionSkipped, model.ConclusionTimedOut, model.ConclusionNeutral:
			r.conclusion = append(r.conclusion, model.Conclusion(c))
		default:
			return nil, badField("conclusion", "conclusion %q is not a known conclusion", c)
		}
	}
	for field, expr := range spec.Numeric {
		if _, ok := ruleFieldUnit[field]; !ok {
			return nil, badField("when", "unknown field %q (allowed: %s)", field, strings.Join(RuleFields, ", "))
		}
		c, err := ParseCond(expr)
		if err != nil {
			return nil, badField(field, "%s: %v", field, err)
		}
		r.conds[field] = c
		r.fields = append(r.fields, field)
	}
	sort.Strings(r.fields)
	if r.step == nil && r.job == nil && len(r.conclusion) == 0 && len(r.conds) == 0 {
		return nil, badField("when", "when must set at least one condition")
	}
	_, pct := r.conds["pct_of_job"]
	r.stepScope = r.step != nil || pct
	_, cpu := r.conds["cpu_p95"]
	_, mem := r.conds["mem_peak_pct"]
	r.needsSamples = cpu || mem
	return r, nil
}

func (r *rule) ID() string { return r.id }

func (r *rule) Needs() []string {
	if r.needsSamples {
		return []string{"jobs", "samples"}
	}
	return []string{"jobs"}
}

func (r *rule) concludes(c model.Conclusion) bool {
	if len(r.conclusion) == 0 {
		return true
	}
	for _, w := range r.conclusion {
		if w == c {
			return true
		}
	}
	return false
}

func sampleStats(win []model.Sample) (cpuP95, memPeak float64, ok bool) {
	var cpus []float64
	memPeak = -1
	for _, s := range win {
		if s.CPUPct >= 0 {
			cpus = append(cpus, s.CPUPct)
		}
		if m := memRatio(s); m >= 0 && m*100 > memPeak {
			memPeak = m * 100
		}
	}
	sort.Float64s(cpus)
	if len(cpus) > 0 {
		cpuP95, ok = Percentile(cpus, 95), true
	}
	return cpuP95, memPeak, ok
}

func (r *rule) Detect(in model.Input) []model.Finding {
	now := Clock(in)
	var out []model.Finding
	for _, j := range CurrentJobs(in.Run) {
		if j.StartedAt == nil || skippedJob(j) || (r.job != nil && !r.job.MatchString(j.Name)) {
			continue
		}
		jd := JobDurationS(j, now)
		if !r.stepScope {
			vals := map[string]float64{"duration_s": jd, "queue_s": QueueS(j, now)}
			if f, ok := r.match(in, j, nil, vals, in.Samples[j.ID], j.Conclusion); ok {
				out = append(out, f)
			}
			continue
		}
		for i := range j.Steps {
			s := j.Steps[i]
			if s.StartedAt == nil || s.Conclusion == model.ConclusionSkipped || (r.step != nil && !r.step.MatchString(s.Name)) {
				continue
			}
			sd := StepDurationS(s, now)
			vals := map[string]float64{"duration_s": sd, "queue_s": QueueS(j, now)}
			if jd > 0 {
				vals["pct_of_job"] = sd / jd * 100
			}
			var win []model.Sample
			if from, to, ok := StepWindow(s, now); ok {
				win = SamplesIn(OrderedSamples(in.Samples[j.ID]), from, to)
			}
			if f, ok := r.match(in, j, &s, vals, win, s.Conclusion); ok {
				out = append(out, f)
			}
		}
	}
	return out
}

func (r *rule) match(in model.Input, j model.Job, s *model.Step, vals map[string]float64, win []model.Sample, concl model.Conclusion) (model.Finding, bool) {
	if !r.concludes(concl) {
		return model.Finding{}, false
	}
	if r.needsSamples {
		cpu, mem, ok := sampleStats(win)
		if !ok {
			return model.Finding{}, false
		}
		vals["cpu_p95"] = cpu
		if mem >= 0 {
			vals["mem_peak_pct"] = mem
		}
	}
	for _, field := range r.fields {
		v, ok := vals[field]
		if !ok || !r.conds[field].holds(v) {
			return model.Finding{}, false
		}
	}
	target := jobTarget(j)
	if s != nil {
		target = stepTarget(j, *s)
	}
	f := newFinding(in, r.id, target, r.title, r.severity, "medium")
	f.JobID = j.ID
	f.Source = "rule"
	f.Happened = r.story(vals)
	f.Vs = "your own rule " + r.id
	for _, field := range r.fields {
		f.Evidence[field] = metric(vals[field], ruleFieldUnit[field])
	}
	f.Action = model.Action{Kind: "custom_rule", Text: r.action}
	f.Untrusted = map[string]string{"job": j.Name}
	if s != nil {
		f.Step = s.Number
		f.Untrusted["step"] = s.Name
	}
	return f, true
}

func (r *rule) story(vals map[string]float64) string {
	said := make([]string, 0, len(r.fields))
	for _, field := range r.fields {
		switch v := vals[field]; field {
		case "duration_s":
			said = append(said, "it took "+dur(v))
		case "queue_s":
			said = append(said, "its job waited "+dur(v)+" for a machine")
		case "pct_of_job":
			said = append(said, "it took "+f0(v)+"% of its job")
		case "cpu_p95":
			said = append(said, "the processor was up to "+f0(v)+"% busy")
		case "mem_peak_pct":
			said = append(said, "memory was up to "+f0(v)+"% full")
		}
	}
	if len(said) == 0 {
		return "Your own rule " + r.id + " fits here."
	}
	return "Your own rule " + r.id + " fits here: " + strings.Join(said, ", ") + "."
}
