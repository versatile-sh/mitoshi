package sampler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestRunQueryOnlyWithIngestTokenAndRunIdentity(t *testing.T) {
	t.Parallel()
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	full := map[string]string{IngestTokenEnv: "t", "GITHUB_REPOSITORY": "o/r", "GITHUB_RUN_ID": "5", "GITHUB_RUN_ATTEMPT": "2"}
	if got := runQuery(env(full)); got != "?repo=o%2Fr&run_attempt=2&run_id=5" {
		t.Fatalf("%q", got)
	}
	delete(full, IngestTokenEnv)
	if got := runQuery(env(full)); got != "" {
		t.Fatalf("OIDC mode must not add a query: %q", got)
	}
	if got := runQuery(env(map[string]string{IngestTokenEnv: "t"})); got != "" {
		t.Fatalf("%q", got)
	}
}

func TestQueryReachesBothEndpoints(t *testing.T) {
	t.Parallel()
	var paths []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(ts.Close)
	relay := NewIngestRelayFor(ts.URL, "?repo=o%2Fr&run_id=5&run_attempt=1", staticToken("t"), ts.Client(), newClock().now, &bytes.Buffer{})
	relay.Push(mk(0, 1, 1))
	relay.(TestsRelay).PushTests(model.TestBatch{Seq: 1})
	relay.Close(context.Background())
	if len(paths) != 2 {
		t.Fatalf("%v", paths)
	}
	want := map[string]bool{"/api/ingest?repo=o%2Fr&run_id=5&run_attempt=1": true, "/api/ingest/tests?repo=o%2Fr&run_id=5&run_attempt=1": true}
	for _, p := range paths {
		if !want[p] {
			t.Fatalf("unexpected %q", p)
		}
	}
}
