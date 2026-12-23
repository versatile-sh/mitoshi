package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const timeoutWorkflow = `name: CI
on: push
jobs:
  lint:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - run: echo timeout-minutes: 99
  portability:
    name: portability (${{ matrix.os }})
    runs-on: ${{ matrix.os }}
    timeout-minutes: 30 # slow
    strategy:
      matrix:
        os: [macos-15-intel]
  named:
    name: "Friendly name"
    timeout-minutes: '45'
  dynamic:
    timeout-minutes: ${{ fromJSON(inputs.t) }}
  caller:
    uses: ./.github/workflows/inner.yml
    timeout-minutes: 5
  untimed:
    runs-on: ubuntu-latest
other:
  timeout-minutes: 1
`

func TestParseJobTimeouts(t *testing.T) {
	t.Parallel()
	defs := parseJobTimeouts(timeoutWorkflow)
	got := map[string]int{}
	for _, d := range defs {
		got[d.ID] = d.TimeoutMinutes
	}
	want := map[string]int{"lint": 10, "portability": 30, "named": 45}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %d want %d", k, got[k], v)
		}
	}
}

func TestMatchTimeout(t *testing.T) {
	t.Parallel()
	defs := parseJobTimeouts(timeoutWorkflow)
	cases := map[string]int{
		"lint":                         10,
		"portability (macos-15-intel)": 30,
		"Friendly name":                45,
		"lint (shard 1)":               10,
		"caller / inner":               0,
		"untimed":                      0,
		"unknown":                      0,
	}
	for name, want := range cases {
		if got := matchTimeout(defs, name); got != want {
			t.Errorf("%q: got %d want %d", name, got, want)
		}
	}
}

func contentsHandler(hits *atomic.Int32, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/contents/.github/workflows/ci.yml" || r.URL.Query().Get("ref") != "abc" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"encoding": "base64",
			"content":  base64.StdEncoding.EncodeToString([]byte(timeoutWorkflow)),
		})
	})
}

func timeoutRun() model.Run {
	return model.Run{
		RunRef:       model.RunRef{Repo: "o/r", ID: 1, Attempt: 1},
		WorkflowPath: ".github/workflows/ci.yml",
		SHA:          "abc",
		Jobs: []model.Job{
			{Name: "lint"},
			{Name: "portability (macos-15-intel)"},
			{Name: "caller / inner"},
		},
	}
}

func TestApplyTimeoutsCachedPerSHA(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(contentsHandler(&hits, http.StatusOK))
	t.Cleanup(srv.Close)
	s := NewSource(NewClient("t", srv.URL)).(*source)
	s.now = func() time.Time { return time.Unix(0, 0) }
	for range 3 {
		r := timeoutRun()
		s.askDefs(context.Background(), r)(&r)
		if r.Jobs[0].TimeoutMinutes != 10 || r.Jobs[1].TimeoutMinutes != 30 || r.Jobs[2].TimeoutMinutes != 0 {
			t.Fatalf("timeouts %+v", r.Jobs)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("contents fetched %d times, want 1", hits.Load())
	}
}

func TestApplyTimeoutsFetchErrorTolerated(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusInternalServerError, http.StatusNotFound} {
		var hits atomic.Int32
		srv := httptest.NewServer(contentsHandler(&hits, status))
		t.Cleanup(srv.Close)
		s := NewSource(NewClient("t", srv.URL)).(*source)
		r := timeoutRun()
		s.askDefs(context.Background(), r)(&r)
		for _, j := range r.Jobs {
			if j.TimeoutMinutes != 0 {
				t.Fatalf("status %d: timeout set %+v", status, j)
			}
		}
		if len(r.Jobs) != 3 {
			t.Fatalf("jobs lost")
		}
	}
}

const needsWorkflow = `name: CI
jobs:
  build:
    runs-on: ubuntu-latest
  lint:
    needs: build
    runs-on: ubuntu-latest
  test:
    needs: [build, "lint"] # both
    runs-on: ubuntu-latest
    strategy:
      matrix:
        shard: [1, 2]
  integ:
    runs-on: ubuntu-latest
    needs:
      - test
      - 'lint'
    timeout-minutes: 20
  deploy:
    needs:
    - integ
    uses: ./.github/workflows/deploy.yml
`

func TestParseJobDefsNeeds(t *testing.T) {
	t.Parallel()
	got := map[string][]string{}
	for _, d := range parseJobDefs(needsWorkflow) {
		got[d.ID] = d.Needs
	}
	want := map[string][]string{
		"build": nil, "lint": {"build"}, "test": {"build", "lint"}, "integ": {"test", "lint"}, "deploy": {"integ"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for id, needs := range want {
		if len(got[id]) != len(needs) {
			t.Errorf("%s: got %v want %v", id, got[id], needs)
			continue
		}
		for i := range needs {
			if got[id][i] != needs[i] {
				t.Errorf("%s: got %v want %v", id, got[id], needs)
			}
		}
	}
	timed := parseJobTimeouts(needsWorkflow)
	if len(timed) != 1 || timed[0].ID != "integ" || timed[0].TimeoutMinutes != 20 {
		t.Fatalf("timed = %+v", timed)
	}
}

func TestSetNeedsNamesTheJobsOfTheRun(t *testing.T) {
	t.Parallel()
	defs := parseJobDefs(needsWorkflow)
	defs[0].Name = "Build it"
	jobs := []model.Job{
		{Name: "Build it"}, {Name: "lint"}, {Name: "test (1)", Group: "test"}, {Name: "test (2)", Group: "test"},
		{Name: "integ"}, {Name: "deploy / ship"}, {Name: "from elsewhere"},
	}
	setNeeds(defs, jobs)
	want := [][]string{nil, {"Build it"}, {"Build it", "lint"}, {"Build it", "lint"}, {"test", "lint"}, {"integ"}, nil}
	for i, j := range jobs {
		if !slices.Equal(j.Needs, want[i]) {
			t.Errorf("%s needs %q, want %q", j.Name, j.Needs, want[i])
		}
	}
	alone := []model.Job{{Name: "lint"}}
	if setNeeds(defs, alone); !slices.Equal(alone[0].Needs, []string{"build"}) {
		t.Errorf("a need without a job yet = %q, want its id", alone[0].Needs)
	}
}

func TestWorkflowJobsShareOneFetchWithTimeouts(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(contentsHandler(&hits, http.StatusOK))
	t.Cleanup(srv.Close)
	s := NewSource(NewClient("t", srv.URL)).(*source)
	run := timeoutRun()
	s.askDefs(context.Background(), run)(&run)
	defs, err := s.WorkflowJobs(context.Background(), timeoutRun())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, d := range defs {
		ids[d.ID] = true
	}
	if !ids["untimed"] || !ids["caller"] || !ids["lint"] {
		t.Fatalf("defs = %+v", defs)
	}
	if hits.Load() != 1 {
		t.Fatalf("contents fetched %d times, want 1", hits.Load())
	}
}

func TestWorkflowJobsMissingFileIsEmptyAndCached(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(contentsHandler(&hits, http.StatusNotFound))
	t.Cleanup(srv.Close)
	s := NewSource(NewClient("t", srv.URL)).(*source)
	for range 2 {
		defs, err := s.WorkflowJobs(context.Background(), timeoutRun())
		if err != nil || len(defs) != 0 {
			t.Fatalf("defs=%v err=%v", defs, err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d", hits.Load())
	}
	if _, err := s.WorkflowJobs(context.Background(), model.Run{}); err == nil {
		t.Fatal("run without workflow path accepted")
	}
}
