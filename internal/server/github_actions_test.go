package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

const ghHead = "0123456789abcdef0123456789abcdef01234567"

type ghCall struct {
	method string
	path   string
	body   map[string]any
}

type fakeGitHub struct {
	mu     sync.Mutex
	calls  []ghCall
	status int
	reply  string
	flags  string
	srv    *httptest.Server
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{status: http.StatusOK, reply: `{}`, flags: `{"allow_merge_commit":true,"allow_squash_merge":true,"allow_rebase_merge":false}`}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, f.flags)
			return
		}
		f.calls = append(f.calls, ghCall{r.Method, r.URL.Path, body})
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, f.reply)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) answer(status int, reply string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.reply = status, reply
}

func (f *fakeGitHub) sent() []ghCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]ghCall(nil), f.calls...)
}

func (f *fakeGitHub) client() func(context.Context) (*github.Client, error) {
	c := github.NewClient("tok-secret", f.srv.URL)
	return func(context.Context) (*github.Client, error) { return c, nil }
}

func ghLocal(t *testing.T, write bool) (http.Handler, *fakeGitHub, *fakeStore) {
	t.Helper()
	gh, st := newFakeGitHub(t), &fakeStore{}
	srv := New(Deps{
		Hub: newFakeHub(), Store: st, UI: testUI, HookClient: gh.client(),
		Now: func() time.Time { return time.Unix(1700000000, 0) },
	}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, GitHubWrite: write})
	return srv.Handler(), gh, st
}

func ghTeam(t *testing.T, role string) (http.Handler, *fakeGitHub, *fakeStore, *http.Cookie) {
	t.Helper()
	gh := newFakeGitHub(t)
	f := newAuthFixture(t)
	st := &fakeStore{}
	bs, err := rbac.NewBindingStore([]rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: role}}, "")
	if err != nil {
		t.Fatal(err)
	}
	f.auth.Bindings = bs
	f.auth.RefreshEvery = 5 * time.Minute
	f.auth.Membership = func(context.Context, string) (auth.Membership, error) {
		return auth.Membership{Orgs: []string{"acme"}}, nil
	}
	f.readable["tok-alice|o/web"] = true
	policy := rbac.BindingsPolicy()
	srv := New(Deps{
		Hub: newFakeHub(), Store: st, UI: testUI, HookClient: gh.client(),
		Now: func() time.Time { return time.Unix(1700000000, 0) },
	}, Options{
		Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/web"}, SecureCookies: true, Policy: policy,
		Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy}, GitHubWrite: true,
	})
	h := srv.Handler()
	return h, gh, st, login(t, f, h)
}

type ghRoute struct {
	name   string
	path   string
	body   string
	method string
	url    string
	want   map[string]any
}

func ghRoutes(repo string) []ghRoute {
	return []ghRoute{
		{"rerun", "/api/github/runs/rerun", `{"repo":"` + repo + `","run_id":42}`, "POST", "/repos/" + repo + "/actions/runs/42/rerun", nil},
		{"rerun failed", "/api/github/runs/rerun-failed", `{"repo":"` + repo + `","run_id":42}`, "POST", "/repos/" + repo + "/actions/runs/42/rerun-failed-jobs", nil},
		{"cancel", "/api/github/runs/cancel", `{"repo":"` + repo + `","run_id":42}`, "POST", "/repos/" + repo + "/actions/runs/42/cancel", nil},
		{"dispatch", "/api/github/workflows/dispatch", `{"repo":"` + repo + `","workflow":"ci.yml","ref":"main","inputs":{"env":"stage"}}`, "POST",
			"/repos/" + repo + "/actions/workflows/ci.yml/dispatches", map[string]any{"ref": "main", "inputs": map[string]any{"env": "stage"}}},
		{"approve", "/api/github/pr/approve", `{"repo":"` + repo + `","number":7,"sha":"` + ghHead + `","body":"lgtm"}`, "POST",
			"/repos/" + repo + "/pulls/7/reviews", map[string]any{"event": "APPROVE", "commit_id": ghHead, "body": "lgtm"}},
		{"merge", "/api/github/pr/merge", `{"repo":"` + repo + `","number":7,"sha":"` + ghHead + `","method":"squash"}`, "PUT",
			"/repos/" + repo + "/pulls/7/merge", map[string]any{"merge_method": "squash", "sha": ghHead}},
	}
}

