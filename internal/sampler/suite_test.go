package sampler

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/progress"
)

func suiteSample(i int, trouble int) model.Sample {
	s := mk(i, 10, 1<<30)
	suite := &model.SuiteState{Shard: 1, Shards: 3, Specs: i, Running: []model.LiveTest{{Name: "cypress/e2e/now.cy.ts"}}}
	for n := range trouble {
		suite.Finished = append(suite.Finished, model.TestResult{Seq: int64(n) + 1, Pkg: fmt.Sprintf("cypress/e2e/s%d.cy.ts", n), Outcome: model.OutcomeFail})
		suite.Trouble = append(suite.Trouble, model.SuiteTest{
			Spec: fmt.Sprintf("cypress/e2e/s%d.cy.ts", n), Title: []string{strings.Repeat("a", 200), fmt.Sprintf("%x", n*7919*7919)}, Outcome: model.E2EFailed, At: epoch,
		})
	}
	s.Progress = &model.TestProgress{Runner: model.E2ECypress, Done: i, Total: 40, Suite: suite}
	return s
}

func TestLoopGivesTheSuiteOnlyToARelayWithoutBatches(t *testing.T) {
	t.Parallel()
	lines := `{"schema":"mitoshi.spec.progress/1","type":"start","runner":"cypress","specs":2}` + "\n" +
		`{"type":"spec","spec":"a.cy.ts","status":"failed","tests":[{"title":["breaks"],"status":"failed"}]}` + "\n" +
		`{"type":"spec","spec":"b.cy.ts","status":"running"}` + "\n"
	run := func(t *testing.T, relay Relay) string {
		dir := t.TempDir()
		path := filepath.Join(dir, "progress.ndjson")
		if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
			t.Fatal(err)
		}
		l := newTestLoop(t, dir, &fakeCollector{}, relay)
		l.tail = progress.NewTailer(progress.Options{Path: path})
		l.tick()
		out, err := os.ReadFile(filepath.Join(dir, "out.ndjson"))
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	plain := &recordRelay{}
	file := run(t, plain)
	suite := plain.pushed[0].Progress.Suite
	if suite == nil || len(suite.Trouble) != 1 || len(suite.Running) != 1 || suite.Running[0].Name != "b.cy.ts" {
		t.Fatalf("%+v", suite)
	}
	if strings.Contains(file, "trouble") {
		t.Fatalf("every sample of the artifact repeats the suite: %s", file)
	}
	batches := &testsRecorder{}
	run(t, batches)
	if batches.pushed[0].Progress.Suite != nil || len(batches.tests) != 1 || batches.tests[0].Suite == nil {
		t.Fatalf("the suite goes with the batch: %+v %+v", batches.pushed[0].Progress, batches.tests)
	}
}

func TestCheckRunCarriesTheSuiteOnItsNewestSampleOnly(t *testing.T) {
	t.Parallel()
	api := &fakeSender{id: 5}
	r := newCheckRun(context.Background(), api, params, newClock().now, &bytes.Buffer{})
	for i := range 3000 {
		r.Push(suiteSample(i, 2))
	}
	r.flush(context.Background(), false)
	calls := api.snapshot()
	got, err := DecodeText(decodeBody(t, calls[len(calls)-1]).Output.Text)
	if err != nil || len(got) < 100 {
		t.Fatalf("%d samples, %v", len(got), err)
	}
	for i, s := range got {
		if newest := i == len(got)-1; (s.Progress.Suite != nil) != newest {
			t.Fatalf("sample %d of %d: suite %+v", i, len(got), s.Progress.Suite)
		}
	}
	if last := got[len(got)-1]; last.Seq != 2999 || last.Progress.Suite.Specs != 2999 || len(last.Progress.Suite.Trouble) != 2 {
		t.Fatalf("%+v", last.Progress.Suite)
	}
}

func TestEncodeTextMakesASuiteFit(t *testing.T) {
	t.Parallel()
	samples := append(ramp(500), suiteSample(500, model.MaxSuiteTrouble))
	text, err := EncodeText(samples, 6000)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeText(text)
	if err != nil || len(text) > 6000 || len(got) < 10 {
		t.Fatalf("%d characters, %d samples, %v", len(text), len(got), err)
	}
	suite := got[len(got)-1].Progress.Suite
	if suite == nil || len(suite.Trouble) == 0 || len(suite.Trouble)+suite.TroubleMore != model.MaxSuiteTrouble {
		t.Fatalf("%+v", suite)
	}
	if n := len(suite.Finished); n == 0 || n == model.MaxSuiteTrouble || suite.Finished[n-1].Seq != model.MaxSuiteTrouble {
		t.Fatalf("the newest specs stay: %+v", suite.Finished)
	}
	if n := len(samples[500].Progress.Suite.Trouble); n != model.MaxSuiteTrouble {
		t.Fatalf("the sample of the caller lost %d rows", model.MaxSuiteTrouble-n)
	}
	alone, err := EncodeText(samples[500:], 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeText(alone); err != nil || len(got) != 1 {
		t.Fatalf("%d samples, %v", len(got), err)
	}
}

func TestFootprintNamesWhatTheRunnerCounts(t *testing.T) {
	t.Parallel()
	for runner, want := range map[string]string{"cypress": "Specs (cypress): 3 done of 9, 1 failed.", "gojson": "Tests (gojson): 3 done of 9, 1 failed."} {
		f := Footprint{Samples: 1, Test: &model.TestProgress{Runner: runner, Done: 3, Total: 9, Failed: 1}}
		if got := f.Markdown("job"); !strings.Contains(got, want) {
			t.Fatalf("%s is not in %s", want, got)
		}
	}
}
