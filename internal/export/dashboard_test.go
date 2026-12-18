package export_test

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/export"
)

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
	Panels []struct {
		ID         int    `json:"id"`
		Type       string `json:"type"`
		Datasource *struct {
			Type string `json:"type"`
			UID  string `json:"uid"`
		} `json:"datasource"`
		Targets []struct {
			Expr string `json:"expr"`
		} `json:"targets"`
	} `json:"panels"`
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

func TestDashboardLoadsInGrafana11AndUsesADatasourceVariable(t *testing.T) {
	t.Parallel()
	d, _ := loadDashboard(t)
	if d.SchemaVersion < 39 {
		t.Fatalf("schemaVersion = %d, Grafana 11 starts at 39", d.SchemaVersion)
	}
	hasVar := false
	for _, v := range d.Templating.List {
		hasVar = hasVar || (v.Name == "datasource" && v.Type == "datasource" && v.Query == "prometheus")
	}
	if !hasVar {
		t.Fatal("the dashboard needs a datasource variable of type prometheus")
	}
	seen := map[int]bool{}
	for _, p := range d.Panels {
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
	known := map[string]bool{}
	for _, n := range []string{export.MetricRuns, export.MetricFlaky, export.MetricCost, export.MetricFindings, export.MetricRate, export.MetricDropped} {
		known[n] = true
	}
	for _, n := range []string{export.MetricDuration, export.MetricQueue} {
		known[n+"_bucket"], known[n+"_sum"], known[n+"_count"] = true, true, true
	}
	for _, name := range regexp.MustCompile(`mitoshi_ci_[a-z_]+`).FindAllString(raw, -1) {
		if !known[name] {
			t.Errorf("the dashboard queries %s, which Mitoshi does not export", name)
		}
	}
	if regexp.MustCompile(`run_id|job_id|run_number`).MatchString(raw) {
		t.Error("the dashboard must not group by a run or job id")
	}
}