func TestGitHubActionsSendTheExpectedRequests(t *testing.T) {
	t.Parallel()
	for _, rt := range ghRoutes("o/r") {
		t.Run(rt.name, func(t *testing.T) {
			t.Parallel()
			h, gh, st := ghLocal(t, true)
			code, body := doBody(h, http.MethodPost, rt.path, rt.body, nil)
			if code != http.StatusOK {
				t.Fatalf("%d %s", code, body)
			}
			got := gh.sent()
			if len(got) != 1 || got[0].method != rt.method || got[0].path != rt.url {
				t.Fatalf("sent = %+v", got)
			}
			if rt.want != nil {
				want, _ := json.Marshal(rt.want)
				have, _ := json.Marshal(got[0].body)
				if string(want) != string(have) {
					t.Fatalf("body = %s, want %s", have, want)
				}
			}
			var res struct {
				OK bool `json:"ok"`
			}
			if json.Unmarshal([]byte(body), &res) != nil || !res.OK {
				t.Fatalf("result = %s", body)
			}
			if acts := st.auditActions(); len(acts) != 2 || !strings.HasPrefix(acts[1], acts[0]) || !strings.HasSuffix(acts[1], ".done") {
				t.Fatalf("audit = %v", acts)
			}
		})
	}
}

func TestGitHubActionsAreOffUnlessSwitchedOn(t *testing.T) {
	t.Parallel()
	h, gh, st := ghLocal(t, false)
	for _, rt := range ghRoutes("o/r") {
		code, body := doBody(h, http.MethodPost, rt.path, rt.body, nil)
		if code != http.StatusNotFound || !strings.Contains(body, "actions_off") {
			t.Errorf("%s: %d %s", rt.name, code, body)
		}
	}
	if len(gh.sent()) != 0 {
		t.Fatalf("GitHub was called: %+v", gh.sent())
	}
	caps := do(h, http.MethodGet, "/api/github/actions?repo=o/r", nil)
	if !strings.Contains(caps.Body.String(), `"enabled":false`) || !strings.Contains(caps.Body.String(), `"allowed":false`) {
		t.Fatalf("capabilities = %s", caps.Body)
	}
	cfg := do(h, http.MethodGet, "/api/config", nil).Body.String()
	if !strings.Contains(cfg, `"github_actions":{"enabled":false,"allowed":false`) {
		t.Fatalf("config = %s", cfg)
	}
	if len(st.auditActions()) == 0 {
		t.Fatalf("disabled attempts were not audited")
	}
}

func TestGitHubActionsNeedAnAuthenticatedRepositoryInScope(t *testing.T) {
	t.Parallel()
	h, gh, _ := ghLocal(t, true)
	for name, body := range map[string]string{
		"foreign repo": `{"repo":"x/y","run_id":1}`,
		"bad repo":     `{"repo":"../etc","run_id":1}`,
		"no run":       `{"repo":"o/r","run_id":0}`,
		"unknown key":  `{"repo":"o/r","run_id":1,"admin":true}`,
		"not json":     `nope`,
	} {
		if code, _ := doBody(h, http.MethodPost, "/api/github/runs/rerun", body, nil); code < 400 || code >= 500 {
			t.Errorf("%s: %d", name, code)
		}
	}
	rec := postJSON(h, "/api/github/runs/rerun", `{"repo":"o/r","run_id":1}`, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("content type: %d", rec.Code)
	}
	if len(gh.sent()) != 0 {
		t.Fatalf("GitHub was called: %+v", gh.sent())
	}
}

