package e2estats

import (
	"encoding/json"
	"errors"
	"io/fs"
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
				if !readSample(t, filepath.Join(demo, "e2e", "history", says.ID+".json"), &past) {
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
				if _, err := os.Stat(filepath.Join(demo, "e2e", "history", test.ID+".json")); err != nil {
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
