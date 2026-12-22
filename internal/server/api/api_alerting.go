package api

import (
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/extension"
	"github.com/versatile-sh/mitoshi/internal/notify"
	"github.com/versatile-sh/mitoshi/internal/server/dto"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

type alertParam struct {
	Key        string  `json:"key"`
	Value      float64 `json:"value"`
	Default    float64 `json:"default"`
	Overridden bool    `json:"overridden"`
	Unit       string  `json:"unit"`
	Label      string  `json:"label"`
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
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Severity  string           `json:"severity"`
	Action    string           `json:"action"`
	Scope     string           `json:"scope"`
	When      []string         `json:"when"`
	Enabled   bool             `json:"enabled"`
	Extension string           `json:"extension,omitempty"`
	Rule      *detect.RuleSpec `json:"rule"`
	YAML      string           `json:"yaml"`
}

type alertExternal struct {
	ID        string `json:"id"`
	Program   string `json:"program"`
	Enabled   bool   `json:"enabled"`
	Extension string `json:"extension,omitempty"`
	YAML      string `json:"yaml"`
}

type alertSecret struct {
	Env  string `json:"env,omitempty"`
	File string `json:"file,omitempty"`
	Kept bool   `json:"kept,omitempty"`
}

type alertSink struct {
	ID         string       `json:"id"`
	Kind       string       `json:"kind"`
	Target     string       `json:"target"`
	On         []string     `json:"on"`
	Repos      []string     `json:"repos"`
	Hidden     int          `json:"repos_hidden,omitempty"`
	URLEnv     string       `json:"url_env"`
	Summary    string       `json:"summary"`
	Enabled    bool         `json:"enabled"`
	Problem    string       `json:"problem,omitempty"`
	Extension  string       `json:"extension,omitempty"`
	URL        *alertSecret `json:"url,omitempty"`
	Secret     *alertSecret `json:"secret,omitempty"`
	Token      *alertSecret `json:"token,omitempty"`
	RoutingKey *alertSecret `json:"routing_key,omitempty"`
	YAML       string       `json:"yaml"`
}

// AlertingView is the body of the alerting endpoint; Edit is only there for a person who may change the settings.
type AlertingView struct {
	ConfigFile string             `json:"config_file"`
	Sampler    bool               `json:"sampler"`
	Edit       *settings.Alerting `json:"edit,omitempty"`
	Detectors  []AlertDetector    `json:"detectors"`
	Rules      []alertRule        `json:"rules"`
	External   []alertExternal    `json:"external"`
	Sinks      []alertSink        `json:"sinks"`
}

type recentAlerts struct {
	Since      time.Time         `json:"since"`
	Deliveries []notify.Delivery `json:"deliveries"`
}

var sinkSummary = map[string]string{
	notify.TypeWebhook: "Posts signed JSON to your endpoint when a run matches.",
	notify.TypeSlack:   "Posts a message to a Slack incoming webhook when a run matches.",
	notify.TypeTeams:   "Posts a card to a Microsoft Teams channel through a Workflows webhook when a run matches.",
	notify.TypeGeneric: "Posts unsigned JSON to your endpoint when a run matches.",

	notify.TypeIncidentIO: "Fires an incident.io alert when a run matches and resolves it when the workflow goes green.",
	notify.TypePagerDuty:  "Triggers a PagerDuty event when a run matches and resolves it when the workflow goes green.",
	notify.TypeOpsgenie:   "Opens an Opsgenie alert when a run matches and closes it when the workflow goes green.",

	notify.TypeHTTP: "Sends the request that its extension describes when a run matches.",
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
	how := s.settings.Alerting()
	added := s.extensions().Detectors
	v := AlertingView{
		ConfigFile: file,
		Sampler:    sampler,
		Detectors:  alertDetectors(ac, sampler),
		Rules:      alertRules(ac, added),
		External:   alertExternals(ac, added),
		Sinks:      alertSinks(ac, s.sinkReader(visible), how.Folder),
	}
	if s.mayChangeSettings(r) {
		v.Edit = &how
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (s *Handlers) mayChangeSettings(r *http.Request) bool {
	if s.opt.Auth == nil {
		return true
	}
	sess, ok := s.live(r)
	return ok && s.G.SystemDecision(s.G.UserOf(sess), rbac.ActionAdminSettings).Allow
}

// RecentAlerts serves the last messages of the sinks about the repositories the caller may read, and the messages of a test to who may change the settings.
func (s *Handlers) RecentAlerts(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	known := map[string]bool{"": s.mayChangeSettings(r)}
	out := recentAlerts{Since: s.started, Deliveries: slices.DeleteFunc(s.settings.Deliveries(), func(d notify.Delivery) bool {
		ok, asked := known[d.Repo]
		if !asked {
			ok = s.CanDo(r, d.Repo, rbac.ActionReadRuns)
			known[d.Repo] = ok
		}
		return !ok
	})}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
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
		info := detect.DescribeOne(id)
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
		params := make([]alertParam, 0, len(info.Thresholds))
		for _, t := range info.Thresholds {
			if t.Key == detect.MinSavingKey {
				continue
			}
			v, over := set[t.Key]
			if !over {
				v = t.Default
			}
			params = append(params, alertParam{Key: t.Key, Value: v, Default: t.Default, Overridden: over, Unit: t.Unit, Label: t.Label, Meaning: t.Help})
		}
		var floor *float64
		if v, ok := set[detect.MinSavingKey]; ok {
			floor = &v
		}
		out = append(out, AlertDetector{
			ID: id, Category: info.Category, Title: info.Name, Summary: info.Summary, Needs: needs,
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

func alertRules(ac *config.Config, added []extension.Detector) []alertRule {
	out := []alertRule{}
	for _, r := range ac.Rules {
		out = append(out, alertRuleOf(ac, r.ID, "", r))
	}
	for _, d := range added {
		if d.Rule != nil {
			out = append(out, alertRuleOf(ac, d.ID, d.Extension, *d.Rule))
		}
	}
	return out
}

func alertRuleOf(ac *config.Config, id, from string, r detect.RuleSpec) alertRule {
	scope := "job"
	if r.StepName != "" || r.Numeric["pct_of_job"] != "" {
		scope = "step"
	}
	return alertRule{
		ID: id, Title: r.Title, Severity: r.Severity, Action: r.Action, Scope: scope, When: ruleWhen(r), Enabled: !slices.Contains(ac.Disable, id),
		Extension: from, Rule: &r, YAML: config.RuleText(r),
	}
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

func alertExternals(ac *config.Config, added []extension.Detector) []alertExternal {
	out := []alertExternal{}
	for _, e := range ac.Detectors {
		program := filepath.Base(e.Exec)
		out = append(out, alertExternal{
			ID: e.ID, Program: program, Enabled: !slices.Contains(ac.Disable, e.ID),
			YAML: "detectors:\n  - exec: " + strconv.Quote(program) + "\n    id: " + e.ID,
		})
	}
	for _, d := range added {
		if d.Rule == nil {
			out = append(out, alertExternal{ID: d.ID, Program: d.Program, Enabled: !slices.Contains(ac.Disable, d.ID), Extension: d.Extension})
		}
	}
	return out
}

func shownFile(dir, path string) string {
	if path == "" {
		return ""
	}
	if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
		return rel
	}
	return filepath.Base(path)
}

func alertSinks(ac *config.Config, readable func(repo string) bool, folder string) []alertSink {
	views := dto.MaskSinks(ac.SinkSpecs(), readable)
	out := make([]alertSink, 0, len(views))
	from := func(env, file string) *alertSecret {
		if env == "" && file == "" {
			return nil
		}
		return &alertSecret{Env: env, File: shownFile(ac.Dir(), file), Kept: folder != "" && filepath.Dir(file) == folder}
	}
	for _, v := range views {
		sp := v.Spec
		a := alertSink{
			ID: v.ID, Kind: v.Kind, Target: v.Target, On: v.On, Repos: v.Repos, Hidden: v.Hidden, URLEnv: sp.URLEnv, Summary: sinkSummary[sp.Type],
			Enabled: v.Enabled, Problem: v.Problem, Extension: sp.Extension,
			URL: from(sp.URLEnv, sp.URLFile), Secret: from(sp.SecretEnv, sp.SecretFile), Token: from(sp.TokenEnv, sp.TokenFile), RoutingKey: from(sp.RoutingKeyEnv, sp.RoutingKeyFile),
		}
		if sp.Extension == "" {
			sp.On, sp.Repos = v.On, v.Repos
			for _, f := range []*string{&sp.URLFile, &sp.SecretFile, &sp.TokenFile, &sp.RoutingKeyFile} {
				*f = shownFile(ac.Dir(), *f)
			}
			a.YAML = config.SinkText(sp)
		}
		out = append(out, a)
	}
	return out
}