func TestGitHubActionsMapGitHubErrors(t *testing.T) {
	t.Parallel()
	routes := map[string]ghRoute{}
	for _, rt := range ghRoutes("o/r") {
		routes[rt.name] = rt
	}
	for _, tc := range []struct {
		route  string
		status int
		code   int
		kind   string
	}{
		{"merge", http.StatusMethodNotAllowed, http.StatusConflict, "merge_blocked"},
		{"merge", http.StatusConflict, http.StatusConflict, "head_changed"},
		{"merge", http.StatusUnprocessableEntity, http.StatusUnprocessableEntity, "merge_rejected"},
		{"merge", http.StatusForbidden, http.StatusForbidden, "github_forbidden"},
		{"merge", http.StatusNotFound, http.StatusNotFound, "github_not_found"},
		{"rerun", http.StatusConflict, http.StatusConflict, "run_state"},
		{"rerun", http.StatusForbidden, http.StatusForbidden, "github_forbidden"},
		{"cancel", http.StatusConflict, http.StatusConflict, "run_state"},
		{"dispatch", http.StatusUnprocessableEntity, http.StatusUnprocessableEntity, "dispatch_rejected"},
		{"approve", http.StatusUnprocessableEntity, http.StatusUnprocessableEntity, "review_rejected"},
		{"approve", http.StatusInternalServerError, http.StatusBadGateway, "github_error"},
	} {
		t.Run(tc.route+"/"+tc.kind, func(t *testing.T) {
			t.Parallel()
			h, gh, st := ghLocal(t, true)
			gh.answer(tc.status, `{"message":"upstream said no"}`)
			rt := routes[tc.route]
			code, body := doBody(h, http.MethodPost, rt.path, rt.body, nil)
			if code != tc.code || !strings.Contains(body, `"`+tc.kind+`"`) {
				t.Fatalf("%d %s", code, body)
			}
			acts := st.auditActions()
			if len(acts) != 2 || !strings.HasSuffix(acts[1], ".failed") {
				t.Fatalf("audit = %v", acts)
			}
			for _, e := range st.audits {
				if strings.Contains(e.Detail, "tok-secret") || strings.Contains(e.Target, "tok-secret") {
					t.Fatalf("token leaked into the audit: %+v", e)
				}
			}
		})
	}
}

func TestGitHubMergeRefusesAMethodTheRepositoryDoesNotAllow(t *testing.T) {
	t.Parallel()
	h, gh, _ := ghLocal(t, true)
	code, body := doBody(h, http.MethodPost, "/api/github/pr/merge", `{"repo":"o/r","number":7,"sha":"`+ghHead+`","method":"rebase"}`, nil)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "method_not_allowed") || len(gh.sent()) != 0 {
		t.Fatalf("%d %s sent=%+v", code, body, gh.sent())
	}
	for name, body := range map[string]string{
		"no sha":      `{"repo":"o/r","number":7,"method":"merge"}`,
		"short sha":   `{"repo":"o/r","number":7,"sha":"abc","method":"merge"}`,
		"odd method":  `{"repo":"o/r","number":7,"sha":"` + ghHead + `","method":"force"}`,
		"zero number": `{"repo":"o/r","number":0,"sha":"` + ghHead + `","method":"merge"}`,
	} {
		if code, _ := doBody(h, http.MethodPost, "/api/github/pr/merge", body, nil); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}
	if len(gh.sent()) != 0 {
		t.Fatalf("an invalid merge reached GitHub: %+v", gh.sent())
	}
}

func TestGitHubActionsFollowTheRole(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		role  string
		allow bool
	}{{"admin", true}, {"maintainer", true}, {"viewer", false}, {"auditor", false}} {
		t.Run(tc.role, func(t *testing.T) {
			t.Parallel()
			h, gh, st, c := ghTeam(t, tc.role)
			for _, rt := range ghRoutes("o/web") {
				code, body := doBody(h, http.MethodPost, rt.path, rt.body, govWrite(c, govOrigin))
				if tc.allow && code != http.StatusOK || !tc.allow && code != http.StatusNotFound {
					t.Errorf("%s %s: %d %s", tc.role, rt.name, code, body)
				}
			}
			want := 0
			if tc.allow {
				want = len(ghRoutes("o/web"))
			}
			if got := len(gh.sent()); got != want {
				t.Fatalf("GitHub calls = %d, want %d", got, want)
			}
			if !tc.allow {
				if len(govEntries(st, "github.rerun.denied")) == 0 {
					t.Fatalf("denial not audited: %v", st.auditActions())
				}
				return
			}
			for _, e := range st.audits {
				if strings.HasPrefix(e.Action, "github.") && !strings.Contains(e.Actor, "alice") {
					t.Errorf("audit actor = %q", e.Actor)
				}
			}
		})
	}
}

