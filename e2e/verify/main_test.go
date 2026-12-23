package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func fakeAPI(t *testing.T, view viewDoc, diag diagnosis, log string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) { write(w, view) })
	mux.HandleFunc("/api/run/diagnosis", func(w http.ResponseWriter, r *http.Request) { write(w, diag) })
	mux.HandleFunc("/api/run/logs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, log)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func testSuite(base string) *suite {
	return newSuite(config{base: base, server: base, repo: "o/r", run: 7, attempt: 1, budgetPct: 5}, &http.Client{Timeout: 5 * time.Second})
}

func TestParseFlagsRequiresRun(t *testing.T) {
	t.Parallel()
	if _, err := parseFlags(nil, func(string) string { return "" }, io.Discard); err == nil {
		t.Fatal("want an error without -run")
	}
	c, err := parseFlags([]string{"-run", "9", "-base", "http://x"}, func(k string) string { return map[string]string{"MITOSHI_E2E_TOKEN": "tok"}[k] }, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.run != 9 || c.server != "http://x" || c.bearer != "tok" {
		t.Fatalf("config = %+v", c)
	}
}

func TestMetricValue(t *testing.T) {
	t.Parallel()
	body := "# TYPE x counter\nmitoshi_webhook_deliveries_total{result=\"accepted\"} 2\nmitoshi_webhook_deliveries_total{result=\"duplicate\"} 1\n"
	if got := metricValue(body, "mitoshi_webhook_deliveries_total", "result", "accepted"); got != 2 {
		t.Errorf("accepted = %v", got)
	}
	if got := metricValue(body, "mitoshi_webhook_deliveries_total", "result", "bad_signature"); got != 0 {
		t.Errorf("bad_signature = %v", got)
	}
}

func TestRenderExitCodes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		rs   []result
		want int
	}{
		{"all pass", []result{{"A", "a", pass, ""}}, exitOK},
		{"skip alone is never a pass", []result{{"A", "a", pass, ""}, {"B", "b", skip, "x"}}, exitSkip},
		{"fail wins over skip", []result{{"A", "a", skip, ""}, {"B", "b", fail, "x"}}, exitFail},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		if got := render(&out, tc.rs); got != tc.want {
			t.Errorf("%s: exit %d, want %d", tc.name, got, tc.want)
		}
		if !strings.Contains(out.String(), "PASS") {
			t.Errorf("%s: no summary in %q", tc.name, out.String())
		}
	}
}

func TestDiagCaseMatchesKindToolAndText(t *testing.T) {
	t.Parallel()
	view := viewDoc{Jobs: []jobView{{ID: 11, Name: "go-test-fail"}}}
	good := diagnosis{Failures: []failure{{JobID: 11, Kind: "test", Tool: "go test", Title: "TestE2EFail failed", Test: "TestE2EFail"}}}
	srv := fakeAPI(t, view, good, "")
	st, detail := testSuite(srv.URL).checkDiagCase(context.Background(), diagCases[0])
	if st != pass {
		t.Fatalf("status %s: %s", st, detail)
	}
	wrong := diagnosis{Failures: []failure{{JobID: 11, Kind: "lint", Tool: "golangci-lint", Title: "x"}}}
	srv2 := fakeAPI(t, view, wrong, "")
	if st, _ := testSuite(srv2.URL).checkDiagCase(context.Background(), diagCases[0]); st != fail {
		t.Fatalf("a lint failure must not satisfy the go test case, got %s", st)
	}
}

func TestGateNeedsUpstreamFailures(t *testing.T) {
	t.Parallel()
	view := viewDoc{Jobs: []jobView{{ID: 5, Name: "ci-ok"}}}
	cases := []struct {
		name string
		up   []string
		want status
	}{
		{"three upstream", []string{"a", "b", "c"}, pass},
		{"one upstream", []string{"a"}, fail},
	}
	for _, tc := range cases {
		d := diagnosis{Failures: []failure{{JobID: 5, Kind: "gate", Title: "Red only because a, b, c failed", Upstream: tc.up}}}
		srv := fakeAPI(t, view, d, "")
		if st, detail := checkGate(context.Background(), testSuite(srv.URL)); st != tc.want {
			t.Errorf("%s: %s %s", tc.name, st, detail)
		}
	}
}

func TestSecretMaskCheck(t *testing.T) {
	t.Parallel()
	view := viewDoc{Jobs: []jobView{{ID: 3, Name: "go-test-fail", StepViews: []stepView{{Number: 2, Name: "Unit tests"}}}}}
	cases := []struct {
		name string
		log  string
		want status
	}{
		{"masked", "value ***\n--- FAIL: TestE2EFail\n", pass},
		{"leaked", "value " + maskedValue + "\n", fail},
		{"nothing to prove", "--- FAIL: TestE2EFail\n", fail},
	}
	for _, tc := range cases {
		srv := fakeAPI(t, view, diagnosis{}, tc.log)
		s := testSuite(srv.URL)
		var got status
		for _, ch := range graphAndLogChecks() {
			if ch.id == "X02" {
				got, _ = ch.run(context.Background(), s)
			}
		}
		if got != tc.want {
			t.Errorf("%s: %s", tc.name, got)
		}
	}
}

func TestLiveObservationRecordsMovingProgress(t *testing.T) {
	t.Parallel()
	o := liveObservation{pcts: map[string]bool{}}
	for _, pct := range []float64{12, 35, 61} {
		v := &viewDoc{HasSample: true, ETAS: 30, Jobs: []jobView{{Name: "profile", Status: "in_progress", Footprint: &footprint{Samples: int(pct)},
			StepViews: []stepView{{Name: "Go tests", Status: "in_progress", Progress: &progress{Level: "measured", Pct: pct}}}}}}
		v.Run.Status = "in_progress"
		v.Analysis.Findings = []finding{{Detector: "PAR001", Provisional: true}}
		o.record(v)
	}
	if !o.sawRunning || !o.sawProgress || !o.sawSamples || !o.sawETA || !o.sawProvisional || len(o.pcts) != 3 || o.maxFootprint != 61 {
		t.Fatalf("observation = %+v", o)
	}
}

func TestSinkCheckRequiresSignedWebhookAndNoDuplicates(t *testing.T) {
	t.Parallel()
	events := []sinkEvent{
		{Path: "/hook", SignatureOK: true, Schema: "mitoshi/notify/1", Delivery: "d1"},
		{Path: "/slack", Text: "run failed"},
		{Path: "/generic"},
	}
	serve := func(evs []sinkEvent) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(evs) }))
		t.Cleanup(srv.Close)
		return srv
	}
	srv := serve(events)
	s := testSuite("http://unused")
	s.cfg.sink = srv.URL
	if st, detail := checkSinks(context.Background(), s); st != pass {
		t.Fatalf("%s: %s", st, detail)
	}
	bad := append([]sinkEvent{}, events...)
	bad[0].SignatureOK = false
	s.cfg.sink = serve(bad).URL
	if st, _ := checkSinks(context.Background(), s); st != fail {
		t.Fatalf("a bad signature must fail, got %s", st)
	}
}
