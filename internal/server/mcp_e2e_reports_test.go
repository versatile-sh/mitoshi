package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestMCPErrorsKeepTheCountsWithoutTheText(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	putAll(t, f.store, failedRun("o/web", 1, time.Hour, groupOf(totalError, "secret text", 2, nil)), failedRun("o/secret", 2, time.Hour, groupOf(clickError, "other text", 9, nil)))
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	call := func(c *http.Cookie, args string) (string, bool) {
		return toolText(t, mcpPostReq(f.h, mcpCall("list_e2e_errors", args), func(r *http.Request) { r.AddCookie(c); r.Header.Set("Origin", ssoPublicURL) }))
	}
	for _, args := range []string{`{"repo":"o/web"}`, `{"repo":"o/web","error":"` + totalError + `"}`} {
		if text, failed := call(alice, args); failed || !strings.Contains(text, "secret text") || !strings.Contains(text, `"can_read_text":true`) || strings.Contains(text, "o/secret") {
			t.Errorf("with export %s: %s", args, text)
		}
		if text, failed := call(carol, args); failed || strings.Contains(text, "secret text") || !strings.Contains(text, `"can_read_text":false`) || !strings.Contains(text, `"count":2`) {
			t.Errorf("without export %s: %s", args, text)
		}
		if text, failed := call(alice, strings.Replace(args, "o/web", "o/secret", 1)); !failed || !strings.Contains(text, "not found") {
			t.Errorf("foreign %s: %s", args, text)
		}
	}
	if text, _ := call(alice, `{"repo":"o/web","error":"`+totalError+`"}`); !strings.Contains(text, `"tests_total":1`) || !strings.Contains(text, "e2e/pay.spec.ts") {
		t.Errorf("the tests of one error = %s", text)
	}
	for ref, want := range map[string]string{model.RefDefault: `"count":2`, model.RefPR: `"errors":[]`} {
		if text, failed := call(alice, `{"repo":"o/web","ref":"`+ref+`"}`); failed || !strings.Contains(text, want) {
			t.Errorf("runs of %s: %s", ref, text)
		}
	}
	if text, failed := call(alice, `{"repo":"o/web","since":"nope"}`); !failed || !strings.Contains(text, "since") {
		t.Errorf("a wrong time range = %s", text)
	}
}

func TestMCPMachinesForecastOneRun(t *testing.T) {
	t.Parallel()
	call := func(status model.Status) (string, bool) {
		hub := newFakeHub()
		hub.view = diagView("o/r")
		hub.view.Run.Status = status
		for i, took := range []time.Duration{250 * time.Second, 130 * time.Second} {
			from := diagNow.Add(-time.Hour)
			to := from.Add(took)
			hub.view.Run.Jobs = append(hub.view.Run.Jobs, model.Job{ID: int64(20 + i), Name: fmt.Sprintf("browser (%d/2)", i+1), StartedAt: &from, CompletedAt: &to})
		}
		srv := newTestServer(t, hub, nil, Options{IngestToken: "tok"})
		srv.deps.Source, srv.deps.Branches = timedBrowser{newBrowserFake(t)}, &model.BranchBook{}
		srv.resyncAPI()
		return toolText(t, mcpPostReq(srv.Handler(), mcpCall("get_e2e_machines", `{"repo":"o/r","run_id":1}`), withToken))
	}
	if text, failed := call(model.StatusCompleted); failed || !strings.Contains(text, `"best":3`) || !strings.Contains(text, `"spec":"e2e/0.spec.ts"`) || !strings.Contains(text, `"duration_ms":250000`) {
		t.Errorf("finished run = %s", text)
	}
	if text, failed := call(model.StatusInProgress); !failed || !strings.Contains(text, "the run is not over") {
		t.Errorf("run that is still going = %s", text)
	}
}
