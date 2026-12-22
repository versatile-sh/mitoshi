package config

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

type field struct {
	key   string
	value any
}

type fields []field

var plainText = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_./-]*$`)

var yamlWords = []string{"true", "false", "null", "yes", "no", "on", "off", "y", "n"}

func wordText(s string) string {
	if plainText.MatchString(s) && !slices.Contains(yamlWords, strings.ToLower(s)) {
		return s
	}
	return quotedText(s)
}

func quotedText(s string) string {
	t, err := scalarText(s)
	if err != nil {
		return strconv.Quote(s)
	}
	return t
}

func (fs fields) lines(indent string) []string {
	out := make([]string, 0, len(fs))
	for i, f := range fs {
		lead := indent + "  "
		if i == 0 {
			lead = indent + "- "
		}
		out = append(out, lead+f.key+": "+f.text())
	}
	return out
}

func (f field) text() string {
	switch v := f.value.(type) {
	case []string:
		parts := make([]string, len(v))
		for i, s := range v {
			parts[i] = quotedText(s)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case fields:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = x.key + ": " + x.text()
			if s, ok := x.value.(string); ok {
				parts[i] = x.key + ": " + quotedText(s)
			}
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case string:
		return wordText(v)
	}
	return fmt.Sprint(f.value)
}

func ruleFields(r detect.RuleSpec) fields {
	var when fields
	if r.StepName != "" {
		when = append(when, field{"step_name", r.StepName})
	}
	if r.JobName != "" {
		when = append(when, field{"job_name", r.JobName})
	}
	if len(r.Conclusion) > 0 {
		when = append(when, field{"conclusion", r.Conclusion})
	}
	for _, name := range detect.RuleFields {
		if expr, ok := r.Numeric[name]; ok {
			when = append(when, field{name, expr})
		}
	}
	out := fields{{"id", r.ID}, {"title", r.Title}, {"when", when}, {"severity", r.Severity}}
	if r.Action != "" {
		out = append(out, field{"action", r.Action})
	}
	return out
}

func sinkFields(s notify.Spec) fields {
	var out fields
	for _, f := range []field{
		{"name", s.Name}, {"type", s.Type}, {"url_env", s.URLEnv}, {"url_file", s.URLFile}, {"secret_env", s.SecretEnv}, {"secret_file", s.SecretFile},
		{"token_env", s.TokenEnv}, {"token_file", s.TokenFile}, {"routing_key_env", s.RoutingKeyEnv}, {"routing_key_file", s.RoutingKeyFile},
	} {
		if f.value != "" {
			out = append(out, f)
		}
	}
	for _, f := range []field{{"on", s.On}, {"repos", s.Repos}} {
		if len(f.value.([]string)) > 0 {
			out = append(out, f)
		}
	}
	return out
}

// RuleText is r as the rules section of a YAML file holds it.
func RuleText(r detect.RuleSpec) string {
	return "rules:\n" + strings.Join(ruleFields(r).lines("  "), "\n")
}

// SinkText is s as the sinks section of a YAML file holds it; it names the variables and the files of s, which hold its address and its secrets.
func SinkText(s notify.Spec) string {
	return "sinks:\n" + strings.Join(sinkFields(s).lines("  "), "\n")
}

type item struct {
	was  int
	same bool
	text fields
}

func itemsOf[T any](before, after []T, name func([]T, int) string, text func(T) fields) []item {
	used := make([]bool, len(before))
	out := make([]item, len(after))
	take := func(i int, is func(j int) bool) bool {
		for j := range before {
			if !used[j] && is(j) {
				used[j], out[i].was = true, j
				return true
			}
		}
		return false
	}
	for i, v := range after {
		out[i] = item{was: -1, text: text(v)}
		out[i].same = take(i, func(j int) bool { return reflect.DeepEqual(before[j], v) })
	}
	for i := range after {
		if !out[i].same {
			take(i, func(j int) bool { return name(before, j) == name(after, i) })
		}
	}
	return out
}

func ruleItems(before, after []detect.RuleSpec) []item {
	return itemsOf(before, after, func(rs []detect.RuleSpec, i int) string { return rs[i].ID }, ruleFields)
}

func sinkItems(before, after []notify.Spec) []item {
	return itemsOf(before, after, func(ss []notify.Spec, i int) string { return ss[i].Label(i) }, sinkFields)
}

type itemLines struct{ lead, text []string }

func replaceItems(lines []string, key string, items []item) []string {
	if len(items) == 0 {
		return replaceBlock(lines, key, nil)
	}
	start, end := blockOf(lines, key)
	bodies, indent := splitItems(lines, start, end)
	known := 0
	for _, it := range items {
		known = max(known, it.was+1)
	}
	out := []string{key + ":"}
	if len(bodies) == 0 || known > len(bodies) {
		bodies, indent = nil, "  "
	} else {
		out = append([]string{lines[start]}, bodies[0].lead...)
		bodies[0].lead = nil
	}
	for _, it := range items {
		if it.was < 0 || len(bodies) == 0 {
			out = append(out, it.text.lines(indent)...)
			continue
		}
		out = append(out, bodies[it.was].lead...)
		if it.same {
			out = append(out, bodies[it.was].text...)
		} else {
			out = append(out, it.text.lines(indent)...)
		}
	}
	return replaceBlock(lines, key, out)
}

func splitItems(lines []string, start, end int) (bodies []itemLines, indent string) {
	if start < 0 || !strings.HasSuffix(strings.TrimSpace(stripComment(lines[start])), ":") {
		return nil, ""
	}
	var at []int
	for i := start + 1; i < end; i++ {
		text := strings.TrimLeft(lines[i], " ")
		lead := lines[i][:len(lines[i])-len(text)]
		if isItem(text) && (len(at) == 0 || lead == indent) {
			at, indent = append(at, i), lead
		}
	}
	lead := start + 1
	for n, i := range at {
		stop := end
		if n+1 < len(at) {
			stop = at[n+1]
		}
		for stop > i+1 && isBlankOrComment(lines[stop-1]) {
			stop--
		}
		bodies = append(bodies, itemLines{lines[lead:i], lines[i:stop]})
		lead = stop
	}
	return bodies, indent
}

// WithRules returns a copy of c with rules in place of its own; the error names the rule that cannot be used.
func (c *Config) WithRules(rules []detect.RuleSpec) (*Config, error) {
	out := *c
	out.Rules = rules
	out.extra = slices.DeleteFunc(slices.Clone(c.extra), func(d model.Detector) bool {
		return slices.ContainsFunc(c.Rules, func(r detect.RuleSpec) bool { return r.ID == d.ID() })
	})
	taken := map[string]bool{}
	for _, d := range slices.Concat(detect.Catalog(), out.extra) {
		taken[d.ID()] = true
	}
	for _, r := range rules {
		d, err := detect.CompileRule(r)
		if err != nil {
			return nil, &RuleError{ID: r.ID, Err: err}
		}
		if taken[r.ID] {
			return nil, &RuleError{ID: r.ID, Err: &detect.FieldError{Field: "id", Msg: "id " + strconv.Quote(r.ID) + " is already used by a detector or another rule"}}
		}
		taken[r.ID] = true
		out.extra = append(out.extra, d)
	}
	return &out, nil
}

// RuleError is why the rule called ID cannot be used.
type RuleError struct {
	ID  string
	Err error
}

// Error names the rule and says what is wrong with it.
func (e *RuleError) Error() string { return "rule " + e.ID + ": " + e.Err.Error() }

// Unwrap returns the mistake alone.
func (e *RuleError) Unwrap() error { return e.Err }
