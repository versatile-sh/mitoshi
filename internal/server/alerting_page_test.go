package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

type chatRoom struct {
	*httptest.Server
	mu  sync.Mutex
	got []string
}

func newChatRoom(t *testing.T) *chatRoom {
	t.Helper()
	c := &chatRoom{}
	c.Server = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.got = append(c.got, r.URL.Path+" "+string(body))
	}))
	t.Cleanup(c.Close)
	return c
}

func (c *chatRoom) said(path, text string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, g := range c.got {
		if strings.HasPrefix(g, path+" ") && strings.Contains(g, text) {
			n++
		}
	}
	return n
}

func (r *running) text() string {
	r.t.Helper()
	b, err := os.ReadFile(r.file)
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

func (r *running) kept() []string {
	r.t.Helper()
	list, err := os.ReadDir(filepath.Join(r.home, "config", "mitoshi", "secrets", "sinks"))
	if err != nil && !os.IsNotExist(err) {
		r.t.Fatal(err)
	}
	out := []string{}
	for _, e := range list {
		out = append(out, e.Name())
	}
	return out
}

func (r *running) patch(want int, body string) map[string]any {
	r.t.Helper()
	code, doc := r.ask(http.MethodPatch, "/api/settings", body)
	if code != want {
		r.t.Fatalf("PATCH %s: %d %v", body, code, doc)
	}
	return doc
}

func fieldsOf(doc map[string]any) string {
	return strings.Join(rowsOf(doc["errors"], "field"), " ")
}

func TestARuleIsWrittenChangedSwitchedAndRemovedInThePage(t *testing.T) {
	r := startServe(t, "# mine\nrules:\n  # slow ones\n  - id: OLD\n    title: Old\n    when: { duration_s: \">9000\" }\n    severity: low\n")
	for body, field := range map[string]string{
		`{"rules":{"SLOW":{"title":"Slow","severity":"low","when":{"step_name":"("}}}}`:       "rules.SLOW.step_name",
		`{"rules":{"SLOW":{"title":"","severity":"low","when":{"duration_s":">1"}}}}`:         "rules.SLOW.title",
		`{"rules":{"SLOW":{"title":"Slow","severity":"loud","when":{"duration_s":">1"}}}}`:    "rules.SLOW.severity",
		`{"rules":{"SLOW":{"title":"Slow","severity":"low","when":{"duration_s":"long"}}}}`:   "rules.SLOW.duration_s",
		`{"rules":{"SLOW":{"title":"Slow","severity":"low","when":{}}}}`:                      "rules.SLOW.when",
		`{"rules":{"slow job":{"title":"Slow","severity":"low","when":{"duration_s":">1"}}}}`: "rules.slow job.id",
		`{"rules":{"PAR001":{"title":"Slow","severity":"low","when":{"duration_s":">1"}}}}`:   "rules.PAR001.id",
		`{"rules":{"NONE":null}}`: "rules.NONE",
		`{"rules":{"SLOW":{"title":"Slow","severity":"low","when":{"duration_s":">1"}}},"detectors":{"NO":{}}}`: "detectors.NO",
	} {
		if got := fieldsOf(r.patch(http.StatusUnprocessableEntity, body)); got != field {
			t.Errorf("%s: the mistake is at %q, want %q", body, got, field)
		}
	}
	if code, _ := r.ask(http.MethodPatch, "/api/settings", `{"rules":{"SLOW":{"title":"Slow","severity":"low","when":{"duration":">1"}}}}`); code != http.StatusBadRequest {
		t.Errorf("a key that does not exist: %d", code)
	}
	if strings.Contains(r.text(), "SLOW") {
		t.Fatalf("a refused rule is in the file:\n%s", r.text())
	}
	r.patch(http.StatusOK, `{"rules":{"SLOW":{"title":"Slow job","severity":"high","action":"Split it","when":{"duration_s":">1","conclusion":["failure"]}}}}`)
	if text := r.text(); !strings.Contains(text, "# slow ones\n  - id: OLD\n    title: Old\n") || !strings.Contains(text, "  - id: SLOW\n    title: \"Slow job\"\n    when: { conclusion: [\"failure\"], duration_s: \">1\" }\n    severity: high\n    action: \"Split it\"\n") {
		t.Errorf("the file:\n%s", text)
	}
	r.until("the new rule finds something in a run of before", func() bool { return r.found("SLOW") })
	rules := r.get("/api/alerting")["rules"].([]any)
	if last := rules[1].(map[string]any); last["id"] != "SLOW" || last["enabled"] != true || last["rule"].(map[string]any)["when"].(map[string]any)["duration_s"] != ">1" {
		t.Errorf("the alerting page has %v", last)
	}
	r.patch(http.StatusOK, `{"detectors":{"SLOW":{"enabled":false}}}`)
	r.until("the rule is off", func() bool { return !r.found("SLOW") })
	r.patch(http.StatusOK, `{"detectors":{"SLOW":{"enabled":true}}}`)
	r.until("the rule is on again", func() bool { return r.found("SLOW") })
	r.patch(http.StatusOK, `{"detectors":{"SLOW":{"enabled":false}}}`)
	r.patch(http.StatusOK, `{"rules":{"SLOW":null}}`)
	if text := r.text(); strings.Contains(text, "SLOW") || !strings.Contains(text, "# mine") {
		t.Errorf("a removed rule stays in the file:\n%s", text)
	}
	r.until("the file is read as the page wrote it", func() bool { return len(rowsOf(r.loaded()["errors"], "message")) == 0 })
}

func TestASinkIsWrittenTestedChangedAndRemovedInThePage(t *testing.T) {
	there := newChatRoom(t)
	t.Setenv("MITOSHI_TEST_CHAT", there.URL+"/by-name/s3cret")
	r := startServe(t, "# mine\n", "--sync", "background", "--fast", "1s", "--slow", "1s")
	sink := func(rest string) string {
		return `{"sinks":{"our-chat":{"type":"generic","on":["failure"]` + rest + `}}}`
	}
	for body, field := range map[string]string{
		`{"sinks":{"our chat":{"type":"generic","on":["failure"],"url":{"env":"X"}}}}`:                            "sinks.our chat.name",
		`{"sinks":{"../../x":{"type":"generic","on":["failure"],"url":{"value":"https://example.com"}}}}`:         "sinks.../../x.name",
		`{"sinks":{"our-chat":{"type":"pigeon","on":["failure"],"url":{"env":"X"}}}}`:                             "sinks.our-chat.type",
		`{"sinks":{"our-chat":{"type":"http","on":["failure"],"url":{"env":"X"}}}}`:                               "sinks.our-chat.type",
		`{"sinks":{"our-chat":{"type":"generic","on":["sunrise"],"url":{"value":"https://example.com"}}}}`:        "sinks.our-chat.on",
		`{"sinks":{"our-chat":{"type":"generic","on":[],"url":{"value":"https://example.com"}}}}`:                 "sinks.our-chat.on",
		sink(`,"repos":["nope"],"url":{"value":"https://example.com"}`):                                           "sinks.our-chat.repos",
		sink(`,"url":{"value":"http://example.com/s3cret"}`):                                                      "sinks.our-chat.url",
		sink(`,"url":{"env":"MITOSHI_TEST_NOT_SET"}`):                                                             "sinks.our-chat.url",
		sink(`,"url":{"env":"MITOSHI_TEST_CHAT","value":"https://example.com"}`):                                  "sinks.our-chat.url",
		`{"sinks":{"our-chat":{"type":"webhook","on":["failure"],"url":{"value":"https://example.com/s3cret"}}}}`: "sinks.our-chat.secret",
		`{"sinks":{"our-chat":{"type":"webhook","on":["failure"],"url":{"env":"MITOSHI_TEST_CHAT"}}}}`:            "sinks.our-chat.secret",
		sink(``): "sinks.our-chat",
		sink(`,"url":{"value":"https://example.com"},"token":{"value":"s3cret"}`): "sinks.our-chat",
		`{"sinks":{"nobody":null}}`: "sinks.nobody",
	} {
		doc := r.patch(http.StatusUnprocessableEntity, body)
		if got := fieldsOf(doc); got != field {
			t.Errorf("%s: the mistake is at %q, want %q", body, got, field)
		}
		if raw, err := json.Marshal(doc); err != nil || strings.Contains(string(raw), "s3cret") {
			t.Errorf("an answer holds the secret: %s, %v", raw, err)
		}
	}
	if kept := r.kept(); len(kept) != 0 || r.text() != "# mine\n" {
		t.Fatalf("a refused sink left %v and\n%s", kept, r.text())
	}
	r.patch(http.StatusOK, sink(`,"url":{"value":" `+there.URL+`/one/s3cret "}`))
	kept := r.kept()
	if len(kept) != 1 || !strings.HasPrefix(kept[0], "our-chat-url-") || !strings.Contains(r.text(), "url_file: secrets/sinks/"+kept[0]) || strings.Contains(r.text(), "s3cret") {
		t.Fatalf("kept %v, the file:\n%s", kept, r.text())
	}
	if st, err := os.Stat(filepath.Join(r.home, "config", "mitoshi", "secrets", "sinks", kept[0])); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("the secret is open to others: %v, %v", st, err)
	}
	code, sent := r.ask(http.MethodPost, "/api/settings/sinks/our-chat/test", "{}")
	if code != http.StatusOK || sent["outcome"] != "sent" || there.said("/one/s3cret", `"event":"test"`) != 1 {
		t.Errorf("the test message: %d %v, %v", code, sent, there.got)
	}
	if code, _ := r.ask(http.MethodPost, "/api/settings/sinks/nobody/test", "{}"); code != http.StatusNotFound {
		t.Errorf("a test of no sink: %d", code)
	}
	r.patch(http.StatusOK, `{"sinks":{"our-chat":{"type":"generic","on":["failure","finding:high"],"repos":["o/*"]}}}`)
	if again := r.kept(); !slices.Equal(again, kept) || !strings.Contains(r.text(), `repos: ["o/*"]`) {
		t.Errorf("a change without an address: kept %v, the file:\n%s", again, r.text())
	}
	r.patch(http.StatusOK, sink(`,"url":{"value":"`+there.URL+`/two/s3cret"}`))
	if again := r.kept(); len(again) != 1 || again[0] == kept[0] {
		t.Errorf("a new address: kept %v", again)
	}
	page := r.get("/api/alerting")
	shown, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	if at := page["sinks"].([]any)[0].(map[string]any); at["target"] != "127.0.0.1" || at["url"].(map[string]any)["kept"] != true || strings.Contains(string(shown), "s3cret") || page["edit"].(map[string]any)["paste"] != true {
		t.Errorf("the alerting page has %s", shown)
	}
	r.patch(http.StatusOK, sink(`,"url":{"env":"MITOSHI_TEST_CHAT"}`))
	if again := r.kept(); len(again) != 0 || !strings.Contains(r.text(), "url_env: MITOSHI_TEST_CHAT") {
		t.Errorf("a variable in place of the address: kept %v, the file:\n%s", again, r.text())
	}
	r.finish(2, "failure")
	r.until("the failure goes to the last address", func() bool { return there.said("/by-name/s3cret", `"id":2`) == 1 })
	if n := there.said("/one/", `"id":2`) + there.said("/two/", `"id":2`); n != 0 {
		t.Errorf("an address of before was told %d times", n)
	}
	r.until("both messages are listed, the newest first", func() bool {
		recent := r.get("/api/alerting/recent")
		return slices.Equal(rowsOf(recent["deliveries"], "event"), []string{"failure", "test"}) && recent["since"] != ""
	})
	r.patch(http.StatusOK, `{"sinks":{"our-chat":null}}`)
	if r.text() != "# mine\n" {
		t.Errorf("a removed sink stays in the file:\n%s", r.text())
	}
	if code, _ := r.ask(http.MethodPost, "/api/settings/sinks/our-chat/test", "{}"); code != http.StatusNotFound {
		t.Errorf("a removed sink still sends: %d", code)
	}
	if strings.Contains(r.err.String()+r.out.String(), "s3cret") {
		t.Errorf("the log holds the secret: %s", r.err.String())
	}
}

