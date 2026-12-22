package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestMCPRunThatStillGoesHidesLiveResultsFromACallerWhoMayNotReadThem(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, strings.Replace(ssoPolicy, `["read_runs", "read_samples", "read_analysis"]`, `["read_runs"]`, 1))
	f.srv.deps.Source, f.srv.deps.Branches = newBrowserFake(t), &model.BranchBook{}
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	f.hub.view.Run.Status = model.StatusInProgress
	f.hub.liveTests = []model.JobTests{{JobID: 13, Runner: "cypress", Done: 1, Total: 4, Suite: &model.SuiteState{Specs: 1}}}
	for user, group := range map[string]string{"alice": "platform", "carol": "contractors"} {
		session := f.signIn(t, user, []string{group}, user)
		f.allow(user, "o/web")
		text, isErr := toolText(t, mcpPostReq(f.h, mcpCall("get_e2e_run", `{"repo":"o/web","run_id":1}`), func(r *http.Request) { r.AddCookie(session); r.Header.Set("Origin", ssoPublicURL) }))
		var out struct {
			InProgress bool              `json:"in_progress"`
			Runs       []json.RawMessage `json:"runs"`
			Live       json.RawMessage   `json:"live"`
		}
		if isErr || json.Unmarshal([]byte(text), &out) != nil || !out.InProgress || len(out.Runs) != 1 {
			t.Fatalf("%s: %s", user, text)
		}
		if got := strings.Contains(string(out.Live), `"job_id":13`); got != (user == "alice") {
			t.Errorf("%s: live = %s", user, out.Live)
		}
	}
	rows, err := f.store.(store.Reader).AuditEntries(t.Context(), "o")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rows {
		if e.Action != "export" && strings.HasPrefix(e.Detail, "deny") {
			t.Errorf("a result without its live part is not a denial: %+v", e)
		}
	}
}
