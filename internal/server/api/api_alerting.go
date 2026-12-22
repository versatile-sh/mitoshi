package api

import (
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/dto"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type alertParam struct {
	Key        string  `json:"key"`
	Value      float64 `json:"value"`
	Default    float64 `json:"default"`
	Overridden bool    `json:"overridden"`
	Unit       string  `json:"unit"`
	Meaning    string  `json:"meaning"`
}

// AlertDetector is one detector row of the alerting view.
type AlertDetector struct {
	ID          string       `json:"id"`
	Category    string       `json:"category"`
	Title       string       `json:"title"`
	Summary     string       `json:"summary"`
	Needs       []string     `json:"needs"`
	State       string       `json:"state"`
	Enabled     bool         `json:"enabled"`
	Params      []alertParam `json:"params"`
	MinSavingS  *float64     `json:"min_saving_s"`
	YAML        string       `json:"yaml"`
	DisableYAML string       `json:"disable_yaml"`
}

type alertRule struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Severity string   `json:"severity"`
	Action   string   `json:"action"`
	Scope    string   `json:"scope"`
	When     []string `json:"when"`
	Enabled  bool     `json:"enabled"`
	YAML     string   `json:"yaml"`
}

type alertExternal struct {
	ID      string `json:"id"`
	Program string `json:"program"`
	Enabled bool   `json:"enabled"`
	YAML    string `json:"yaml"`
}

type alertSink struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Target  string   `json:"target"`
	On      []string `json:"on"`
	Repos   []string `json:"repos"`
	Hidden  int      `json:"repos_hidden,omitempty"`
	URLEnv  string   `json:"url_env"`
	Summary string   `json:"summary"`
	Enabled bool     `json:"enabled"`
	YAML    string   `json:"yaml"`
}

// AlertingView is the body of the alerting endpoint.
type AlertingView struct {
	ConfigFile string          `json:"config_file"`
	Sampler    bool            `json:"sampler"`
	Detectors  []AlertDetector `json:"detectors"`
	Rules      []alertRule     `json:"rules"`
	External   []alertExternal `json:"external"`
	Sinks      []alertSink     `json:"sinks"`
}

var sinkSummary = map[string]string{
	notify.TypeWebhook: "Posts signed JSON to your endpoint when a run matches.",
	notify.TypeSlack:   "Posts a message to a Slack incoming webhook when a run matches.",
	notify.TypeTeams:   "Posts a card to a Microsoft Teams channel through a Workflows webhook when a run matches.",
	notify.TypeGeneric: "Posts unsigned JSON to your endpoint when a run matches.",

	notify.TypeIncidentIO: "Fires an incident.io alert when a run matches and resolves it when the workflow goes green.",
	notify.TypePagerDuty:  "Triggers a PagerDuty event when a run matches and resolves it when the workflow goes green.",
	notify.TypeOpsgenie:   "Opens an Opsgenie alert when a run matches and closes it when the workflow goes green.",
}

// Alerting serves the detector catalog with the active thresholds.
func (s *Handlers) Alerting(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	ac := s.actions()
	if ac == nil {
		ac = config.Default()
	}
	sampler := s.opt.IngestToken != "" || s.opt.OIDCEnabled
	file := ""
	if ac.Path != "" {
		file = filepath.Base(ac.Path)
	}
	var visible []string
	if slices.ContainsFunc(ac.SinkSpecs(), func(sp notify.Spec) bool { return len(sp.Repos) > 0 }) {
		visible = s.visibleRepos(r, false, "")
	}
	httpx.WriteJSON(w, http.StatusOK, AlertingView{
		ConfigFile: file,
		Sampler:    sampler,
		Detectors:  alertDetectors(ac, sampler),
		Rules:      alertRules(ac),
		External:   alertExternals(ac),
		Sinks:      alertSinks(ac, s.sinkReader(visible)),
	})
}

func (s *Handlers) sinkReader(visible []string) func(repo string) bool {
	if s.opt.Auth == nil {
		return dto.AllSinks
	}
	return func(repo string) bool {
		return slices.ContainsFunc(visible, notify.Spec{Repos: []string{repo}}.Takes)
	}
}

func alertDetectors(ac *config.Config, sampler bool) []AlertDetector {
	out := []AlertDetector{}
	for _, d := range detect.Catalog() {
		id := d.ID()
		info := infoOf(id)
		enabled := !slices.Contains(ac.Disable, id)
		needs := d.Needs()
		if needs == nil {
			needs = []string{}
		}
		state := "active"
		switch {
		case !enabled:
			state = "disabled"
		case slices.Contains(needs, "samples") && !sampler:
			state = "needs_samples"
		}
		set := ac.Thresholds[id]
		params := make([]alertParam, 0, len(info.Params))
		for _, p := range info.Params {
			v, over := set[p.Key]
			if !over {
				v = p.def
			}
			params = append(params, alertParam{Key: p.Key, Value: v, Default: p.def, Overridden: over, Unit: p.unit, Meaning: p.meaning})
		}
		var floor *float64
		if v, ok := set[detect.MinSavingKey]; ok {
			floor = &v
		}
		out = append(out, AlertDetector{
			ID: id, Category: info.Category, Title: info.Title, Summary: info.Summary, Needs: needs,
			State: state, Enabled: enabled, Params: params, MinSavingS: floor,
			YAML: detectorYAML(id, params, floor), DisableYAML: "disable: [" + id + "]",
		})
	}
	return out
}