func TestAWebhookIsSavedWithTheSecretThatSignsIt(t *testing.T) {
	there := newChatRoom(t)
	t.Setenv("MITOSHI_TEST_HOOK", there.URL+"/by-name")
	t.Setenv("MITOSHI_TEST_HOOK_SECRET", "s3cret")
	r := startServe(t, "# mine\n")
	for path, secrets := range map[string]string{
		"/pasted":  `"url":{"value":"` + there.URL + `/pasted"},"secret":{"value":"s3cret"}`,
		"/by-name": `"url":{"env":"MITOSHI_TEST_HOOK"}`,
	} {
		r.patch(http.StatusOK, `{"sinks":{"hook":{"type":"webhook","on":["failure"],`+secrets+`}}}`)
		if code, sent := r.ask(http.MethodPost, "/api/settings/sinks/hook/test", "{}"); code != http.StatusOK || sent["outcome"] != "sent" || there.said(path, `"event":"test"`) != 1 {
			t.Errorf("%s: %d %v", path, code, sent)
		}
		r.patch(http.StatusOK, `{"sinks":{"hook":null}}`)
	}
	if kept := r.kept(); len(kept) != 0 || r.text() != "# mine\n" {
		t.Errorf("a removed webhook left %v and\n%s", kept, r.text())
	}
}

