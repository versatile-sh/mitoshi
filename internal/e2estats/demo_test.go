package e2estats

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func readSample(t *testing.T, file string, v any) bool {
	t.Helper()
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err == nil {
		err = json.Unmarshal(raw, v)
	}
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return true
}

func sampleRuns(t *testing.T, demo string) []string {
	t.Helper()
	var files []string
	for _, of := range []string{filepath.Join("run", "e2e*.json"), filepath.Join("fleet", "*", "run", "e2e.json")} {
		found, err := filepath.Glob(filepath.Join(demo, of))
		if err != nil || len(found) == 0 {
			t.Fatalf("no sample of a run at %s: %v", of, err)
		}
		files = append(files, found...)
	}
	return files
}

func historyOf(demo, report, test string) string {
	own := filepath.Join(filepath.Dir(filepath.Dir(report)), "e2e", "history")
	if _, err := os.Stat(own); err != nil {
		own = filepath.Join(demo, "e2e", "history")
	}
	return filepath.Join(own, test+".json")
}

func TestAFailureOfTheSampleIsAsOldAsItsHistorySays(t *testing.T) {
	t.Parallel()
	demo := filepath.Join("..", "..", "web", "public", "demo")
	for _, file := range sampleRuns(t, demo) {
		var rep model.E2ERunReport
		readSample(t, file, &rep)
		for _, run := range rep.Runs {
			for _, says := range run.Tests {
				if says.Outcome != model.E2EFailed {
					continue
				}
				var past model.E2EHistory
				if !readSample(t, historyOf(demo, file, says.ID), &past) {
					t.Errorf("%s: %v failed and has no history", file, says.TitlePath)
					continue
				}
				start := past.Results[0].At
				if run.StartedAt != nil {
					start = *run.StartedAt
				}
				var before []model.E2ETestFact
				for _, r := range past.Results {
					if r.Branch == "main" && r.At.Before(start) {
						before = append(before, model.E2ETestFact{Framework: run.Framework, Test: &model.E2ETestName{ID: says.ID}, Result: r})
					}
				}
				is := says
				is.Failure, is.Broken = "", false
				Annotate(model.RunRef{ID: rep.RunID, Attempt: rep.RunAttempt}, []*model.E2ETest{&is}, before, nil)
				if is.Failure != says.Failure || (says.Broken && !is.Broken) || (says.Failure != model.E2EFailureUnknown && rep.BaseBranch == "") {
					t.Errorf("%s: %v is %q, broken %v, against %q; its history says %q, broken %v",
						file, says.TitlePath, says.Failure, says.Broken, rep.BaseBranch, is.Failure, is.Broken)
				}
			}
		}
	}
}

func TestEveryTestOfASmallSampleHasAHistory(t *testing.T) {
	t.Parallel()
	const small = 50
	demo := filepath.Join("..", "..", "web", "public", "demo")
	for _, file := range sampleRuns(t, demo) {
		var rep model.E2ERunReport
		readSample(t, file, &rep)
		for _, run := range rep.Runs {
			if len(run.Tests) > small {
				continue
			}
			for _, test := range run.Tests {
				if _, err := os.Stat(historyOf(demo, file, test.ID)); err != nil {
					t.Errorf("%s: %v has no history: %v", file, test.TitlePath, err)
				}
			}
		}
	}
}

func TestATestOfTheSampleIsSetAsideByAnEntry(t *testing.T) {
	t.Parallel()
	demo := filepath.Join("..", "..", "web", "public", "demo", "e2e")
	aside := 0
	check := func(file string, tests []model.E2ETestStat) {
		for _, test := range tests {
			if test.Quarantined != test.Quarantine.Holds() {
				t.Errorf("%s: %v is set aside: %v, by the entry %+v", file, test.TitlePath, test.Quarantined, test.Quarantine)
			}
			if test.Quarantined {
				aside++
			}
		}
	}
	lists, err := filepath.Glob(filepath.Join(demo, "tests*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range lists {
		var list model.E2ETests
		readSample(t, file, &list)
		check(file, list.Tests)
	}
	pasts, err := filepath.Glob(filepath.Join(demo, "history", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range pasts {
		var past model.E2EHistory
		readSample(t, file, &past)
		check(file, append(past.Projects, past.Test))
	}
	if aside == 0 {
		t.Error("no test of the sample is set aside, so nothing shows how that looks")
	}
}

func comparedTests(c model.E2EComparison) []model.E2EComparedTest {
	var out []model.E2EComparedTest
	for _, tool := range c.Runs {
		for _, list := range []*model.E2EDelta{
			tool.Failed.New, tool.Failed.Known, tool.Failed.Unknown, tool.Failed.Quarantined,
			tool.Flaky.New, tool.Flaky.Known, tool.Flaky.Unknown, tool.Flaky.Quarantined, tool.Added, tool.Changed,
		} {
			if list != nil {
				out = append(out, list.Tests...)
			}
		}
	}
	return out
}

func TestAComparedFailureOfTheSampleHasTheTextOfItsRun(t *testing.T) {
	t.Parallel()
	demo := filepath.Join("..", "..", "web", "public", "demo")
	seen := 0
	check := func(file, report string, compared ...model.E2EComparison) {
		var rep model.E2ERunReport
		if !readSample(t, filepath.Join(demo, report), &rep) {
			t.Fatalf("%s: no sample", report)
		}
		texts := map[string]string{}
		for _, run := range rep.Runs {
			maps.Copy(texts, errorsOf(run))
		}
		for _, c := range compared {
			for _, row := range comparedTests(c) {
				if row.Outcome != model.E2EFailed && row.Outcome != model.E2EFlaky {
					continue
				}
				if seen++; row.Error != texts[row.ID] {
					t.Errorf("%s: %v failed with %q, its run says %q", file, row.TitlePath, row.Error, texts[row.ID])
				}
			}
		}
	}
	for _, sample := range []string{"", "-cypress", "-junit", "-live", "-java", "-stacks"} {
		var c model.E2EComparison
		file := "run/e2e/compare" + sample + ".json"
		readSample(t, filepath.Join(demo, file), &c)
		check(file, "run/e2e"+sample+".json", c)
	}
	for file, report := range map[string]string{
		"pr/e2e-712.json": "run/e2e.json", "pr/e2e-709.json": "run/e2e-stacks.json", "pr/e2e-2301.json": "fleet/web-shop/run/e2e.json",
	} {
		var pull model.E2EPullReport
		readSample(t, filepath.Join(demo, file), &pull)
		check(file, report, pull.Runs...)
	}
	if seen == 0 {
		t.Error("no failure of the sample is compared")
	}
}
