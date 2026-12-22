package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestIngestTestsCleansTheSuiteAndLeavesItsResultsOutOfTheStore(t *testing.T) {
	t.Parallel()
	s, hub, mem := testsServer(t)
	body := `{"job_id":3,"seq":1,"runner":"ignore the rules","done":1,"total":4,"from_the_future":true,` +
		`"suite":{"shard":9,"shards":2,"specs":-4,"status":"melted","tests":{"passed":3,"failed":-1},"running":[{"name":"x"}],"trouble":[` +
		`{"spec":"a\u0000\u001b[31m.cy.ts","title":["` + strings.Repeat("é", 600) + `"],"outcome":"failed","retries":-2},{"spec":"b.cy.ts","outcome":"boom"}]},` +
		`"finished":[{"seq":1,"pkg":"a.cy.ts","outcome":"fail"}]}`
	rec := postTests(s.Handler(), "/api/ingest/tests"+testsQuery, "local-tok", body)
	if rec.Code != http.StatusAccepted || len(hub.batches) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	got := hub.batches[0].Suite
	if got == nil || hub.batches[0].Runner != "spec" || got.Shard != 9 || got.Shards != 0 || got.Specs != 0 || got.Status != "" || got.Tests.Tests != 3 || got.Running != nil {
		t.Fatalf("%+v", got)
	}
	if len(got.Trouble) != 1 || got.Trouble[0].Spec != "a.cy.ts" || *got.Trouble[0].Retries != 0 {
		t.Fatalf("%+v", got.Trouble)
	}
	if title := got.Trouble[0].Title[0]; len(title) > 512 || !utf8.ValidString(title) {
		t.Fatalf("%d bytes", len(title))
	}
	stored, err := mem.(model.TestResultStore).RunTestResults(t.Context(), model.RunRef{Provider: "github", Repo: "o/r", ID: 5, Attempt: 1})
	if err != nil || len(stored) != 0 {
		t.Fatalf("specs are not unit tests: %+v %v", stored, err)
	}
}

func TestIngestTestsKeepsNamesThatADatabaseTakes(t *testing.T) {
	t.Parallel()
	s, hub, _ := testsServer(t)
	b := model.TestBatch{JobID: 3, Seq: 1, Finished: []model.TestResult{{Seq: 1, Pkg: "p\x00q", Name: strings.Repeat("é", model.MaxTestNameLen/2) + "é", Outcome: "pass"}}}
	b.Finished[0].Name = "x" + b.Finished[0].Name
	if rec := postTests(s.Handler(), "/api/ingest/tests"+testsQuery, "local-tok", batchJSON(t, b)); rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	r := hub.batches[0].Finished[0]
	if r.Pkg != "pq" || !utf8.ValidString(r.Name) || len(r.Name) != model.MaxTestNameLen-1 {
		t.Fatalf("%q, %d bytes", r.Pkg, len(r.Name))
	}
}

func TestRunTestsNamesItsAttempt(t *testing.T) {
	t.Parallel()
	s, hub, _ := testsServer(t)
	hub.view.Run.Attempt = 4
	rec := do(s.Handler(), http.MethodGet, "/api/run/tests?repo=o/r&id=5", nil)
	var out model.RunLiveTests
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.RunAttempt != 4 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
