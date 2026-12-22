package api

import (
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var updateSamples = flag.Bool("update-samples", false, "rewrite the CSV files of the sample data")

func sampleOf[T any](t *testing.T, root, name string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

func TestTheSampleCSVFilesAreTheSampleLists(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "..", "web", "public", "demo")
	run := sampleOf[model.E2ERunReport](t, root, "run/e2e.json")
	history := sampleOf[model.E2EHistory](t, root, "e2e/history.json")
	top := sampleOf[model.E2EErrors](t, root, "e2e/errors.json").Errors
	hit := sampleOf[model.E2EErrorTests](t, root, "e2e/errors/"+top[0].ID+".json")
	screens, access := sampleOf[model.UIRunCoverage](t, root, "run/interface.json"), sampleOf[model.A11yRun](t, root, "run/a11y.json")
	screensRun := model.RunRef{Repo: screens.Repo, ID: screens.RunID, Attempt: screens.RunAttempt}
	for name, write := range map[string]func(http.ResponseWriter){
		"cost.csv": func(w http.ResponseWriter) { writeCostCSV(w, sampleOf[cost.Report](t, root, "cost.json")) },
		"e2e.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", e2eRunCSV, sampleOf[model.E2EFleet](t, root, "e2e.json").Runs)
		},
		"e2e/suites.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", e2eSuiteCSV, sampleOf[model.E2ESuites](t, root, "e2e/suites.json").Suites)
		},
		"e2e/specs.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", e2eSpecCSV, sampleOf[model.E2ESpecs](t, root, "e2e/specs.json").Specs)
		},
		"e2e/tests.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", e2eTestCSV, sampleOf[model.E2ETests](t, root, "e2e/tests-failing.json").Tests)
		},
		"e2e/errors.csv":       func(w http.ResponseWriter) { writeCSV(w, "", e2eErrorCSV, top) },
		"e2e/errors/tests.csv": func(w http.ResponseWriter) { writeCSV(w, "", e2eErrorTestCSV(hit.Error.Repo, hit.Error.ID), hit.Tests) },
		"e2e/history.csv":      func(w http.ResponseWriter) { writeCSV(w, "", e2eHistoryCSV(history.Test), history.Results) },
		"run/e2e.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", e2eRunTestCSV(model.RunRef{Repo: run.Repo, ID: run.RunID, Attempt: run.RunAttempt}), e2eRunTests(run))
		},
		"interface/views.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", uiViewCSV, sampleOf[model.UIFleet](t, root, "interface.json").Views)
		},
		"interface/rules.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", uiRuleCSV, sampleOf[model.UIFleet](t, root, "interface.json").Rules)
		},
		"run/interface.csv": func(w http.ResponseWriter) { writeCSV(w, "", uiControlCSV(screensRun), screens.Controls) },
		"run/a11y.csv": func(w http.ResponseWriter) {
			writeCSV(w, "", uiProblemCSV(screensRun, access.Rules), uiProblemPlaces(access))
		},
	} {
		rec := httptest.NewRecorder()
		write(rec)
		file := filepath.Join(root, filepath.FromSlash(name))
		if *updateSamples {
			if err := os.WriteFile(file, rec.Body.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if raw, err := os.ReadFile(file); err != nil || string(raw) != rec.Body.String() {
			t.Errorf("%s is not its list as CSV (%v); rerun with -update-samples if intended", name, err)
		}
	}
}
