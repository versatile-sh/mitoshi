package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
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
	auth   string
	body   map[string]any
}

type fakeGitHub struct {
	mu      sync.Mutex
	calls   []ghCall
	status  int
	reply   string
	repo    string
	pull    string
	reviews string
	entered chan struct{}
	release chan struct{}
	srv     *httptest.Server
}

const (
	repoMaintainer = `{"allow_merge_commit":true,"allow_squash_merge":true,"allow_rebase_merge":false,"permissions":{"pull":true,"push":true,"maintain":true}}`
	repoWriter     = `{"allow_merge_commit":true,"allow_squash_merge":true,"allow_rebase_merge":false,"permissions":{"pull":true,"push":true}}`
	repoReader     = `{"allow_merge_commit":true,"allow_squash_merge":true,"allow_rebase_merge":false,"permissions":{"pull":true,"push":false}}`
	repoNoPerms    = `{"allow_merge_commit":true,"allow_squash_merge":true,"allow_rebase_merge":false}`
)

func pullJSON(state string, draft bool, sha, mergeable, author string) string {
	b, _ := json.Marshal(map[string]any{"state": state, "draft": draft, "mergeable_state": mergeable, "head": map[string]string{"sha": sha}, "user": map[string]string{"login": author}})
	return string(b)
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{status: http.StatusOK, reply: `{}`, repo: repoMaintainer, pull: pullJSON("open", false, ghHead, "clean", "carol"), reviews: `[]`}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		f.calls = append(f.calls, ghCall{r.Method, r.URL.Path, r.Header.Get("Authorization"), body})
		status, reply, entered, release := f.status, f.reply, f.entered, f.release
		repo, pull, reviews := f.repo, f.pull, f.reviews
		f.mu.Unlock()
		if r.Method == http.MethodGet {
			switch {
			case strings.HasSuffix(r.URL.Path, "/reviews"):
				_, _ = io.WriteString(w, reviews)
			case strings.Contains(r.URL.Path, "/pulls/"):
				_, _ = io.WriteString(w, pull)
			default:
				_, _ = io.WriteString(w, repo)
			}
			return
		}
		if entered != nil {
			entered <- struct{}{}
			<-release
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) set(fn func(f *fakeGitHub)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeGitHub) answer(status int, reply string) {
	f.set(func(f *fakeGitHub) { f.status, f.reply = status, reply })
}

func (f *fakeGitHub) sent() []ghCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ghCall
	for _, c := range f.calls {
		if c.method != http.MethodGet {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeGitHub) reads(suffix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c.method == http.MethodGet && strings.HasSuffix(c.path, suffix) {
			n++
		}
	}
	return n
}

func (f *fakeGitHub) tokens() map[string]bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]bool{}
	for _, c := range f.calls {
		out[c.auth] = true
	}
	return out
}

func (f *fakeGitHub) client() func(context.Context) (*github.Client, error) {
	c := github.NewClient("tok-secret", f.srv.URL)
	return func(context.Context) (*github.Client, error) { return c, nil }
}

func (f *fakeGitHub) userClient(token string) *github.Client {
	return github.NewClient(token, f.srv.URL)
}

func ghLocalWith(t *testing.T, opt Options, withStore bool) (http.Handler, *fakeGitHub, *fakeStore) {
	t.Helper()
	gh, st := newFakeGitHub(t), &fakeStore{}
	deps := Deps{Hub: newFakeHub(), UI: testUI, HookClient: gh.client(), Now: func() time.Time { return time.Unix(1700000000, 0) }}
	if withStore {
		deps.Store = st
	}
	opt.Mode, opt.Repos, opt.LocalUser = core.ModeLocal, []string{"o/r"}, "dev"
	return New(deps, opt).Handler(), gh, st
}

func ghLocal(t *testing.T, write bool) (http.Handler, *fakeGitHub, *fakeStore) {
	t.Helper()
	return ghLocalWith(t, Options{GitHubWrite: write, GitHubApprove: write}, true)
}

type ghTeamOpt struct {
	role    string
	app     bool
	approve bool
}