func TestASinkThatCannotBeSavedLeavesNothingBehind(t *testing.T) {
	r := startServe(t, "{ disable: [PAR001] }\n")
	doc := r.patch(http.StatusConflict, `{"sinks":{"chat":{"type":"generic","on":["failure"],"url":{"value":"https://example.com/s3cret"}}},"rules":{"SLOW":{"title":"Slow","severity":"low","when":{"duration_s":">1"}}}}`)
	if detail, _ := doc["detail"].(string); !strings.Contains(detail, "flow mapping") {
		t.Errorf("the reason: %v", doc)
	}
	page := r.get("/api/alerting")
	if len(page["sinks"].([]any)) != 0 || len(page["rules"].([]any)) != 0 || len(r.kept()) != 0 || r.found("SLOW") {
		t.Errorf("left behind: %v, secrets %v", page, r.kept())
	}
	if code, _ := r.ask(http.MethodPost, "/api/settings/sinks/chat/test", "{}"); code != http.StatusNotFound {
		t.Errorf("a sink that was not saved sends: %d", code)
	}
}

func TestATeamKeepsItsSinksInTheDatabaseAndNamesVariables(t *testing.T) {
	there := newChatRoom(t)
	t.Setenv("MITOSHI_SINK_CHAT", there.URL+"/team/s3cret")
	t.Setenv("MITOSHI_TEST_OTHER", there.URL+"/other")
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	file := filepath.Join(t.TempDir(), "actions.yaml")
	if err := os.WriteFile(file, []byte("# nothing yet\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stored, note := settings.WithValidation(settings.NewMemory(time.Now), settingsapi.Validators(os.Getenv)), state.NewLocalNotifier()
	one, two := startReplica(t, f, file, stored, note), startReplica(t, f, file, stored, note)
	f.h = one.h
	alice, carol := f.signIn(t, "alice", []string{"platform"}, "alice"), f.signIn(t, "carol", []string{"contractors"}, "carol")
	send := func(c *http.Cookie, method, path, body string) (int, string) {
		rec := do(one.h, method, path, func(r *http.Request) {
			r.Body = io.NopCloser(strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", ssoPublicURL)
			r.AddCookie(c)
		})
		return rec.Code, rec.Body.String()
	}
	sink := func(url string) string {
		return `{"sinks":{"chat":{"type":"generic","on":["failure"],"url":{` + url + `}}}}`
	}
	for _, url := range []string{`"value":"https://example.com/s3cret"`, `"env":"MITOSHI_TEST_OTHER"`, `"env":"MITOSHI_SINK_NOT_SET"`} {
		if code, body := send(alice, http.MethodPatch, "/api/settings", sink(url)); code != http.StatusUnprocessableEntity || !strings.Contains(body, "sinks.chat.url") {
			t.Errorf("%s: %d %s", url, code, body)
		}
	}
	if code, _ := send(carol, http.MethodPatch, "/api/settings", sink(`"env":"MITOSHI_SINK_CHAT"`)); code != http.StatusNotFound {
		t.Errorf("a contractor adds a sink: %d", code)
	}
	if code, body := send(alice, http.MethodPatch, "/api/settings", sink(`"env":"MITOSHI_SINK_CHAT"`)); code != http.StatusOK {
		t.Fatalf("add: %d %s", code, body)
	}
	if code, body := send(alice, http.MethodPatch, "/api/settings", `{"rules":{"SLOW":{"title":"Slow","severity":"low","when":{"duration_s":">1"}}}}`); code != http.StatusOK {
		t.Fatalf("add a rule: %d %s", code, body)
	}
	eventually(t, "the other replica has both", func() bool {
		cfg := two.act.current()
		return len(cfg.Sinks) == 1 && len(cfg.Rules) == 1
	})
	if _, err := two.act.n.Test(t.Context(), "chat"); err != nil || there.said("/team/s3cret", `"event":"test"`) != 1 {
		t.Errorf("the other replica sends: %v, %v", err, there.got)
	}
	if code, body := send(alice, http.MethodPost, "/api/settings/sinks/chat/test", "{}"); code != http.StatusOK || !strings.Contains(body, `"outcome":"sent"`) {
		t.Errorf("test: %d %s", code, body)
	}
	if code, _ := send(carol, http.MethodPost, "/api/settings/sinks/chat/test", "{}"); code != http.StatusNotFound {
		t.Errorf("a contractor sends a test: %d", code)
	}
	mine, others := f.get("/api/alerting", alice).Body.String(), f.get("/api/alerting", carol).Body.String()
	if !strings.Contains(mine, `"edit":{"paste":false,"variables":["MITOSHI_SINK_CHAT"]}`) || strings.Contains(others, `"edit"`) || strings.Contains(mine+others, "s3cret") {
		t.Errorf("the administrator sees %s\nthe contractor sees %s", mine, others)
	}
	if a, c := f.get("/api/alerting/recent", alice).Body.String(), f.get("/api/alerting/recent", carol).Body.String(); !strings.Contains(a, `"event":"test"`) || !strings.Contains(c, `"deliveries":[]`) {
		t.Errorf("lately, the administrator sees %s\nthe contractor sees %s", a, c)
	}
	var said []string
	for _, e := range f.auditRows(t, rbac.SystemTenant) {
		if strings.HasPrefix(e.Action, "settings.") {
			said = append(said, e.Actor+" "+e.Action+" "+strings.Fields(e.Detail)[0])
		}
	}
	slices.Sort(said)
	if want := []string{"alice/alice settings.sink.test outcome=sent", "alice/alice settings.update rules.SLOW", "alice/alice settings.update sinks.chat"}; !slices.Equal(said, want) {
		t.Errorf("the audit has %q", said)
	}
	three := startReplica(t, f, file, stored, note)
	if d, err := three.act.n.Test(t.Context(), "chat"); err != nil || d.Outcome != "sent" {
		t.Errorf("a replica that started later: %+v, %v", d, err)
	}
	t.Setenv("MITOSHI_SINK_CHAT", "")
	four := startReplica(t, f, file, stored, note)
	f.h = four.h
	if body := f.get("/api/alerting", alice).Body.String(); !strings.Contains(body, `"id":"chat"`) || !strings.Contains(body, `"problem":"environment variable MITOSHI_SINK_CHAT`) {
		t.Errorf("a replica without the variable says %s", body)
	}
	if _, err := four.act.n.Test(t.Context(), "chat"); err == nil {
		t.Error("a sink without its address is in force")
	}
	f.h = one.h
	t.Setenv("MITOSHI_SINK_CHAT", there.URL+"/team/s3cret")
	if err := os.WriteFile(file, []byte("sinks:\n  - { type: generic, name: by-file, url_env: MITOSHI_SINK_CHAT }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the file wins", func() bool {
		s := one.act.current().Sinks
		return len(s) == 1 && s[0].Name == "by-file"
	})
	if code, body := send(alice, http.MethodPatch, "/api/settings", `{"sinks":{"by-file":null}}`); code != http.StatusConflict || !strings.Contains(body, "managed by the file") {
		t.Errorf("a sink of the file is removed: %d %s", code, body)
	}
	if body := f.get("/api/alerting", alice).Body.String(); !strings.Contains(body, `"sinks_reason":"the configuration file has destinations (sinks) of its own`) || strings.Contains(body, "rules_reason") {
		t.Errorf("the page says %s", body)
	}
}
