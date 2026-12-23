package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func (h *fakeHub) IngestTests(ref model.RunRef, b model.TestBatch) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.testsErr != nil {
		return h.testsErr
	}
	h.batches = append(h.batches, b)
	return nil
}

func (h *fakeHub) RunTests(model.RunRef) []model.JobTests { return h.liveTests }

const testsQuery = "?repo=o/r&run_id=5&run_attempt=1"

func postTests(h http.Handler, target, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, bytes.NewReader([]byte(body)))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "198.51.100.1:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func testsServer(t *testing.T) (*Server, *fakeHub, model.Store) {
	t.Helper()
	mem, err := store.Open("memory")
	if err != nil {
		t.Fatal(err)
	}
	hub := newFakeHub()
	hub.view = model.RunView{Run: model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 5, Attempt: 1}}}
	return newTestServer(t, hub, mem, Options{IngestToken: "local-tok"}), hub, mem
}

func batchJSON(t *testing.T, b model.TestBatch) string {
	t.Helper()
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestIngestTestsStoresResultsAndFeedsTheHub(t *testing.T) {
	t.Parallel()
	s, hub, mem := testsServer(t)
	b := model.TestBatch{JobID: 3, Seq: 1, Runner: "go test", Done: 1, Running: []model.LiveTest{{Pkg: "p", Name: "TestA", ElapsedS: 1}},
		Finished: []model.TestResult{
			{Seq: 1, Pkg: "p", Name: "TestB", Outcome: "fail", DurationS: 2, Output: []string{"token=abcdef0123456789abcdef", "boom"}},
			{Seq: 2, Pkg: "p", Name: "TestC", Outcome: "weird"},
		}}
	rec := postTests(s.Handler(), "/api/ingest/tests"+testsQuery, "local-tok", batchJSON(t, b))
	if rec.Code != http.StatusAccepted || len(hub.batches) != 1 || len(hub.batches[0].Finished) != 1 {
		t.Fatalf("%d %s %+v", rec.Code, rec.Body.String(), hub.batches)
	}
	got, err := mem.(model.TestResultStore).RunTestResults(t.Context(), model.RunRef{Provider: "github", Repo: "o/r", ID: 5, Attempt: 1})
	if err != nil || len(got[3]) != 1 || got[3][0].Name != "TestB" {
		t.Fatalf("%+v %v", got, err)
	}
	if strings.Contains(strings.Join(got[3][0].Output, ""), "abcdef0123") {
		t.Fatalf("output not redacted: %v", got[3][0].Output)
	}
	rec = do(s.Handler(), http.MethodGet, "/api/run/tests?repo=o/r&id=5&attempt=1", nil)
	var out model.RunLiveTests
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Jobs) != 1 || out.Jobs[0].JobID != 3 || out.Jobs[0].Failed != 1 || len(out.Jobs[0].Finished) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestIngestTestsRunTestsPrefersLiveStateOverStored(t *testing.T) {
	t.Parallel()
	s, hub, _ := testsServer(t)
	hub.liveTests = []model.JobTests{{JobID: 3, Seq: 4, Running: []model.LiveTest{{Pkg: "p", Name: "TestA"}}}}
	rec := do(s.Handler(), http.MethodGet, "/api/run/tests?repo=o/r&id=5&attempt=1", nil)
	var out model.RunLiveTests
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || len(out.Jobs) != 1 || len(out.Jobs[0].Running) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestIngestTestsRejections(t *testing.T) {
	t.Parallel()
	s, hub, _ := testsServer(t)
	h := s.Handler()
	ok := batchJSON(t, model.TestBatch{JobID: 3, Seq: 1})
	for _, tc := range []struct {
		name, target, token, body string
		code                      int
	}{
		{"no token", "/api/ingest/tests" + testsQuery, "", ok, 401},
		{"wrong token", "/api/ingest/tests" + testsQuery, "nope", ok, 401},
		{"missing run", "/api/ingest/tests?repo=o/r", "local-tok", ok, 400},
		{"repo not served", "/api/ingest/tests?repo=x/y&run_id=5&run_attempt=1", "local-tok", ok, 403},
		{"not json", "/api/ingest/tests" + testsQuery, "local-tok", "{nope", 400},
		{"no job", "/api/ingest/tests" + testsQuery, "local-tok", batchJSON(t, model.TestBatch{Seq: 1}), 400},
		{"no seq", "/api/ingest/tests" + testsQuery, "local-tok", batchJSON(t, model.TestBatch{JobID: 3}), 400},
		{"too many results", "/api/ingest/tests" + testsQuery, "local-tok", batchJSON(t, model.TestBatch{JobID: 3, Seq: 1, Finished: make([]model.TestResult, model.MaxBatchResults+1)}), 400},
		{"oversize body", "/api/ingest/tests" + testsQuery, "local-tok", `{"runner":"` + strings.Repeat("x", 2<<20) + `"}`, 413},
	} {
		if rec := postTests(h, tc.target, tc.token, tc.body); rec.Code != tc.code {
			t.Errorf("%s: %d (%s), want %d", tc.name, rec.Code, rec.Body.String(), tc.code)
		}
	}
	if len(hub.batches) != 0 {
		t.Fatalf("hub saw %d rejected batches", len(hub.batches))
	}
	hub.testsErr = live.ErrUnknownRun
	if rec := postTests(h, "/api/ingest/tests"+testsQuery, "local-tok", ok); rec.Code != http.StatusConflict {
		t.Fatalf("unknown run: %d", rec.Code)
	}
	hub.testsErr = live.ErrUnknownJob
	if rec := postTests(h, "/api/ingest/tests"+testsQuery, "local-tok", ok); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown job: %d", rec.Code)
	}
}

func TestTestProfileAndHistoryFromStoredResults(t *testing.T) {
	t.Parallel()
	s, _, mem := testsServer(t)
	rs := mem.(model.TestResultStore)
	base := time.Now().UTC().Add(-time.Hour)
	for id := int64(1); id <= 4; id++ {
		dur := 1.0
		if id == 4 {
			dur = 3
		}
		ref := model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}
		err := rs.PutTestResults(t.Context(), ref, 1, []model.TestResult{
			{Seq: 1, Pkg: "p", Name: "TestSlow", Outcome: "pass", DurationS: dur, At: base.Add(time.Duration(id) * time.Minute)},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	stored := model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: 4, Attempt: 1}, Number: 812, Workflow: "ci", Branch: "main", SHA: "a1b2c3d", Status: model.StatusCompleted, CreatedAt: base}
	if err := mem.PutRun(t.Context(), stored); err != nil {
		t.Fatal(err)
	}
	rec := do(s.Handler(), http.MethodGet, "/api/tests/profile?repo=o/r", nil)
	var p model.TestProfile
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &p) != nil || p.Runs != 4 || len(p.Slowest) != 1 || len(p.Regressions) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	rec = do(s.Handler(), http.MethodGet, "/api/tests/history?repo=o/r&pkg=p&name=TestSlow", nil)
	var h []model.TestHistoryPoint
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &h) != nil || len(h) != 4 || h[3].DurationS != 3 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if named := (model.RunName{RunNumber: 812, Workflow: "ci", Branch: "main", SHA: "a1b2c3d"}); h[3].RunName != named || h[2].RunName != (model.RunName{}) {
		t.Fatalf("names of the runs: %+v then %+v", h[2].RunName, h[3].RunName)
	}
	if rec := do(s.Handler(), http.MethodGet, "/api/tests/history?repo=o/r", nil); rec.Code != 400 {
		t.Fatalf("missing pkg: %d", rec.Code)
	}
	if rec := do(s.Handler(), http.MethodGet, "/api/tests/history?repo=x/y&pkg=p", nil); rec.Code != 404 {
		t.Fatalf("other repo: %d", rec.Code)
	}
}
