package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/config"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/mcp"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/mcpapi"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
)

const settingsSeed = "# keep me\nsinks:\n  - type: slack\n    url_env: MITOSHI_TEST_UNSET_HOOK\n    name: ops\n"

type liveFake struct {
	mu          sync.Mutex
	repos       []string
	followed    []string
	unfollowed  []string
	fast, slow  time.Duration
	reconfigure []*config.Config
	published   []string
}

func (l *liveFake) hooks(path string) *settingsapi.Hooks {
	return &settingsapi.Hooks{
		Path: path,
		Env:  func(string) string { return "" },
		Follow: func(r string) bool {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.followed = append(l.followed, r)
			l.repos = append(l.repos, r)
			return true
		},
		Unfollow: func(r string) bool {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.unfollowed = append(l.unfollowed, r)
			out := l.repos[:0]
			for _, x := range l.repos {
				if x != r {
					out = append(out, x)
				}
			}
			l.repos = out
			return true
		},
		Followed: func() []string {
			l.mu.Lock()
			defer l.mu.Unlock()
			return append([]string(nil), l.repos...)
		},
		CheckRepo: func(_ context.Context, repo string) error {
			if strings.HasSuffix(repo, "/missing") {
				return errors.New("not found")
			}
			return nil
		},
		Intervals: func() (time.Duration, time.Duration) {
			l.mu.Lock()
			defer l.mu.Unlock()
			return l.fast, l.slow
		},
		SetIntervals: func(f, s time.Duration) {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.fast, l.slow = f, s
		},
		Reconfigure: func(c *config.Config) error {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.reconfigure = append(l.reconfigure, c)
			return nil
		},
		TokenSource: "GH_TOKEN",
		Probe: func(context.Context) (settingsapi.TokenProbe, error) {
			return settingsapi.TokenProbe{Scopes: []string{"repo"}, ScopesKnown: true, Limit: 5000, Remaining: 4321, Reset: time.Unix(1700003600, 0)}, nil
		},
		StoreDSN: "file:/var/lib/mitoshi",
		PublishToken: func(t string) (string, error) {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.published = append(l.published, t)
			return "/run/mitoshi/ingest-token", nil
		},
		IngestTokenPath: "/run/mitoshi/ingest-token",
	}
}

func newSettingsServer(t *testing.T, hooks *settingsapi.Hooks, opt Options) (*Server, *fakeStore) {
	t.Helper()
	st := &fakeStore{}
	if opt.Repos == nil {
		opt.Repos = []string{"o/r"}
	}
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Store: st, Settings: hooks, Now: func() time.Time { return time.Unix(1700000000, 0) }}, opt)
	return s, st
}

func send(h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return m
}

func seedFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	if err := os.WriteFile(path, []byte(settingsSeed), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSettingsGetDescribesTheRunningServer(t *testing.T) {
	t.Parallel()
	fk := &liveFake{repos: []string{"o/r"}, fast: 3 * time.Second, slow: 15 * time.Second}
	s, _ := newSettingsServer(t, fk.hooks(seedFile(t)), Options{Mode: core.ModeLocal})
	rec := send(s.Handler(), http.MethodGet, "/api/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	doc := decode(t, rec)
	general := doc["general"].(map[string]any)
	polling := general["polling"].(map[string]any)
	if polling["fast_s"] != float64(3) || polling["slow_s"] != float64(15) || general["can_follow"] != true {
		t.Fatalf("general = %v", general)
	}
	if doc["writable"] != true || doc["mode"] != "local" {
		t.Fatalf("doc = %v", doc)
	}
	var par001 map[string]any
	for _, d := range doc["detectors"].([]any) {
		if d.(map[string]any)["id"] == "PAR001" {
			par001 = d.(map[string]any)
		}
	}
	if par001 == nil || par001["enabled"] != true || len(par001["thresholds"].([]any)) < 2 {
		t.Fatalf("PAR001 = %v", par001)
	}
	gh := doc["tokens"].(map[string]any)["github"].(map[string]any)
	if gh["source"] != "GH_TOKEN" || gh["rate_remaining"] != float64(4321) || gh["scopes_known"] != true {
		t.Fatalf("github token = %v", gh)
	}
	if strings.Contains(rec.Body.String(), "ghp_") {
		t.Fatal("a token value leaked")
	}
	if store := doc["data"].(map[string]any)["store"].(map[string]any); store["kind"] != "file" || store["path"] != "/var/lib/mitoshi" {
		t.Fatalf("store = %v", store)
	}
}

func TestSettingsShowNoNumberWithoutALimitOfGitHub(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		probe settingsapi.TokenProbe
		want  any
	}{
		"a GitHub that counts no requests":    {settingsapi.TokenProbe{NoLimit: true}, true},
		"GitHub said nothing about its limit": {settingsapi.TokenProbe{}, nil},
	} {
		hooks := (&liveFake{}).hooks(seedFile(t))
		hooks.Probe = func(context.Context) (settingsapi.TokenProbe, error) { return c.probe, nil }
		s, _ := newSettingsServer(t, hooks, Options{Mode: core.ModeLocal})
		gh := decode(t, send(s.Handler(), http.MethodGet, "/api/settings", ""))["tokens"].(map[string]any)["github"].(map[string]any)
		if gh["no_limit"] != c.want || gh["rate_remaining"] != nil || gh["rate_limit"] != nil || gh["error"] != nil {
			t.Errorf("%s: %v", name, gh)
		}
	}
}

func TestSettingsSayWhichReadsWorkedForATokenWhoseScopesGitHubDoesNotTell(t *testing.T) {
	t.Parallel()
	hooks := (&liveFake{}).hooks(seedFile(t))
	hooks.Tried = func() []github.ReadTried {
		return []github.ReadTried{{Right: "actions", Worked: true}, {Right: "checks"}}
	}
	of := func() map[string]any {
		s, _ := newSettingsServer(t, hooks, Options{Mode: core.ModeLocal})
		return decode(t, send(s.Handler(), http.MethodGet, "/api/settings", ""))["tokens"].(map[string]any)["github"].(map[string]any)
	}
	if gh := of(); gh["reads"] != nil {
		t.Errorf("the scopes are told, and still: reads = %v", gh["reads"])
	}
	hooks.Probe = func(context.Context) (settingsapi.TokenProbe, error) { return settingsapi.TokenProbe{Limit: 5000}, nil }
	want := []any{map[string]any{"right": "actions", "worked": true}, map[string]any{"right": "checks", "worked": false}}
	if gh := of(); gh["scopes_known"] != false || !reflect.DeepEqual(gh["reads"], want) {
		t.Errorf("reads = %v, want %v", gh["reads"], want)
	}
}

func TestSettingsPatchPersistsAndAppliesLive(t *testing.T) {
	t.Parallel()
	path := seedFile(t)
	fk := &liveFake{repos: []string{"o/r"}, fast: 3 * time.Second, slow: 15 * time.Second}
	s, st := newSettingsServer(t, fk.hooks(path), Options{Mode: core.ModeLocal})
	body := `{"general":{"repos":{"add":["o/new"],"remove":["o/r"]},"polling":{"fast_s":2,"slow_s":20},"history_runs":12},` +
		`"detectors":{"PAR001":{"enabled":false,"thresholds":{"ratio":2}}}}`
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	file, _ := os.ReadFile(path)
	for _, want := range []string{"# keep me", "name: ops", "  - o/new", "fast_s: 2", "slow_s: 20", "  - PAR001", "ratio: 2", "history_runs: 12"} {
		if !strings.Contains(string(file), want) {
			t.Errorf("file lacks %q:\n%s", want, file)
		}
	}
	if strings.Contains(string(file), "o/r\n") {
		t.Errorf("removed repository kept:\n%s", file)
	}
	if len(fk.followed) != 1 || fk.followed[0] != "o/new" || len(fk.unfollowed) != 1 || fk.unfollowed[0] != "o/r" {
		t.Fatalf("follow=%v unfollow=%v", fk.followed, fk.unfollowed)
	}
	if fk.fast != 2*time.Second || fk.slow != 20*time.Second {
		t.Fatalf("intervals = %v %v", fk.fast, fk.slow)
	}
	if len(fk.reconfigure) != 1 || fk.reconfigure[0].Disable[0] != "PAR001" || fk.reconfigure[0].Thresholds["PAR001"]["ratio"] != 2 {
		t.Fatalf("reconfigure = %+v", fk.reconfigure)
	}
	if !s.repos.Allows("o/new") || s.repos.Allows("o/r") {
		t.Fatal("allowlist not synced")
	}
	var found bool
	for _, a := range st.auditActions() {
		found = found || a == "settings.update"
	}
	if !found {
		t.Fatalf("audit = %v", st.auditActions())
	}
	doc := decode(t, rec)
	for _, d := range doc["detectors"].([]any) {
		if m := d.(map[string]any); m["id"] == "PAR001" && m["enabled"] != false {
			t.Fatalf("PAR001 still enabled: %v", m)
		}
	}
}

func TestSettingsPatchValidationNamesEveryField(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mitoshi.yaml")
	fk := &liveFake{repos: []string{"o/r"}, fast: 3 * time.Second, slow: 15 * time.Second}
	s, _ := newSettingsServer(t, fk.hooks(path), Options{Mode: core.ModeLocal})
	body := `{"general":{"repos":{"add":["nope","o/missing","o/r"],"remove":["x/y"]},"polling":{"fast_s":0}},` +
		`"detectors":{"ZZZ":{"enabled":false},"PAR001":{"thresholds":{"ratio":0.5,"bogus":1}}}}`
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", body)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status %d type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var p httpx.ValidationProblem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range p.Errors {
		got[e.Field] = true
	}
	for _, want := range []string{
		"general.repos.add[0]", "general.repos.add[1]", "general.repos.add[2]", "general.repos.remove[0]",
		"general.polling.fast_s", "detectors.ZZZ", "detectors.PAR001.thresholds.ratio", "detectors.PAR001.thresholds.bogus",
	} {
		if !got[want] {
			t.Errorf("no error for %s in %+v", want, p.Errors)
		}
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a rejected patch created the file")
	}
	if len(fk.followed)+len(fk.unfollowed)+len(fk.reconfigure) != 0 {
		t.Fatal("a rejected patch changed the running server")
	}
}