func TestGitHubActionsCapabilitiesPerRole(t *testing.T) {
	t.Parallel()
	for role, allowed := range map[string]bool{"maintainer": true, "viewer": false} {
		h, _, _, c := ghTeam(t, role)
		rec := do(h, http.MethodGet, "/api/github/actions?repo=o/web&methods=1", func(r *http.Request) { r.AddCookie(c) })
		var got struct {
			Enabled      bool     `json:"enabled"`
			Allowed      bool     `json:"allowed"`
			Reason       string   `json:"reason"`
			MergeMethods []string `json:"merge_methods"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", role, rec.Code, rec.Body)
		}
		if !got.Enabled || got.Allowed != allowed || (!allowed && got.Reason == "") || (allowed && strings.Join(got.MergeMethods, ",") != "merge,squash") {
			t.Errorf("%s: %+v", role, got)
		}
		cfg := do(h, http.MethodGet, "/api/config", func(r *http.Request) { r.AddCookie(c) }).Body.String()
		if allowed != strings.Contains(cfg, `"github_actions":{"enabled":true,"allowed":true}`) {
			t.Errorf("%s config = %s", role, cfg)
		}
	}
	h, _, _, _ := ghTeam(t, "admin")
	if rec := do(h, http.MethodGet, "/api/github/actions?repo=o/web", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous capabilities: %d", rec.Code)
	}
}

func TestGitHubActionsEnforceSameOriginAndAuthentication(t *testing.T) {
	t.Parallel()
	h, gh, st, c := ghTeam(t, "admin")
	for _, rt := range ghRoutes("o/web") {
		for name, origin := range map[string]string{"no origin": "", "foreign origin": "https://evil.example", "null origin": "null"} {
			if code, _ := doBody(h, http.MethodPost, rt.path, rt.body, govWrite(c, origin)); code != http.StatusForbidden {
				t.Errorf("%s with %s: %d, want 403", rt.name, name, code)
			}
		}
		if code, _ := doBody(h, http.MethodPost, rt.path, rt.body, govWrite(nil, govOrigin)); code != http.StatusUnauthorized && code != http.StatusNotFound {
			t.Errorf("%s anonymous: %d", rt.name, code)
		}
	}
	if len(gh.sent()) != 0 {
		t.Fatalf("GitHub was called: %+v", gh.sent())
	}
	if len(govEntries(st, "csrf.denied")) == 0 {
		t.Fatalf("csrf denials were not audited: %v", st.auditActions())
	}
}

func TestGitHubActionsFailClosedWhenTheAuditCannotBeWritten(t *testing.T) {
	t.Parallel()
	h, gh, st := ghLocal(t, true)
	st.auditErr = context.DeadlineExceeded
	code, body := doBody(h, http.MethodPost, "/api/github/runs/rerun", `{"repo":"o/r","run_id":1}`, nil)
	if code != http.StatusInternalServerError || len(gh.sent()) != 0 {
		t.Fatalf("%d %s sent=%+v", code, body, gh.sent())
	}
}

func TestGitHubActionsAreNotReachableWithAPIToken(t *testing.T) {
	t.Parallel()
	for _, scope := range []string{model.ScopeRead, model.ScopeAdmin} {
		id := auth.TokenIdentity{Scopes: []string{scope}}
		if id.AllowsAction(rbac.ActionActGitHub) {
			t.Errorf("%s token reached act_github", scope)
		}
	}
}
