package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestMCPReadsTheReplayOfAFailedTest(t *testing.T) {
	t.Parallel()
	call := func(fake *fakeBrowser, args string) (string, bool) {
		hub := newFakeHub()
		hub.view = diagView("o/r")
		srv := newTestServer(t, hub, nil, Options{IngestToken: "tok"})
		srv.deps.Source, srv.deps.Branches = fake, &model.BranchBook{}
		srv.resyncAPI()
		return toolText(t, mcpPostReq(srv.Handler(), mcpCall("get_e2e_replay", `{"repo":"o/r","run_id":1,"test":"`+payID+`"`+args+`}`), withToken))
	}
	text, failed := call(newReplayFake(t, checkoutTrace(t)), "")
	var doc struct {
		Tool       string `json:"tool"`
		Retry      int    `json:"retry"`
		FailedStep int    `json:"failed_step"`
		StepsTotal int    `json:"steps_total"`
		Steps      []struct {
			Step      int               `json:"step"`
			Failed    bool              `json:"failed"`
			Untrusted map[string]string `json:"untrusted"`
		} `json:"steps"`
	}
	if err := json.Unmarshal([]byte(text), &doc); failed || err != nil {
		t.Fatalf("%v: %s", err, text)
	}
	last := doc.Steps[len(doc.Steps)-1]
	if doc.Tool != "playwright" || doc.Retry != 0 || doc.FailedStep != 18 || doc.StepsTotal != 18 || last.Step != 18 || !last.Failed || !strings.Contains(last.Untrusted["error"], "Payment pending") {
		t.Errorf("replay = %s", text)
	}
	if text, failed := call(newReplayFake(t, checkoutTrace(t)), `,"retry":1`); !failed || !strings.Contains(text, "not found") {
		t.Errorf("an attempt without a recording = %s", text)
	}
	gone := newReplayFake(t, checkoutTrace(t))
	gone.gone = true
	tomorrow := string(zipOf(t, map[string]string{"test.trace": `{"version":99,"type":"context-options","playwrightVersion":"9.9.9","options":{}}` + "\n"}))
	for says, fake := range map[string]*fakeBrowser{
		"GitHub has deleted this file": gone, "cannot read this version of the file": newReplayFake(t, tomorrow), "the file is damaged": newReplayFake(t, checkoutTrace(t)[:2000]),
	} {
		if text, failed := call(fake, ""); !failed || !strings.Contains(text, says) {
			t.Errorf("%q = %s", says, text)
		}
	}
}

func TestMCPReplayNeedsExport(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	f.srv.deps.Source, f.srv.deps.Branches = newReplayFake(t, checkoutTrace(t)), &model.BranchBook{}
	f.srv.resyncAPI()
	f.hub.view = diagView("o/web")
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	f.allow("alice", "o/web")
	f.allow("carol", "o/web")
	call := func(c *http.Cookie, repo string) (string, bool) {
		args := `{"repo":"` + repo + `","run_id":1,"test":"` + payID + `"}`
		return toolText(t, mcpPostReq(f.h, mcpCall("get_e2e_replay", args), func(r *http.Request) { r.AddCookie(c); r.Header.Set("Origin", ssoPublicURL) }))
	}
	if text, failed := call(alice, "o/web"); failed || !strings.Contains(text, `"failed_step":18`) {
		t.Errorf("with export = %s", text)
	}
	for _, c := range []struct {
		who  *http.Cookie
		repo string
	}{{carol, "o/web"}, {alice, "o/secret"}} {
		if text, failed := call(c.who, c.repo); !failed || !strings.Contains(text, "not found") || strings.Contains(text, "Payment") {
			t.Errorf("%s = %s", c.repo, text)
		}
	}
}
