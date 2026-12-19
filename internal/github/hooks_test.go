package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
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
