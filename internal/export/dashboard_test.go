package export_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/export"
)

type dashPanel struct {
	ID         int    `json:"id"`
	Type       string `json:"type"`
	Title      string `json:"title"`
	Datasource *struct {
		Type string `json:"type"`
		UID  string `json:"uid"`
	} `json:"datasource"`
	GridPos struct {
		H int `json:"h"`
		W int `json:"w"`
		X int `json:"x"`
		Y int `json:"y"`
	} `json:"gridPos"`
	Targets []struct {
		Expr string `json:"expr"`
	} `json:"targets"`
	Panels []dashPanel `json:"panels"`
}

type dashboard struct {
	SchemaVersion int `json:"schemaVersion"`
	UID           string
	Templating    struct {
		List []struct {
			Name  string `json:"name"`
			Type  string `json:"type"`
			Query any    `json:"query"`
		} `json:"list"`
	} `json:"templating"`
	Annotations struct {
		List []struct {
			Name       string `json:"name"`
			Expr       string `json:"expr"`
			Datasource *struct {
				Type string `json:"type"`
				UID  string `json:"uid"`
			} `json:"datasource"`
		} `json:"list"`
	} `json:"annotations"`
	Panels []dashPanel `json:"panels"`
}

func loadDashboard(t *testing.T) (dashboard, string) {
	t.Helper()
	raw, err := os.ReadFile("../../deploy/grafana/mitoshi-ci-fleet.json")
	if err != nil {
		t.Fatal(err)
	}
	var d dashboard
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("the dashboard is not JSON: %v", err)
	}
	return d, string(raw)
}

type alertRule struct {
	UID          string            `json:"uid"`
	Title        string            `json:"title"`
	Condition    string            `json:"condition"`
	For          string            `json:"for"`
	NoDataState  string            `json:"noDataState"`
	ExecErrState string            `json:"execErrState"`
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	Data         []struct {
		RefID         string `json:"refId"`
		DatasourceUID string `json:"datasourceUid"`
		Model         struct {
			Expr string `json:"expr"`
			Type string `json:"type"`
		} `json:"model"`
	} `json:"data"`
}

type alertRules struct {
	APIVersion int `json:"apiVersion"`
	Groups     []struct {
		OrgID    int         `json:"orgId"`
		Name     string      `json:"name"`
		Folder   string      `json:"folder"`
		Interval string      `json:"interval"`
		Rules    []alertRule `json:"rules"`
	} `json:"groups"`
}

func loadAlertRules(t *testing.T) (alertRules, string) {
	t.Helper()
	raw, err := os.ReadFile("../../deploy/grafana/mitoshi-ci-alert-rules.json")
	if err != nil {
		t.Fatal(err)
	}
	var r alertRules
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("the alert rules are not JSON: %v", err)
	}
	return r, string(raw)
}

func dashKnownSeries() map[string]bool {
	known := map[string]bool{}
	for _, n := range []string{
		export.MetricRuns, export.MetricFlaky, export.MetricFlakyPRs, export.MetricCost, export.MetricFindings, export.MetricRate, export.MetricDropped,
		export.MetricDefaultRed, export.MetricWasted, export.MetricRunnerSeconds, export.MetricRunnerBilled, export.MetricRunnerCost,
		export.MetricInFlight, export.MetricExportStart, export.MetricLastRun, export.MetricJobRuns,
	} {
		known[n] = true
	}
	for _, n := range []string{export.MetricDuration, export.MetricQueue, export.MetricJobDuration, export.MetricTimeToGreen} {
		known[n+"_bucket"], known[n+"_sum"], known[n+"_count"] = true, true, true
	}
	return known
}

var (
	runCounter  = regexp.MustCompile(`mitoshi_ci_(job_)?runs_total\{[^}]*\}`)
	seriesName  = regexp.MustCompile(`mitoshi_ci_[a-z_]+`)
	runIDToken  = regexp.MustCompile(`run_id|job_id|run_number`)
	mitoshiLink = regexp.MustCompile(`^\$\{mitoshi_url\}/(r/[^/?#]+/[^/?#]+/(runs|trends|prs))?\?range=custom&from=\$\{__from:date:iso\}&to=\$\{__to:date:iso\}(&var-[^#]+)?$`)
)

func flattenPanels(panels []dashPanel) []dashPanel {
	var out []dashPanel
	for _, p := range panels {
		out = append(out, p)
		out = append(out, flattenPanels(p.Panels)...)
	}
	return out
}