func detectorYAML(id string, params []alertParam, floor *float64) string {
	parts := make([]string, 0, len(params)+1)
	for _, p := range params {
		parts = append(parts, p.Key+": "+strconv.FormatFloat(p.Value, 'f', -1, 64))
	}
	if floor != nil || len(params) == 0 {
		v := 0.0
		if floor != nil {
			v = *floor
		}
		parts = append(parts, detect.MinSavingKey+": "+strconv.FormatFloat(v, 'f', -1, 64))
	}
	return "thresholds:\n  " + id + ": { " + strings.Join(parts, ", ") + " }"
}

func alertRules(ac *config.Config) []alertRule {
	out := []alertRule{}
	for _, r := range ac.Rules {
		scope := "job"
		if r.StepName != "" || r.Numeric["pct_of_job"] != "" {
			scope = "step"
		}
		out = append(out, alertRule{
			ID: r.ID, Title: r.Title, Severity: r.Severity, Action: r.Action, Scope: scope,
			When: ruleWhen(r), Enabled: !slices.Contains(ac.Disable, r.ID), YAML: ruleYAML(r),
		})
	}
	return out
}

func ruleWhen(r detect.RuleSpec) []string {
	var when []string
	if r.StepName != "" {
		when = append(when, "step_name "+strconv.Quote(r.StepName))
	}
	if r.JobName != "" {
		when = append(when, "job_name "+strconv.Quote(r.JobName))
	}
	if len(r.Conclusion) > 0 {
		when = append(when, "conclusion "+strings.Join(r.Conclusion, " or "))
	}
	for _, field := range detect.RuleFields {
		if expr, ok := r.Numeric[field]; ok {
			when = append(when, field+" "+expr)
		}
	}
	if when == nil {
		when = []string{}
	}
	return when
}

func ruleYAML(r detect.RuleSpec) string {
	var cond []string
	if r.StepName != "" {
		cond = append(cond, "step_name: "+strconv.Quote(r.StepName))
	}
	if r.JobName != "" {
		cond = append(cond, "job_name: "+strconv.Quote(r.JobName))
	}
	if len(r.Conclusion) > 0 {
		quoted := make([]string, len(r.Conclusion))
		for i, c := range r.Conclusion {
			quoted[i] = strconv.Quote(c)
		}
		cond = append(cond, "conclusion: ["+strings.Join(quoted, ", ")+"]")
	}
	for _, field := range detect.RuleFields {
		if expr, ok := r.Numeric[field]; ok {
			cond = append(cond, field+": "+strconv.Quote(expr))
		}
	}
	lines := []string{
		"rules:",
		"  - id: " + r.ID,
		"    title: " + strconv.Quote(r.Title),
		"    when: { " + strings.Join(cond, ", ") + " }",
		"    severity: " + r.Severity,
	}
	if r.Action != "" {
		lines = append(lines, "    action: "+strconv.Quote(r.Action))
	}
	return strings.Join(lines, "\n")
}

func alertExternals(ac *config.Config) []alertExternal {
	out := []alertExternal{}
	for _, e := range ac.Detectors {
		program := filepath.Base(e.Exec)
		out = append(out, alertExternal{
			ID: e.ID, Program: program, Enabled: !slices.Contains(ac.Disable, e.ID),
			YAML: "detectors:\n  - exec: " + strconv.Quote(program) + "\n    id: " + e.ID,
		})
	}
	return out
}

func yamlList(items []string) string {
	quoted := make([]string, len(items))
	for i, it := range items {
		quoted[i] = strconv.Quote(it)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func alertSinks(ac *config.Config, readable func(repo string) bool) []alertSink {
	views := dto.MaskSinks(ac.SinkSpecs(), readable)
	out := make([]alertSink, 0, len(views))
	for _, v := range views {
		sp := v.Spec
		parts := []string{"type: " + sp.Type}
		for _, kv := range [][2]string{{"url_env", sp.URLEnv}, {"token_env", sp.TokenEnv}, {"routing_key_env", sp.RoutingKeyEnv}} {
			if kv[1] != "" {
				parts = append(parts, kv[0]+": "+kv[1])
			}
		}
		parts = append(parts, "on: "+yamlList(v.On))
		if len(v.Repos) > 0 {
			parts = append(parts, "repos: "+yamlList(v.Repos))
		}
		if sp.Name != "" {
			parts = append(parts, "name: "+strconv.Quote(sp.Name))
		}
		out = append(out, alertSink{
			ID: v.ID, Kind: v.Kind, Target: v.Target, On: v.On, Repos: v.Repos, Hidden: v.Hidden, URLEnv: sp.URLEnv, Summary: sinkSummary[sp.Type],
			Enabled: v.Enabled, YAML: "sinks:\n  - { " + strings.Join(parts, ", ") + " }",
		})
	}
	return out
}
