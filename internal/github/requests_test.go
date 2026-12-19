package github

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestClassNamesEachEndpointFamily(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"/repos/o/r/actions/runs?per_page=30":                    "runs_list",
		"/repos/o/r/actions/workflows/ci.yml/runs":               "runs_list",
		"/repos/o/r/actions/runs/9/attempts/2":                   "run",
		"/repos/o/r/actions/runs/9/attempts/2/jobs?per_page=100": "jobs",
		"/repos/o/r/actions/jobs/5/logs":                         "logs",
		"/repos/o/r/actions/runs/9/artifacts?per_page=20":        "artifacts",
		"/repos/o/r/pulls?state=open":                            "pulls",
		"/repos/o/r/actions/runners":                             "other",
	} {
		if got := requestClass("https://api.github.com" + path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}

func TestRequestCountsSplitBilledFromConditional(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = fmt.Fprint(w, `{"workflow_runs":[]}`)
	}))
	defer srv.Close()
	before := RequestCounts()
	c := NewClient("tok", srv.URL)
	for range 3 {
		var out struct{}
		if err := c.GetJSON(context.Background(), "/repos/o/r/actions/runs", &out); err != nil {
			t.Fatal(err)
		}
	}
	after := RequestCounts()
	if got := after["runs_list/billed"] - before["runs_list/billed"]; got != 1 {
		t.Errorf("billed = %d, want 1", got)
	}
	if got := after["runs_list/conditional"] - before["runs_list/conditional"]; got < 1 {
		t.Errorf("conditional = %d, want at least 1", got)
	}
	var buf bytes.Buffer
	WriteRequestMetrics(&buf)
	if !strings.Contains(buf.String(), `mitoshi_github_requests_total{class="runs_list",result="billed"}`) {
		t.Errorf("metrics = %s", buf.String())
	}
}

func TestCompletedRunIsNeverRequestedTwice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"r"`)
		_, _ = fmt.Fprint(w, `{"status":"completed","conclusion":"success"}`)
	}))
	defer srv.Close()
	before := RequestCounts()
	c := NewClient("tok", srv.URL)
	for range 3 {
		var out struct{}
		if err := c.GetJSON(context.Background(), "/repos/o/r/actions/runs/77/attempts/1", &out); err != nil {
			t.Fatal(err)
		}
	}
	after := RequestCounts()
	if got := after["run/billed"] - before["run/billed"] + after["run/conditional"] - before["run/conditional"]; got != 1 {
		t.Errorf("requests for a completed run = %d, want 1", got)
	}
}