func TestDashboardLoadsInGrafana11AndUsesADatasourceVariable(t *testing.T) {
	t.Parallel()
	d, _ := loadDashboard(t)
	if d.SchemaVersion < 39 {
		t.Fatalf("schemaVersion = %d, Grafana 11 starts at 39", d.SchemaVersion)
	}
	if d.UID != "mitoshi-ci-fleet" {
		t.Fatalf("uid = %q, a published dashboard keeps its uid", d.UID)
	}
	hasVar := false
	for _, v := range d.Templating.List {
		hasVar = hasVar || (v.Name == "datasource" && v.Type == "datasource" && v.Query == "prometheus")
	}
	if !hasVar {
		t.Fatal("the dashboard needs a datasource variable of type prometheus")
	}
	seen := map[int]bool{}
	for _, p := range flattenPanels(d.Panels) {
		if seen[p.ID] {
			t.Fatalf("panel id %d is used twice", p.ID)
		}
		seen[p.ID] = true
		if p.Type == "row" {
			continue
		}
		if p.Datasource == nil || p.Datasource.UID != "${datasource}" || p.Datasource.Type != "prometheus" {
			t.Errorf("panel %d does not use the datasource variable: %+v", p.ID, p.Datasource)
		}
		if len(p.Targets) == 0 {
			t.Errorf("panel %d has no query", p.ID)
		}
	}
}

func TestDashboardQueriesOnlyExportedSeriesAndBoundedLabels(t *testing.T) {
	t.Parallel()
	_, raw := loadDashboard(t)
	known := dashKnownSeries()
	for _, name := range seriesName.FindAllString(raw, -1) {
		if !known[name] {
			t.Errorf("the dashboard queries %s, which Mitoshi does not export", name)
		}
	}
	if runIDToken.MatchString(raw) {
		t.Error("the dashboard must not group by a run or job id")
	}
}

func TestAFailureRateIsOfWhatPassedOrFailed(t *testing.T) {
	t.Parallel()
	const failed, settled = `conclusion=~"failure|timed_out"`, `conclusion=~"success|failure|timed_out"`
	d, _ := loadDashboard(t)
	rules, _ := loadAlertRules(t)
	var rates []string
	for _, p := range flattenPanels(d.Panels) {
		for _, q := range p.Targets {
			rates = append(rates, q.Expr)
		}
	}
	for _, r := range rules.Groups[0].Rules {
		for _, q := range r.Data {
			rates = append(rates, q.Model.Expr)
		}
	}
	rates = slices.DeleteFunc(rates, func(expr string) bool { return !strings.Contains(expr, failed) })
	if len(rates) != 8 {
		t.Errorf("%d queries work out a failure rate, want 8", len(rates))
	}
	for _, expr := range rates {
		for _, of := range runCounter.FindAllString(expr, -1) {
			if !strings.Contains(of, failed) && !strings.Contains(of, settled) {
				t.Errorf("cancelled runs count in %s of %s", of, expr)
			}
		}
	}
}

func TestDashboardDeclaresTheV2Variables(t *testing.T) {
	t.Parallel()
	d, _ := loadDashboard(t)
	types := map[string]string{}
	for _, v := range d.Templating.List {
		types[v.Name] = v.Type
	}
	for name, typ := range map[string]string{
		"datasource": "datasource", "org": "query", "repo": "query", "workflow": "query",
		"ref_class": "custom", "job": "query", "compare": "custom", "mitoshi_url": "textbox",
	} {
		if types[name] != typ {
			t.Errorf("variable %q has type %q, want %q", name, types[name], typ)
		}
	}
}

func TestDashboardGridFitsTheColumnsWithoutOverlap(t *testing.T) {
	t.Parallel()
	d, _ := loadDashboard(t)
	panels := flattenPanels(d.Panels)
	for i, a := range panels {
		if a.GridPos.W <= 0 || a.GridPos.H <= 0 || a.GridPos.X < 0 || a.GridPos.X+a.GridPos.W > 24 {
			t.Errorf("panel %d (%s) leaves the 24 columns: %+v", a.ID, a.Title, a.GridPos)
		}
		for _, b := range panels[i+1:] {
			if a.GridPos.X < b.GridPos.X+b.GridPos.W && b.GridPos.X < a.GridPos.X+a.GridPos.W &&
				a.GridPos.Y < b.GridPos.Y+b.GridPos.H && b.GridPos.Y < a.GridPos.Y+a.GridPos.H {
				t.Errorf("panels %d (%s) and %d (%s) overlap", a.ID, a.Title, b.ID, b.Title)
			}
		}
	}
}

func TestDashboardFiltersByBranchTypeWhereTheSeriesCarryIt(t *testing.T) {
	t.Parallel()
	d, _ := loadDashboard(t)
	carriers := map[string]bool{}
	for _, n := range []string{export.MetricRuns, export.MetricFlaky, export.MetricCost, export.MetricJobRuns} {
		carriers[n] = true
	}
	for _, n := range []string{export.MetricDuration, export.MetricQueue, export.MetricJobDuration} {
		carriers[n+"_bucket"] = true
	}
	selector := regexp.MustCompile(`(mitoshi_ci_[a-z_]+)(\{[^}]*\})?`)
	for _, p := range flattenPanels(d.Panels) {
		for _, tg := range p.Targets {
			for _, m := range selector.FindAllStringSubmatch(tg.Expr, -1) {
				if carriers[m[1]] && !strings.Contains(m[2], "ref_class") {
					t.Errorf("panel %d (%s) reads %s without a ref_class matcher: %s", p.ID, p.Title, m[1], tg.Expr)
				}
			}
		}
	}
}