func TestSettingsFollowsWhatAPersonPasted(t *testing.T) {
	t.Parallel()
	fk := &liveFake{repos: []string{"o/r"}}
	hooks := fk.hooks(filepath.Join(t.TempDir(), "mitoshi.yaml"))
	hooks.Found = func() []string { return []string{"acme/web"} }
	s, _ := newSettingsServer(t, hooks, Options{Mode: core.ModeLocal})
	body := `{"general":{"repos":{"add":["https://github.com/o/new/actions/runs/12?pr=3#summary"," git@github.com:o/ssh.git "]}}}`
	if rec := send(s.Handler(), http.MethodPatch, "/api/settings", body); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	general, _ := decode(t, send(s.Handler(), http.MethodGet, "/api/settings", ""))["general"].(map[string]any)
	if got := fmt.Sprint(general["repos"], general["found"]); got != "[o/r o/new o/ssh] [acme/web]" {
		t.Errorf("Settings lists %s", got)
	}
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", `{"general":{"repos":{"add":["https://github.com/acme"]}}}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "write owner/name, or the address of the repository") {
		t.Errorf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSettingsPatchManagedByFileIs409(t *testing.T) {
	t.Parallel()
	hooks := (&liveFake{}).hooks(seedFile(t))
	hooks.ManagedReason = "the server config file owns these settings"
	s, _ := newSettingsServer(t, hooks, Options{Mode: core.ModeServer})
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", `{"detectors":{"PAR001":{"enabled":false}}}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "managed by the file") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	got := decode(t, send(s.Handler(), http.MethodGet, "/api/settings", ""))
	if got["writable"] != false || got["read_only_reason"] == "" {
		t.Fatalf("view = %v", got)
	}
}

func TestSettingsPatchReadOnlyFileIs409(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores file modes")
	}
	path := seedFile(t)
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	s, _ := newSettingsServer(t, (&liveFake{}).hooks(path), Options{Mode: core.ModeLocal})
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", `{"detectors":{"PAR001":{"enabled":false}}}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "read only") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSettingsPatchRejectsBadRequests(t *testing.T) {
	t.Parallel()
	s, _ := newSettingsServer(t, (&liveFake{}).hooks(seedFile(t)), Options{Mode: core.ModeLocal})
	h := s.Handler()
	req := httptest.NewRequest(http.MethodPatch, "/api/settings", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("content type: %d", rec.Code)
	}
	if got := send(h, http.MethodPatch, "/api/settings", `{"surprise":true}`).Code; got != http.StatusBadRequest {
		t.Fatalf("unknown field: %d", got)
	}
	if got := send(h, http.MethodPatch, "/api/settings", `{"general":`).Code; got != http.StatusBadRequest {
		t.Fatalf("broken json: %d", got)
	}
}

