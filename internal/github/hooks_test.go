package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

type fakeHooks struct {
	mu    sync.Mutex
	hooks []map[string]any
	calls []string
	bodys []map[string]any
}

func (f *fakeHooks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	f.bodys = append(f.bodys, body)
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/hooks"):
		_ = json.NewEncoder(w).Encode(f.hooks)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/hooks"):
		body["id"] = 77
		f.hooks = append(f.hooks, body)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 77})
	case r.Method == http.MethodPatch:
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 5})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pings"):
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}
}

func TestEnsureCreatesTheRepoHookWithSecretAndEvents(t *testing.T) {
	t.Parallel()
	f := &fakeHooks{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	a := HookAdmin{C: NewClient("tok", srv.URL)}
	action, id, err := a.Ensure(context.Background(), "o/r", "https://m.example/api/webhook", []byte("s3cret-value-123456"))
	if err != nil || action != HookCreated || id != 77 {
		t.Fatalf("Ensure = %s %d %v", action, id, err)
	}
	post := f.bodys[len(f.bodys)-1]
	cfg := post["config"].(map[string]any)
	if f.calls[len(f.calls)-1] != "POST /repos/o/r/hooks" || cfg["url"] != "https://m.example/api/webhook" || cfg["secret"] != "s3cret-value-123456" || cfg["content_type"] != "json" {
		t.Fatalf("calls=%v post=%v", f.calls, post)
	}
	if got := len(post["events"].([]any)); got != len(HookEvents) {
		t.Fatalf("events = %d", got)
	}
}

func TestEnsureUpdatesAnExistingHookAndOrgScopeAddsMembership(t *testing.T) {
	t.Parallel()
	f := &fakeHooks{hooks: []map[string]any{{"id": 5, "active": false, "config": map[string]any{"url": "https://m.example/api/webhook/"}}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	a := HookAdmin{C: NewClient("tok", srv.URL)}
	action, id, err := a.Ensure(context.Background(), "acme", "https://m.example/api/webhook", []byte("s3cret-value-123456"))
	if err != nil || action != HookUpdated || id != 5 {
		t.Fatalf("Ensure = %s %d %v", action, id, err)
	}
	if last := f.calls[len(f.calls)-1]; last != "PATCH /orgs/acme/hooks/5" {
		t.Fatalf("last call = %s", last)
	}
	events := f.bodys[len(f.bodys)-1]["events"].([]any)
	if events[len(events)-1] != "membership" {
		t.Fatalf("events = %v", events)
	}
}

func TestEnsureRefusesBadScopeCallbackAndEmptySecret(t *testing.T) {
	t.Parallel()
	f := &fakeHooks{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	a := HookAdmin{C: NewClient("tok", srv.URL)}
	for name, c := range map[string]struct{ scope, cb, secret string }{
		"scope":    {"o/r/../x", "https://m.example/h", "x"},
		"callback": {"o/r", "ftp://m.example/h", "x"},
		"userinfo": {"o/r", "https://u:p@m.example/h", "x"},
		"secret":   {"o/r", "https://m.example/h", ""},
	} {
		if _, _, err := a.Ensure(context.Background(), c.scope, c.cb, []byte(c.secret)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestVerifyReportsMissingEventsInactiveAndLastResponse(t *testing.T) {
	t.Parallel()
	f := &fakeHooks{hooks: []map[string]any{{
		"id": 9, "active": false, "events": []string{"push", "workflow_run"},
		"config":        map[string]any{"url": "https://m.example/h"},
		"last_response": map[string]any{"code": 401, "status": "failed", "message": "Invalid HTTP Response: 401"},
	}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	a := HookAdmin{C: NewClient("tok", srv.URL)}
	rep, err := a.Verify(context.Background(), "o/r", "https://m.example/h")
	if err != nil || !rep.Found || rep.Active || rep.LastStatusCode != 401 || rep.LastStatus != "failed" || len(rep.MissingEvents) != len(HookEvents)-2 {
		t.Fatalf("report = %+v, %v", rep, err)
	}
	none, err := a.Verify(context.Background(), "o/r", "https://other.example/h")
	if err != nil || none.Found || len(none.MissingEvents) != len(HookEvents) {
		t.Fatalf("report = %+v, %v", none, err)
	}
}

func fromRoot(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile("../../" + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTheTableOfRightsIsThatOfTheApp(t *testing.T) {
	t.Parallel()
	var app struct {
		Rights map[string]string `json:"default_permissions"`
		Events []string          `json:"default_events"`
	}
	if err := json.Unmarshal([]byte(fromRoot(t, "deploy/github-app/manifest.json")), &app); err != nil {
		t.Fatal(err)
	}
	asked := slices.Sorted(maps.Keys(app.Rights))
	slices.Sort(app.Events)
	right, event := regexp.MustCompile(`^\| \*\*([^*]+)\*\*`), regexp.MustCompile("`([a-z_]+)`")
	tables := map[string]string{}
	for _, path := range []string{"docs/guide/06-team-server.md", "docs/SECURITY-HOMOLOGATION.md"} {
		_, table, found := strings.Cut(fromRoot(t, path), "| Right | What it is for | Its events | Without it |\n")
		if !found {
			t.Fatalf("%s has no table of the rights of the App", path)
		}
		table, _, _ = strings.Cut(table, "\n\n")
		tables[path] = table
		var rights, events []string
		for row := range strings.Lines(table) {
			name := right.FindStringSubmatch(row)
			if name == nil {
				continue
			}
			rights = append(rights, strings.ReplaceAll(strings.ToLower(name[1]), " ", "_"))
			cells := strings.Split(strings.TrimSpace(row), " | ")
			if len(cells) != 4 || strings.TrimSpace(cells[1]) == "" || strings.TrimSpace(strings.Trim(cells[3], "|")) == "" {
				t.Errorf("%s does not say what %s is for and what stops without it", path, name[1])
				continue
			}
			for _, e := range event.FindAllStringSubmatch(cells[2], -1) {
				events = append(events, e[1])
			}
		}
		slices.Sort(rights)
		slices.Sort(events)
		if !slices.Equal(rights, asked) || !slices.Equal(events, app.Events) {
			t.Errorf("%s explains the rights %v and the events %v, the App asks for %v and %v", path, rights, events, asked, app.Events)
		}
	}
	if tables["docs/guide/06-team-server.md"] != tables["docs/SECURITY-HOMOLOGATION.md"] {
		t.Error("the guide and the checklist of the security review do not say the same about the rights")
	}
}

func TestTheAppAndTheGuidesNameTheEventsOfTheServer(t *testing.T) {
	t.Parallel()
	read := func(path string) string { return fromRoot(t, path) }
	var app struct {
		Events []string `json:"default_events"`
	}
	if err := json.Unmarshal([]byte(read("deploy/github-app/manifest.json")), &app); err != nil || !slices.Equal(app.Events, OrgHookEvents) {
		t.Errorf("deploy/github-app/manifest.json subscribes to %v, the server to %v (%v)", app.Events, OrgHookEvents, err)
	}
	last := len(OrgHookEvents) - 1
	sentence := "`" + strings.Join(OrgHookEvents[:last], "`, `") + "` and `" + OrgHookEvents[last] + "`"
	for _, path := range []string{"docs/CONTRACT.md", "docs/DEPLOY.md", "docs/guide/06-team-server.md", "docs/guide/22-data-sources.md"} {
		if !strings.Contains(read(path), sentence) {
			t.Errorf("%s does not name the events as %s", path, sentence)
		}
	}
	deploy, start := read("docs/DEPLOY.md"), "`"+OrgHookEvents[0]+"`, "
	if all, whole := strings.Count(deploy, start), strings.Count(deploy, sentence); all != whole || whole < 2 {
		t.Errorf("docs/DEPLOY.md lists events in %d places, %d of them in full; want the whole list where the App is described and in the step for a form filled by hand", all, whole)
	}
	forward := "--events=" + strings.Join(pageEvents, ",") + " "
	for _, path := range []string{"docs/DEPLOY.md", "docs/guide/22-data-sources.md"} {
		if !strings.Contains(read(path), forward) {
			t.Errorf("%s does not forward %s", path, forward)
		}
	}
}

func TestVerifySurfacesMissingAdminScope(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"Not Found"}`)
	}))
	defer srv.Close()
	_, err := HookAdmin{C: NewClient("tok", srv.URL)}.Verify(context.Background(), "o/r", "https://m.example/h")
	var api *APIError
	if err == nil || !errors.As(err, &api) || api.Status != http.StatusNotFound {
		t.Fatalf("err = %v", err)
	}
}

func TestPingPostsToTheHookPings(t *testing.T) {
	t.Parallel()
	f := &fakeHooks{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	if err := (HookAdmin{C: NewClient("tok", srv.URL)}).Ping(context.Background(), "o/r", 9); err != nil {
		t.Fatal(err)
	}
	if f.calls[0] != "POST /repos/o/r/hooks/9/pings" {
		t.Fatalf("calls = %v", f.calls)
	}
}
