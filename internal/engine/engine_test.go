package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

type fakeSource struct {
	hist []model.Run
	err  error
}

func (fakeSource) Provider() string { return "fake" }

func (fakeSource) ListRuns(context.Context, string, model.ListOptions) ([]model.Run, error) {
	return nil, nil
}

func (fakeSource) GetRun(context.Context, string, int64, int) (model.Run, error) {
	return model.Run{}, nil
}

func (f fakeSource) History(context.Context, model.Run, int) ([]model.Run, error) {
	return f.hist, f.err
}

type fakeSamples struct {
	m   map[int64][]model.Sample
	err error
}

func (f fakeSamples) Samples(context.Context, model.Run) (map[int64][]model.Sample, error) {
	return f.m, f.err
}

type fakeStore struct {
	model.Store
	put []model.Analysis
}

func (s *fakeStore) PutAnalysis(_ context.Context, a model.Analysis) error {
	s.put = append(s.put, a)
	return nil
}

func loadRun(t *testing.T) model.Run {
	t.Helper()
	b, err := os.ReadFile("../model/testdata/vtc-675-attempt1.run.json")
	if err != nil {
		t.Fatal(err)
	}
	var r model.Run
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestViewAndSummary(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	store := &fakeStore{}
	e := engine.New(fakeSource{}, fakeSamples{})
	e.Store = store
	e.Now = func() time.Time { return run.ObservedAt }
	v, err := e.View(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Jobs) != 28 || len(v.Analysis.Findings) == 0 || v.Analysis.Schema != model.SchemaVersion {
		t.Fatalf("view = %d jobs, %d findings", len(v.Jobs), len(v.Analysis.Findings))
	}
	if len(store.put) != 1 || len(store.put[0].Findings) != len(v.Analysis.Findings) {
		t.Errorf("stored analyses = %d", len(store.put))
	}
	sum := e.Summary(run)
	if sum.Findings != len(v.Analysis.Findings) || sum.TopSeverity != model.SeverityHigh {
		t.Errorf("summary findings = %d top = %q", sum.Findings, sum.TopSeverity)
	}
	if sum.JobsDone != 28 || sum.JobsTotal != 28 || math.Abs(sum.DurationS-1887) > 0.5 {
		t.Errorf("summary = %+v", sum)
	}
	if sum.Workflow != "ci" || sum.Branch == "" || sum.Conclusion != model.ConclusionFailure {
		t.Errorf("summary fields = %+v", sum)
	}
}

func TestSummaryBeforeViewHasNoFindings(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	e := engine.New(nil, nil)
	e.Now = func() time.Time { return run.ObservedAt }
	sum := e.Summary(run)
	if sum.Findings != 0 || sum.TopSeverity != "" || sum.JobsTotal != 28 {
		t.Errorf("summary = %+v", sum)
	}
}

func TestSummaryCarriesTheRunNumber(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	run.Number = 69
	e := engine.New(nil, nil)
	e.Now = func() time.Time { return run.ObservedAt }
	if got := e.Summary(run).Number; got != 69 {
		t.Errorf("number = %d", got)
	}
}

func TestSourceErrorsAreRecordedNotFatal(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	e := engine.New(fakeSource{err: errors.New("boom")}, fakeSamples{err: errors.New("boom")})
	e.Now = func() time.Time { return run.ObservedAt }
	v, err := e.View(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range v.Analysis.Coverage.Skipped {
		got[s.ID] = s.Reason
	}
	if got["history"] != "history unavailable" || got["samples"] != "samples unavailable" {
		t.Errorf("skipped = %v", got)
	}
	if len(v.Analysis.Findings) == 0 {
		t.Error("detectors that need only jobs must still run")
	}
}

func TestNilSourcesStillBuildView(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	e := &engine.Engine{Now: func() time.Time { return run.ObservedAt }}
	v, err := e.View(context.Background(), run)
	if err != nil || len(v.Jobs) != 28 {
		t.Fatalf("view = %d jobs, err = %v", len(v.Jobs), err)
	}
}

func TestSamplesFeedResourceDetectors(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	job := run.Jobs[2]
	step := job.Steps[1]
	var samples []model.Sample
	for i := 0; i < 6; i++ {
		samples = append(samples, model.Sample{JobID: job.ID, Seq: int64(i), T: step.StartedAt.Add(time.Duration(i) * time.Second / 2), Cores: 4, CPUPct: 99, PSICPU: 40})
	}
	e := engine.New(nil, fakeSamples{m: map[int64][]model.Sample{job.ID: samples}})
	e.Now = func() time.Time { return run.ObservedAt }
	v, err := e.View(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if !v.HasSample {
		t.Error("HasSample must be true")
	}
	found := false
	for _, f := range v.Analysis.Findings {
		if f.Detector == "RES002" && f.JobID == job.ID {
			found = true
		}
	}
	if !found {
		t.Error("RES002 missing for the sampled job")
	}
}

func TestViewReportsSourceFailuresAndContextEnd(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	var got []string
	e := &engine.Engine{
		Source:        fakeSource{err: errors.New("boom")},
		Samples:       fakeSamples{err: errors.New("boom")},
		Now:           func() time.Time { return run.ObservedAt },
		OnSourceError: func(source string, _ error) { got = append(got, source) },
	}
	v, err := e.View(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "history" || got[1] != "samples" {
		t.Fatalf("OnSourceError sources = %v", got)
	}
	reasons := map[string]string{}
	for _, s := range v.Analysis.Coverage.Skipped {
		reasons[s.ID] = s.Reason
	}
	if reasons["history"] != "history unavailable" || reasons["samples"] != "samples unavailable" {
		t.Fatalf("skipped = %v", v.Analysis.Coverage.Skipped)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.View(ctx, run); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled View error = %v", err)
	}
}

func TestSummaryClassifiesTheRefAgainstTheDefaultBranch(t *testing.T) {
	t.Parallel()
	run := loadRun(t)
	run.Event, run.Branch = "push", "trunk-x"
	e := engine.New(nil, nil)
	e.Now = func() time.Time { return run.ObservedAt }
	if got := e.Summary(run).RefClass; got != model.RefOther {
		t.Fatalf("unknown default branch: ref class = %q", got)
	}
	e.DefaultBranch = func(repo string) string {
		if repo != run.Repo {
			t.Errorf("default branch asked for %q, want %q", repo, run.Repo)
		}
		return "trunk-x"
	}
	if got := e.Summary(run).RefClass; got != model.RefDefault {
		t.Fatalf("known default branch: ref class = %q", got)
	}
	run.Event = "pull_request"
	if got := e.Summary(run).RefClass; got != model.RefPR {
		t.Fatalf("pull request: ref class = %q", got)
	}
}
