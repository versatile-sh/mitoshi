package local

import (
	"fmt"
	"sort"
	"strings"
)

// LoadWorkflowJob extracts the run: steps of one job of a GitHub workflow file; jobID may be empty when the file has one job.
func LoadWorkflowJob(src []byte, jobID string) (Plan, error) {
	doc, err := parseYAML(string(src))
	if err != nil {
		return Plan{}, err
	}
	root := asMap(doc)
	jobs := asMap(root["jobs"])
	if len(jobs) == 0 {
		return Plan{}, fmt.Errorf("workflow has no jobs")
	}
	if jobID == "" {
		if len(jobs) != 1 {
			return Plan{}, fmt.Errorf("workflow has jobs %s: pick one with --job", strings.Join(sortedKeys(jobs), ", "))
		}
		jobID = sortedKeys(jobs)[0]
	}
	job := asMap(jobs[jobID])
	if job == nil {
		return Plan{}, fmt.Errorf("job %q not found; jobs: %s", jobID, strings.Join(sortedKeys(jobs), ", "))
	}
	w := &expander{}
	env := mergeEnv(nil, asStringMap(root["env"]), w)
	env = mergeEnv(env, asStringMap(job["env"]), w)
	defaults := map[string]any{}
	for _, m := range []map[string]any{asMap(asMap(root["defaults"])["run"]), asMap(asMap(job["defaults"])["run"])} {
		for k, v := range m {
			defaults[k] = v
		}
	}
	p := Plan{Name: firstNonEmpty(asString(job["name"]), jobID), Workflow: asString(root["name"]), Env: env}
	for i, raw := range asSlice(job["steps"]) {
		s := asMap(raw)
		if s == nil {
			continue
		}
		p.Steps = append(p.Steps, buildStep(i+1, s, defaults, env, w))
	}
	if len(p.Steps) == 0 {
		return Plan{}, fmt.Errorf("job %q has no steps", jobID)
	}
	p.Warnings = w.warnings
	return p, nil
}

func buildStep(n int, s map[string]any, defaults map[string]any, jobEnv map[string]string, w *expander) StepSpec {
	run := asString(s["run"])
	uses := asString(s["uses"])
	st := StepSpec{
		Name:  firstNonEmpty(asString(s["name"]), firstLine(run), uses, fmt.Sprintf("step %d", n)),
		Shell: firstNonEmpty(asString(s["shell"]), asString(defaults["shell"])),
		Dir:   firstNonEmpty(asString(s["working-directory"]), asString(defaults["working-directory"])),
	}
	switch {
	case uses != "":
		st.SkipReason = "uses: " + uses
		return st
	case run == "":
		st.SkipReason = "no run command"
		return st
	}
	if cond := strings.TrimSpace(asString(s["if"])); !alwaysRuns(cond) {
		st.SkipReason = "if: " + cond
		return st
	}
	env := mergeEnv(copyEnv(jobEnv), asStringMap(s["env"]), w)
	st.Env = env
	st.Command = w.expand(run, env, st.Name)
	st.Name = w.expand(st.Name, env, st.Name)
	return st
}

func alwaysRuns(cond string) bool {
	c := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(cond, "${{"), "}}"))
	return c == "" || c == "success()" || c == "always()" || c == "true"
}

type expander struct {
	warnings []string
	seen     map[string]bool
}

func (e *expander) warn(msg string) {
	if e.seen == nil {
		e.seen = map[string]bool{}
	}
	if !e.seen[msg] {
		e.seen[msg] = true
		e.warnings = append(e.warnings, msg)
	}
}

func (e *expander) expand(s string, env map[string]string, where string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "${{")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		j := strings.Index(s[i:], "}}")
		if j < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		expr := strings.TrimSpace(s[i+3 : i+j])
		if name, ok := strings.CutPrefix(expr, "env."); ok {
			if v, found := env[strings.TrimSpace(name)]; found {
				b.WriteString(v)
			}
		} else {
			e.warn(fmt.Sprintf("expression %q in %q is not expanded locally and became empty", "${{ "+expr+" }}", where))
		}
		s = s[i+j+2:]
	}
}

func mergeEnv(base, over map[string]string, w *expander) map[string]string {
	out := copyEnv(base)
	for _, k := range sortedStringKeys(over) {
		out[k] = w.expand(over[k], out, "env "+k)
	}
	return out
}

func copyEnv(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedStringKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