func TestDashboardComparesWithThePreviousPeriod(t *testing.T) {
	t.Parallel()
	d, _ := loadDashboard(t)
	n := 0
	for _, p := range flattenPanels(d.Panels) {
		for _, tg := range p.Targets {
			if strings.Contains(tg.Expr, "offset ${compare}") {
				n++
				break
			}
		}
	}
	if n < 2 {
		t.Fatalf("%d panels compare against the previous period, want at least the failure rate and the p95 duration", n)
	}
}

func collectLinks(v any, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if list, ok := child.([]any); ok && k == "links" {
				for _, item := range list {
					if m, ok := item.(map[string]any); ok {
						if u, ok := m["url"].(string); ok {
							*out = append(*out, u)
						}
					}
				}
			}
			collectLinks(child, out)
		}
	case []any:
		for _, child := range x {
			collectLinks(child, out)
		}
	}
}

func TestDashboardLinksOpenMitoshiPagesAndNeverARunID(t *testing.T) {
	t.Parallel()
	_, raw := loadDashboard(t)
	var doc any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	var links []string
	collectLinks(doc, &links)
	if len(links) < 5 {
		t.Fatalf("links = %d, the dashboard should lead to Mitoshi from its repository, workflow and job panels", len(links))
	}
	for _, u := range links {
		if !mitoshiLink.MatchString(u) {
			t.Errorf("link %q must open a page of Mitoshi on the dashboard time range", u)
		}
		if runIDToken.MatchString(u) || strings.Contains(u, "/run/") {
			t.Errorf("link %q points at a run", u)
		}
	}
}

func TestDashboardAnnotationsReadThePrometheusDatasourceVariable(t *testing.T) {
	t.Parallel()
	d, _ := loadDashboard(t)
	regression := false
	for _, a := range d.Annotations.List {
		if a.Datasource == nil || a.Datasource.UID != "${datasource}" || a.Datasource.Type != "prometheus" {
			t.Errorf("annotation %q does not use the datasource variable: %+v", a.Name, a.Datasource)
		}
		if a.Expr == "" {
			t.Errorf("annotation %q has no query", a.Name)
		}
		regression = regression || strings.Contains(a.Expr, "REG001")
	}
	if !regression {
		t.Fatal("the dashboard needs an annotation for regression findings (REG001)")
	}
}

func TestAlertRulesProvisionOneValidGroup(t *testing.T) {
	t.Parallel()
	r, _ := loadAlertRules(t)
	if r.APIVersion != 1 {
		t.Fatalf("apiVersion = %d, file provisioning reads 1", r.APIVersion)
	}
	if len(r.Groups) != 1 || r.Groups[0].Name != "mitoshi-ci" || r.Groups[0].Interval != "1m" || r.Groups[0].Folder == "" || r.Groups[0].OrgID != 1 {
		t.Fatalf("groups = %+v, want one group mitoshi-ci every 1m in a folder", r.Groups)
	}
	rules := r.Groups[0].Rules
	if len(rules) < 6 {
		t.Fatalf("rules = %d, want the six example rules", len(rules))
	}
	uids := map[string]bool{}
	for _, rule := range rules {
		if rule.UID == "" || uids[rule.UID] {
			t.Errorf("rule %q has an empty or repeated uid %q", rule.Title, rule.UID)
		}
		uids[rule.UID] = true
		if rule.Title == "" || rule.For == "" || rule.NoDataState == "" || rule.ExecErrState == "" {
			t.Errorf("rule %q lacks a title, a for, or a state: %+v", rule.UID, rule)
		}
		if rule.Annotations["summary"] == "" || rule.Annotations["description"] == "" || rule.Labels["severity"] == "" {
			t.Errorf("rule %q needs a summary, a description and a severity", rule.UID)
		}
		condition, queries := false, 0
		for _, q := range rule.Data {
			condition = condition || q.RefID == rule.Condition
			if q.Model.Expr == "" {
				if q.DatasourceUID != "__expr__" {
					t.Errorf("rule %q: step %s has no query and is not a server side expression", rule.UID, q.RefID)
				}
				continue
			}
			queries++
			if q.DatasourceUID != "${MITOSHI_PROMETHEUS_UID}" {
				t.Errorf("rule %q: query %s datasourceUid = %q, want the provisioning placeholder", rule.UID, q.RefID, q.DatasourceUID)
			}
		}
		if !condition || queries == 0 {
			t.Errorf("rule %q: condition %q must name a step of data, and data needs a query", rule.UID, rule.Condition)
		}
	}
}

func TestAlertRulesQueryOnlyExportedSeries(t *testing.T) {
	t.Parallel()
	_, raw := loadAlertRules(t)
	known := dashKnownSeries()
	names := seriesName.FindAllString(raw, -1)
	if len(names) == 0 {
		t.Fatal("the alert rules query no Mitoshi series")
	}
	for _, name := range names {
		if !known[name] {
			t.Errorf("an alert rule queries %s, which Mitoshi does not export", name)
		}
	}
	if runIDToken.MatchString(raw) {
		t.Error("an alert rule must not group by a run or job id")
	}
}