func TestSettingsNothingToChangeWritesNothing(t *testing.T) {
	t.Parallel()
	path := seedFile(t)
	s, st := newSettingsServer(t, (&liveFake{}).hooks(path), Options{Mode: core.ModeLocal})
	if rec := send(s.Handler(), http.MethodPatch, "/api/settings", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if b, _ := os.ReadFile(path); string(b) != settingsSeed {
		t.Fatalf("file changed:\n%s", b)
	}
	if len(st.auditActions()) != 0 {
		t.Fatalf("audit = %v", st.auditActions())
	}
}

func TestRotateIngestTokenInvalidatesTheOldOne(t *testing.T) {
	t.Parallel()
	fk := &liveFake{}
	s, st := newSettingsServer(t, fk.hooks(seedFile(t)), Options{Mode: core.ModeLocal, IngestToken: "old-token", LocalRuns: true})
	h := s.Handler()
	probe := func(tok string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(""))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if probe("old-token") != http.StatusBadRequest {
		t.Fatal("old token should pass authentication before rotation")
	}
	if rec := send(h, http.MethodPost, "/api/settings/ingest-token/rotate", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("rotate: %d %s", rec.Code, rec.Body.String())
	}
	if len(fk.published) != 1 || fk.published[0] == "old-token" || len(fk.published[0]) < 20 {
		t.Fatalf("published = %v", fk.published)
	}
	if probe("old-token") != http.StatusUnauthorized || probe(fk.published[0]) != http.StatusBadRequest {
		t.Fatal("rotation did not switch the accepted token")
	}
	found := false
	for _, a := range st.auditActions() {
		found = found || a == "settings.ingest_token.rotate"
	}
	if !found {
		t.Fatalf("audit = %v", st.auditActions())
	}
}

func TestClearCacheEmptiesServerCaches(t *testing.T) {
	t.Parallel()
	s, _ := newSettingsServer(t, (&liveFake{}).hooks(seedFile(t)), Options{Mode: core.ModeLocal})
	s.cache.Run.Put("k", model.Run{})
	if s.cache.Run.Size() != 1 {
		t.Fatal("cache not seeded")
	}
	if rec := send(s.Handler(), http.MethodPost, "/api/settings/cache/clear", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if s.cache.Run.Size() != 0 {
		t.Fatal("cache not cleared")
	}
}

func TestMCPReportsAppearInIntegrations(t *testing.T) {
	t.Parallel()
	sinks, err := config.Parse("c.yaml", []byte("sinks:\n  - type: slack\n    url_env: MITOSHI_TEST_UNSET_HOOK\n    name: ops\n"), func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	s, _ := newSettingsServer(t, (&liveFake{}).hooks(seedFile(t)), Options{Mode: core.ModeLocal, IngestToken: "tok", Actions: sinks})
	h := s.Handler()
	report := func(tok, body string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/mcp/report", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := report("wrong", `{"id":"a"}`); got != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", got)
	}
	if got := report("tok", `{"id":"abc","client_name":"claude-code\u0007","client_version":"2.1","connected_at":"2026-12-18T10:00:00Z","calls":3,"last_tool":"list_runs"}`); got != http.StatusAccepted {
		t.Fatalf("report: %d", got)
	}
	if got := report("tok", `{"client_name":"no id"}`); got != http.StatusBadRequest {
		t.Fatalf("missing id: %d", got)
	}
	doc := decode(t, send(h, http.MethodGet, "/api/integrations", ""))
	clients := doc["mcp"].(map[string]any)["clients"].([]any)
	if len(clients) != 1 {
		t.Fatalf("clients = %v", clients)
	}
	c := clients[0].(map[string]any)
	if c["name"] != "claude-code" || c["calls"] != float64(3) || c["last_tool"] != "list_runs" || c["active"] != true {
		t.Fatalf("client = %v", c)
	}
	if tools := doc["mcp"].(map[string]any)["tools"].([]any); len(tools) < 6 {
		t.Fatalf("tools = %v", tools)
	}
	snips, _ := json.Marshal(doc["snippets"])
	if !strings.Contains(string(snips), "claude mcp add mitoshi -- mitoshi mcp") {
		t.Fatalf("snippets = %s", snips)
	}
	sinkDocs := doc["sinks"].([]any)
	if len(sinkDocs) != 1 || sinkDocs[0].(map[string]any)["url_configured"] != false || sinkDocs[0].(map[string]any)["id"] != "ops" {
		t.Fatalf("sinks = %v", sinkDocs)
	}
}

func TestMCPRegistryBoundsAndExpires(t *testing.T) {
	t.Parallel()
	now := time.Unix(1700000000, 0)
	g := mcpapi.NewRegistry(func() time.Time { return now })
	for i := 0; i < mcpapi.MaxClients; i++ {
		if !g.Put(sessionNamed(string(rune('a'+i%26)) + strings.Repeat("x", i/26))) {
			t.Fatalf("rejected session %d", i)
		}
	}
	if g.Put(sessionNamed("overflow")) {
		t.Fatal("registry grew past its cap")
	}
	now = now.Add(mcpapi.ForgetAfter + time.Minute)
	if !g.Put(sessionNamed("fresh")) || len(g.List()) != 1 {
		t.Fatalf("stale sessions kept: %d", len(g.List()))
	}
	now = now.Add(mcpapi.ActiveWindow + time.Second)
	if g.List()[0].Active {
		t.Fatal("a silent session stays active")
	}
}

func TestSettingsTeamModeIsAdminOnly(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	for _, target := range []string{"/api/settings", "/api/integrations"} {
		if got := f.get(target, nil).Code; got != http.StatusUnauthorized {
			t.Fatalf("%s anonymous: %d", target, got)
		}
		if got := f.get(target, carol).Code; got != http.StatusNotFound {
			t.Fatalf("%s contractor: %d", target, got)
		}
		if got := f.get(target, alice).Code; got != http.StatusOK {
			t.Fatalf("%s admin: %d", target, got)
		}
	}
}

func sessionNamed(id string) mcp.Session {
	return mcp.Session{ID: id, ClientName: "c", ConnectedAt: time.Unix(1700000000, 0)}
}

func TestSettingsPatchFailsClosedWhenTheAuditWriteFails(t *testing.T) {
	t.Parallel()
	fk := &liveFake{repos: []string{"o/r"}, fast: 3 * time.Second, slow: 15 * time.Second}
	s, st := newSettingsServer(t, fk.hooks(seedFile(t)), Options{Mode: core.ModeLocal})
	st.auditErr = errors.New("audit store down")
	rec := send(s.Handler(), http.MethodPatch, "/api/settings", `{"general":{"history_runs":12}}`)
	if rec.Code < 500 {
		t.Fatalf("status %d, want 5xx: %s", rec.Code, rec.Body.String())
	}
	if s.metrics.AuditFailed.Load() != 1 {
		t.Fatalf("auditFailed = %d", s.metrics.AuditFailed.Load())
	}
}
