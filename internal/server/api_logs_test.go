package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
)

func TestParseLogQuery(t *testing.T) {
	t.Parallel()
	got := api.ParseLogQuery(`FAIL level:error -job:"test (2)" step:Install foo:bar "two words"`)
	want := []api.LogTerm{
		{Value: "fail"},
		{Field: "level", Value: "error"},
		{Field: "job", Value: "test (2)", Negate: true},
		{Field: "step", Value: "install"},
		{Value: "foo:bar"},
		{Value: "two words"},
	}
	if len(got) != len(want) {
		t.Fatalf("terms = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("term %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestMatchesLog(t *testing.T) {
	t.Parallel()
	l := model.LogLine{Repo: "o/vtc", Workflow: "ci", RunID: 123, Job: "test (1)", Step: "Run tests", Level: model.LevelError, Text: "FAIL TestX"}
	cases := []struct {
		q    string
		want bool
	}{
		{"", true},
		{"fail", true},
		{"fail missing", false},
		{"level:error", true},
		{"level:err", false},
		{"level:warn level:error", true},
		{"run:123", true},
		{"run:12", false},
		{"repo:vtc workflow:ci", true},
		{"repo:web", false},
		{"-job:test", false},
		{"-job:lint", true},
		{`step:"run tests"`, true},
	}
	for _, c := range cases {
		if got := api.MatchesLog(l, api.ParseLogQuery(c.q)); got != c.want {
			t.Errorf("%q = %v, want %v", c.q, got, c.want)
		}
	}
}

func TestLevelOf(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"##[error]Process completed with exit code 1.": model.LevelError,
		"--- FAIL: TestRetry (0.10s)":                  model.LevelError,
		"FAIL\tgithub.com/acme/svc\t0.152s":            model.LevelError,
		"panic: boom":                                  model.LevelError,
		"##[warning]Node 16 is deprecated":             model.LevelWarn,
		"npm WARN deprecated x":                        model.LevelWarn,
		"ok  \tgithub.com/acme/svc\t0.1s":              model.LevelInfo,
		"0 errors found":                               model.LevelInfo,
	}
	for text, want := range cases {
		if got := api.LevelOf(text); got != want {
			t.Errorf("%q = %q, want %q", text, got, want)
		}
	}
}

func TestHistogramBucketsEveryMatch(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).UnixMilli()
	times := []int64{base, base + 1000, base + 60000}
	h := api.HistogramOf(times, []bool{false, true, true}, time.Time{}, time.Time{})
	if len(h) != api.LogHistBuckets {
		t.Fatalf("buckets = %d", len(h))
	}
	var count, errs int
	for _, b := range h {
		count += b.Count
		errs += b.Errors
	}
	if count != 3 || errs != 2 || h[api.LogHistBuckets-1].Count != 1 {
		t.Fatalf("count=%d errs=%d last=%d", count, errs, h[api.LogHistBuckets-1].Count)
	}
	if got := api.HistogramOf(nil, nil, time.Time{}, time.Time{}); got == nil || len(got) != 0 {
		t.Fatalf("empty histogram = %v", got)
	}
}

type logFake struct {
	fakeDiag
	cached    map[int64]string
	byID      map[int64]model.Run
	uncontrol atomic.Int32
}

func (f *logFake) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	if !model.CachedLogsOnly(ctx) {
		f.uncontrol.Add(1)
	}
	text, ok := f.cached[jobID]
	if !ok {
		return model.JobLog{}, model.ErrLogNotCached
	}
	return model.JobLog{Text: text}, nil
}

func (f *logFake) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	return f.byID[id], nil
}

func logRun(id int64, conclusion model.Conclusion, jobIDs ...int64) model.Run {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	run := model.Run{
		RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted,
		Conclusion: conclusion, CreatedAt: start,
	}
	for _, jid := range jobIDs {
		run.Jobs = append(run.Jobs, model.Job{
			ID: jid, Name: "test", Status: model.StatusCompleted, Conclusion: conclusion, StartedAt: &start,
			Steps: []model.Step{{Number: 1, Name: "Run tests", Status: model.StatusCompleted, Conclusion: conclusion, StartedAt: &start}},
		})
	}
	return run
}

func logServer(t *testing.T, fake *logFake, runs []model.RunSummary) *Server {
	t.Helper()
	hub := newFakeHub()
	hub.runs["o/r"] = runs
	deps := Deps{Hub: hub, UI: testUI, Source: fake, Now: func() time.Time { return time.Unix(1700000000, 0) }}
	return New(deps, Options{Repos: []string{"o/r"}})
}

func TestLogSearchReadsCachedLogsOnly(t *testing.T) {
	t.Parallel()
	fake := &logFake{
		cached: map[int64]string{11: diagLog},
		byID: map[int64]model.Run{
			1: logRun(1, model.ConclusionFailure, 11),
			2: logRun(2, model.ConclusionSuccess, 22),
		},
	}
	srv := logServer(t, fake, []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 2, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess},
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
	})
	rec := do(srv.Handler(), "GET", "/api/logs?query=level:error&limit=10", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var out model.LogSearch
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Total != 3 || len(out.Lines) != 3 {
		t.Fatalf("total=%d lines=%d, want 3 error lines", out.Total, len(out.Lines))
	}
	for _, l := range out.Lines {
		if l.Level != model.LevelError || l.Repo != "o/r" || l.RunID != 1 || l.Job != "test" || l.JobID != 11 || l.T.IsZero() || l.N < 5 || l.N > 8 {
			t.Fatalf("line = %+v", l)
		}
	}
	if out.Coverage.Source != "cache" || out.Coverage.JobsSearched != 1 || out.Coverage.JobsNotCached != 1 || out.Coverage.RunsScanned != 2 {
		t.Fatalf("coverage = %+v", out.Coverage)
	}
	sum := 0
	for _, b := range out.Histogram {
		sum += b.Count
	}
	if sum != out.Total || out.Fields["job"][0].Value != "test" || out.Fields["job"][0].Count != 3 {
		t.Fatalf("histogram sum=%d fields=%v", sum, out.Fields)
	}
	if fake.uncontrol.Load() != 0 {
		t.Fatal("a log read was made without the cached-only context")
	}
}

func TestLogSearchLimitAndFilters(t *testing.T) {
	t.Parallel()
	fake := &logFake{cached: map[int64]string{11: diagLog}, byID: map[int64]model.Run{1: logRun(1, model.ConclusionFailure, 11)}}
	srv := logServer(t, fake, []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure},
	})
	var out model.LogSearch
	rec := do(srv.Handler(), "GET", "/api/logs?limit=2", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) != 2 || out.Total <= 2 {
		t.Fatalf("lines=%d total=%d", len(out.Lines), out.Total)
	}
	if out.Lines[0].T.Before(out.Lines[1].T) {
		t.Fatal("lines must be newest first")
	}
	rec = do(srv.Handler(), "GET", "/api/logs?query=repo:other", nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Total != 0 || out.Lines == nil || out.Histogram == nil {
		t.Fatalf("repo filter: %v %+v", err, out)
	}
	if do(srv.Handler(), "GET", "/api/logs?since=nope", nil).Code != http.StatusBadRequest {
		t.Fatal("bad since must be 400")
	}
}