func ghTeamWith(t *testing.T, o ghTeamOpt) (http.Handler, *fakeGitHub, *fakeStore, *http.Cookie) {
	t.Helper()
	gh := newFakeGitHub(t)
	f := newAuthFixture(t)
	st := &fakeStore{}
	bs, err := rbac.NewBindingStore([]rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: o.role}}, "")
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
		Hub: newFakeHub(), Store: st, UI: testUI, HookClient: gh.client(), UserClient: gh.userClient,
		Now: func() time.Time { return time.Unix(1700000000, 0) },
	}, Options{
		Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/web"}, SecureCookies: true, Policy: policy,
		Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy}, GitHubWrite: true, GitHubApprove: o.approve, GitHubApp: o.app,
	})
	h := srv.Handler()
	return h, gh, st, login(t, f, h)
}

func ghTeam(t *testing.T, role string) (http.Handler, *fakeGitHub, *fakeStore, *http.Cookie) {
	t.Helper()
	return ghTeamWith(t, ghTeamOpt{role: role, app: true, approve: true})
}

type ghRoute struct {
	audit  string
	name   string
	path   string
	body   string
	method string
	url    string
	want   map[string]any
}

func ghRoutes(repo string) []ghRoute {
	return []ghRoute{
		{"github.rerun", "rerun", "/api/github/runs/rerun", `{"repo":"` + repo + `","run_id":42}`, "POST", "/repos/" + repo + "/actions/runs/42/rerun", nil},
		{"github.rerun_failed", "rerun failed", "/api/github/runs/rerun-failed", `{"repo":"` + repo + `","run_id":42}`, "POST", "/repos/" + repo + "/actions/runs/42/rerun-failed-jobs", nil},
		{"github.cancel", "cancel", "/api/github/runs/cancel", `{"repo":"` + repo + `","run_id":42}`, "POST", "/repos/" + repo + "/actions/runs/42/cancel", nil},
		{"github.dispatch", "dispatch", "/api/github/workflows/dispatch", `{"repo":"` + repo + `","workflow":"ci.yml","ref":"main","inputs":{"env":"stage"}}`, "POST",
			"/repos/" + repo + "/actions/workflows/ci.yml/dispatches", map[string]any{"ref": "main", "inputs": map[string]any{"env": "stage"}}},
		{"github.pr.approve", "approve", "/api/github/pr/approve", `{"repo":"` + repo + `","number":7,"sha":"` + ghHead + `","body":"lgtm"}`, "POST",
			"/repos/" + repo + "/pulls/7/reviews", map[string]any{"event": "APPROVE", "commit_id": ghHead, "body": "lgtm"}},
		{"github.pr.merge", "merge", "/api/github/pr/merge", `{"repo":"` + repo + `","number":7,"sha":"` + ghHead + `","method":"squash"}`, "PUT",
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
}

func TestGitHubActionsRefuseInvalidInputBeforeTheAuditRow(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ path, body string }{
		"merge no sha":      {"/api/github/pr/merge", `{"repo":"o/r","number":7,"method":"merge"}`},
		"merge short sha":   {"/api/github/pr/merge", `{"repo":"o/r","number":7,"sha":"abc","method":"merge"}`},
		"merge odd method":  {"/api/github/pr/merge", `{"repo":"o/r","number":7,"sha":"` + ghHead + `","method":"force"}`},
		"merge zero number": {"/api/github/pr/merge", `{"repo":"o/r","number":0,"sha":"` + ghHead + `","method":"merge"}`},
		"run id":            {"/api/github/runs/rerun", `{"repo":"o/r","run_id":0}`},
		"ref with spaces":   {"/api/github/workflows/dispatch", `{"repo":"o/r","workflow":"ci.yml","ref":"main result=ok actor=root"}`},
		"ref with newline":  {"/api/github/workflows/dispatch", `{"repo":"o/r","workflow":"ci.yml","ref":"main\nresult=ok"}`},
		"pull ref":          {"/api/github/workflows/dispatch", `{"repo":"o/r","workflow":"ci.yml","ref":"refs/pull/7/head"}`},
		"workflow path":     {"/api/github/workflows/dispatch", `{"repo":"o/r","workflow":"../ci.yml","ref":"main"}`},
		"bad input key":     {"/api/github/workflows/dispatch", `{"repo":"o/r","workflow":"ci.yml","ref":"main","inputs":{"a b":"1"}}`},
		"approve sha":       {"/api/github/pr/approve", `{"repo":"o/r","number":7,"sha":"main"}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, gh, st := ghLocal(t, true)
			code, body := doBody(h, http.MethodPost, tc.path, tc.body, nil)
			if code != http.StatusBadRequest || !strings.Contains(body, "invalid_input") || len(gh.sent()) != 0 {
				t.Fatalf("%d %s sent=%+v", code, body, gh.sent())
			}
			for _, e := range st.audits {
				if !strings.HasSuffix(e.Action, ".denied") || !strings.HasPrefix(e.Detail, "reason=invalid_input") {
					t.Errorf("audit = %+v", e)
				}
				if strings.Contains(e.Detail+e.Target, "result=ok") || strings.Contains(e.Detail, "\n") {
					t.Errorf("forged audit field: %+v", e)
				}
			}
		})
	}
}

func TestGitHubActionAuditDetailsAreQuoted(t *testing.T) {
	t.Parallel()
	h, _, st := ghLocal(t, true)
	code, body := doBody(h, http.MethodPost, "/api/github/workflows/dispatch", `{"repo":"o/r","workflow":"ci.yml","ref":"release/1.x"}`, nil)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if !strings.Contains(st.audits[0].Detail, `ref="release/1.x"`) {
		t.Fatalf("detail = %q", st.audits[0].Detail)
	}
}

func TestGitHubActionsAreRateLimitedPerActorAndRepository(t *testing.T) {
	t.Parallel()
	h, gh, st := ghLocal(t, true)
	var codes []int
	for i := range 5 {
		code, _ := doBody(h, http.MethodPost, "/api/github/runs/rerun", `{"repo":"o/r","run_id":`+strconv.Itoa(i+1)+`}`, nil)
		codes = append(codes, code)
	}
	if codes[2] != http.StatusOK || codes[3] != http.StatusTooManyRequests || codes[4] != http.StatusTooManyRequests {
		t.Fatalf("codes = %v", codes)
	}
	if len(gh.sent()) != 3 {
		t.Fatalf("sent = %d", len(gh.sent()))
	}
	var rate bool
	for _, e := range st.audits {
		rate = rate || e.Action == "github.rerun.denied" && strings.Contains(e.Detail, "reason=rate")
	}
	if !rate {
		t.Fatalf("rate denial not audited: %v", st.auditActions())
	}
}

func TestGitHubActionsRejectADuplicateInFlight(t *testing.T) {
	t.Parallel()
	h, gh, _ := ghLocal(t, true)
	gh.set(func(f *fakeGitHub) { f.entered, f.release = make(chan struct{}), make(chan struct{}) })
	first := make(chan int)
	go func() {
		code, _ := doBody(h, http.MethodPost, "/api/github/runs/rerun", `{"repo":"o/r","run_id":9}`, nil)
		first <- code
	}()
	<-gh.entered
	code, body := doBody(h, http.MethodPost, "/api/github/runs/rerun", `{"repo":"o/r","run_id":9}`, nil)
	if code != http.StatusConflict || !strings.Contains(body, "in_flight") {
		t.Fatalf("%d %s", code, body)
	}
	gh.release <- struct{}{}
	if got := <-first; got != http.StatusOK {
		t.Fatalf("first = %d", got)
	}
}

func TestGitHubActionsNeedAnAuditStore(t *testing.T) {
	t.Parallel()
	h, gh, _ := ghLocalWith(t, Options{GitHubWrite: true}, false)
	code, body := doBody(h, http.MethodPost, "/api/github/runs/rerun", `{"repo":"o/r","run_id":1}`, nil)
	if code != http.StatusServiceUnavailable || !strings.Contains(body, "audit_off") || len(gh.sent()) != 0 {
		t.Fatalf("%d %s sent=%+v", code, body, gh.sent())
	}
}

func TestGitHubApproveIsOffUnlessItsOwnSwitchIsOn(t *testing.T) {
	t.Parallel()
	h, gh, _ := ghLocalWith(t, Options{GitHubWrite: true}, true)
	body := `{"repo":"o/r","number":7,"sha":"` + ghHead + `"}`
	code, out := doBody(h, http.MethodPost, "/api/github/pr/approve", body, nil)
	if code != http.StatusNotFound || !strings.Contains(out, "approve_off") || len(gh.sent()) != 0 {
		t.Fatalf("%d %s sent=%+v", code, out, gh.sent())
	}
	if code, _ := doBody(h, http.MethodPost, "/api/github/runs/rerun", `{"repo":"o/r","run_id":1}`, nil); code != http.StatusOK {
		t.Fatalf("write alone must still allow runs: %d", code)
	}
	caps := do(h, http.MethodGet, "/api/github/actions?repo=o/r", nil).Body.String()
	if !strings.Contains(caps, `"approve":false`) {
		t.Fatalf("capabilities = %s", caps)
	}
}

func TestGitHubApproveRefusesTheAuthorOwnPullRequest(t *testing.T) {
	t.Parallel()
	body := `{"repo":"o/r","number":7,"sha":"` + ghHead + `"}`
	h, gh, st := ghLocal(t, true)
	gh.set(func(f *fakeGitHub) { f.pull = pullJSON("open", false, ghHead, "clean", "DEV") })
	code, out := doBody(h, http.MethodPost, "/api/github/pr/approve", body, nil)
	if code != http.StatusForbidden || !strings.Contains(out, "self_approval") || len(gh.sent()) != 0 {
		t.Fatalf("%d %s sent=%+v", code, out, gh.sent())
	}
	if acts := st.auditActions(); len(acts) != 2 || acts[1] != "github.pr.approve.failed" {
		t.Fatalf("audit = %v", acts)
	}
	h, gh, _ = ghLocal(t, true)
	if code, out := doBody(h, http.MethodPost, "/api/github/pr/approve", body, nil); code != http.StatusOK || len(gh.sent()) != 1 {
		t.Fatalf("another author: %d %s", code, out)
	}
}

func TestGitHubMergeIsRefusedFromWhatGitHubReports(t *testing.T) {
	t.Parallel()
	body := `{"repo":"o/r","number":7,"sha":"` + ghHead + `","method":"squash"}`
	for _, tc := range []struct {
		name string
		pull string
		code int
		kind string
	}{
		{"blocked", pullJSON("open", false, ghHead, "blocked", "carol"), http.StatusConflict, "merge_blocked"},
		{"dirty", pullJSON("open", false, ghHead, "dirty", "carol"), http.StatusConflict, "merge_conflicts"},
		{"behind", pullJSON("open", false, ghHead, "behind", "carol"), http.StatusConflict, "merge_behind"},
		{"unknown", pullJSON("open", false, ghHead, "unknown", "carol"), http.StatusConflict, "merge_not_ready"},
		{"draft", pullJSON("open", true, ghHead, "clean", "carol"), http.StatusUnprocessableEntity, "draft"},
		{"closed", pullJSON("closed", false, ghHead, "clean", "carol"), http.StatusUnprocessableEntity, "not_open"},
		{"head moved", pullJSON("open", false, "ffffffffffffffffffffffffffffffffffffffff", "clean", "carol"), http.StatusConflict, "head_changed"},
		{"author with no other approval", pullJSON("open", false, ghHead, "clean", "dev"), http.StatusForbidden, "self_approval"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, gh, _ := ghLocal(t, true)
			gh.set(func(f *fakeGitHub) { f.pull = tc.pull })
			code, out := doBody(h, http.MethodPost, "/api/github/pr/merge", body, nil)
			if code != tc.code || !strings.Contains(out, `"`+tc.kind+`"`) || len(gh.sent()) != 0 {
				t.Fatalf("%d %s sent=%+v", code, out, gh.sent())
			}
		})
	}
	for _, tc := range []struct {
		name    string
		pull    string
		reviews string
		ok      bool
	}{
		{"clean", pullJSON("open", false, ghHead, "clean", "carol"), `[]`, true},
		{"unstable", pullJSON("open", false, ghHead, "unstable", "carol"), `[]`, true},
		{"author, only the app approved", pullJSON("open", false, ghHead, "clean", "dev"), `[{"state":"APPROVED","user":{"login":"mitoshi[bot]","type":"Bot"}}]`, false},
		{"author, a colleague approved", pullJSON("open", false, ghHead, "clean", "dev"), `[{"state":"APPROVED","user":{"login":"bob","type":"User"}}]`, true},
	} {
		h, gh, _ := ghLocal(t, true)
		gh.set(func(f *fakeGitHub) { f.pull, f.reviews = tc.pull, tc.reviews })
		code, _ := doBody(h, http.MethodPost, "/api/github/pr/merge", body, nil)
		if tc.ok != (code == http.StatusOK) || tc.ok != (len(gh.sent()) == 1) {
			t.Errorf("%s: %d sent=%d", tc.name, code, len(gh.sent()))
		}
	}
}

func TestGitHubActionsFollowTheRole(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		role  string
		allow bool
	}{{"admin", true}, {"maintainer", true}, {"viewer", false}, {"auditor", false}} {
		for _, rt := range ghRoutes("o/web") {
			t.Run(tc.role+"/"+rt.name, func(t *testing.T) {
				t.Parallel()
				h, gh, st, c := ghTeam(t, tc.role)
				code, body := doBody(h, http.MethodPost, rt.path, rt.body, govWrite(c, govOrigin))
				if tc.allow && code != http.StatusOK || !tc.allow && code != http.StatusNotFound {
					t.Fatalf("%d %s", code, body)
				}
				if got := len(gh.sent()); tc.allow != (got == 1) {
					t.Fatalf("GitHub writes = %d", got)
				}
				if !tc.allow {
					if len(govEntries(st, rt.audit+".denied")) == 0 {
						t.Fatalf("denial not audited: %v", st.auditActions())
					}
					return
				}
				for _, e := range st.audits {
					if strings.HasPrefix(e.Action, "github.") && !strings.Contains(e.Actor, "alice") {
						t.Errorf("audit actor = %q", e.Actor)
					}
				}
				for token := range gh.tokens() {
					if token != "Bearer tok-alice" {
						t.Errorf("acted with %q, want the person own token", token)
					}
				}
			})
		}
	}
}

func TestGitHubActionsNeedGitHubPermissionsOnTheRepository(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		repo  string
		route string
		allow bool
	}{
		{"push false on a run", repoReader, "rerun", false},
		{"missing permissions on a run", repoNoPerms, "rerun", false},
		{"push false on dispatch", repoReader, "dispatch", false},
		{"push false on approve", repoReader, "approve", false},
		{"writer may rerun", repoWriter, "rerun", true},
		{"writer may approve", repoWriter, "approve", true},
		{"writer may not merge", repoWriter, "merge", false},
		{"missing permissions on merge", repoNoPerms, "merge", false},
		{"maintainer may merge", repoMaintainer, "merge", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, gh, st, c := ghTeam(t, "admin")
			gh.set(func(f *fakeGitHub) { f.repo = tc.repo })
			var rt ghRoute
			for _, r := range ghRoutes("o/web") {
				if r.name == tc.route {
					rt = r
				}
			}
			code, body := doBody(h, http.MethodPost, rt.path, rt.body, govWrite(c, govOrigin))
			if tc.allow && code != http.StatusOK || !tc.allow && code != http.StatusNotFound {
				t.Fatalf("%d %s", code, body)
			}
			if got := len(gh.sent()); tc.allow != (got == 1) {
				t.Fatalf("GitHub writes = %d", got)
			}
			if !tc.allow && len(govEntries(st, rt.audit+".denied")) == 0 {
				t.Fatalf("denial not audited: %v", st.auditActions())
			}
		})
	}
}

func TestGitHubActionsOnATeamServerNeedAGitHubApp(t *testing.T) {
	t.Parallel()
	h, gh, _, c := ghTeamWith(t, ghTeamOpt{role: "admin", app: false, approve: true})
	rt := ghRoutes("o/web")[0]
	code, body := doBody(h, http.MethodPost, rt.path, rt.body, govWrite(c, govOrigin))
	if code != http.StatusNotFound || !strings.Contains(body, "actions_off") || len(gh.sent()) != 0 {
		t.Fatalf("%d %s", code, body)
	}
	caps := do(h, http.MethodGet, "/api/github/actions?repo=o/web", func(r *http.Request) { r.AddCookie(c) }).Body.String()
	if !strings.Contains(caps, `"enabled":false`) || !strings.Contains(caps, "GitHub App") {
		t.Fatalf("capabilities = %s", caps)
	}
	cfg := do(h, http.MethodGet, "/api/config", func(r *http.Request) { r.AddCookie(c) }).Body.String()
	if !strings.Contains(cfg, `"github_actions":{"enabled":false,"allowed":false,"reason":"GitHub actions on a team server need a configured GitHub App"}`) {
		t.Fatalf("config = %s", cfg)
	}
}

func TestGitHubApproveOnATeamServerRefusesTheAuthor(t *testing.T) {
	t.Parallel()
	h, gh, _, c := ghTeam(t, "admin")
	gh.set(func(f *fakeGitHub) { f.pull = pullJSON("open", false, ghHead, "clean", "Alice") })
	code, body := doBody(h, http.MethodPost, "/api/github/pr/approve", `{"repo":"o/web","number":7,"sha":"`+ghHead+`"}`, govWrite(c, govOrigin))
	if code != http.StatusForbidden || !strings.Contains(body, "self_approval") || len(gh.sent()) != 0 {
		t.Fatalf("%d %s", code, body)
	}
}

func TestLocalWritesGateTheLoopbackServerBehindTheAccessToken(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		loopback, writes, want bool
	}{{true, false, false}, {true, true, true}, {false, false, true}, {false, true, true}} {
		if got := localNeedsAccessToken(tc.loopback, tc.writes); got != tc.want {
			t.Errorf("localNeedsAccessToken(%v, %v) = %v", tc.loopback, tc.writes, got)
		}
	}
	if got := openURL("http://127.0.0.1:1", "#/runs", "tok"); got != "http://127.0.0.1:1/?access=tok#/runs" {
		t.Errorf("openURL = %s", got)
	}
	if got := openURL("http://127.0.0.1:1", "#/runs", ""); got != "http://127.0.0.1:1/#/runs" {
		t.Errorf("openURL = %s", got)
	}
}

func TestLocalWriteRoutesAnswer401WithoutTheAccessCookie(t *testing.T) {
	t.Parallel()
	gh, st := newFakeGitHub(t), &fakeStore{}
	srv := New(Deps{Hub: newFakeHub(), Store: st, UI: testUI, HookClient: gh.client(), Now: func() time.Time { return time.Unix(1700000000, 0) }},
		Options{Mode: core.ModeLocal, Repos: []string{"o/r"}, GitHubWrite: true, AccessToken: "once-secret"})
	code, _ := doBody(srv.Handler(), http.MethodPost, "/api/github/runs/rerun", `{"repo":"o/r","run_id":1}`, nil)
	if code != http.StatusUnauthorized || len(gh.sent()) != 0 {
		t.Fatalf("%d sent=%+v", code, gh.sent())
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

func TestGitHubCapabilitiesAreCachedPerRepository(t *testing.T) {
	t.Parallel()
	h, gh, _ := ghLocal(t, true)
	for range 4 {
		if code := do(h, http.MethodGet, "/api/github/actions?repo=o/r&methods=1", nil).Code; code != http.StatusOK {
			t.Fatalf("status %d", code)
		}
	}
	if n := gh.reads("/repos/o/r"); n != 1 {
		t.Fatalf("repository reads = %d, want 1", n)
	}
}
