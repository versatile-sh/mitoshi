package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const headSHA = "0123456789abcdef0123456789abcdef01234567"

type sent struct {
	method string
	path   string
	auth   string
	body   map[string]any
}

func fakeActions(t *testing.T, status int, reply string) (ActionAdmin, *[]sent) {
	t.Helper()
	var got []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		got = append(got, sent{r.Method, r.URL.EscapedPath(), r.Header.Get("Authorization"), body})
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return ActionAdmin{C: NewClient("tok", srv.URL)}, &got
}

func TestActionAdminRequestShapes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		status int
		call   func(a ActionAdmin) error
		method string
		path   string
		body   map[string]any
	}{
		{"rerun", http.StatusCreated, func(a ActionAdmin) error { return a.Rerun(ctx, "o/r", 42) }, "POST", "/repos/o/r/actions/runs/42/rerun", nil},
		{"rerun failed", http.StatusCreated, func(a ActionAdmin) error { return a.RerunFailed(ctx, "o/r", 42) }, "POST", "/repos/o/r/actions/runs/42/rerun-failed-jobs", nil},
		{"cancel", http.StatusAccepted, func(a ActionAdmin) error { return a.Cancel(ctx, "o/r", 42) }, "POST", "/repos/o/r/actions/runs/42/cancel", nil},
		{"dispatch by file", http.StatusNoContent, func(a ActionAdmin) error {
			return a.Dispatch(ctx, "o/r", "ci.yml", "main", map[string]string{"env": "stage"})
		}, "POST", "/repos/o/r/actions/workflows/ci.yml/dispatches", map[string]any{"ref": "main", "inputs": map[string]any{"env": "stage"}}},
		{"dispatch by id without inputs", http.StatusNoContent, func(a ActionAdmin) error {
			return a.Dispatch(ctx, "o/r", "1234", "release/1.x", nil)
		}, "POST", "/repos/o/r/actions/workflows/1234/dispatches", map[string]any{"ref": "release/1.x"}},
		{"approve pins the head", http.StatusOK, func(a ActionAdmin) error { return a.Approve(ctx, "o/r", 7, headSHA, "ship it") }, "POST", "/repos/o/r/pulls/7/reviews",
			map[string]any{"event": "APPROVE", "commit_id": headSHA, "body": "ship it"}},
		{"approve without comment", http.StatusOK, func(a ActionAdmin) error { return a.Approve(ctx, "o/r", 7, headSHA, "") }, "POST", "/repos/o/r/pulls/7/reviews",
			map[string]any{"event": "APPROVE", "commit_id": headSHA}},
		{"merge sends the sha", http.StatusOK, func(a ActionAdmin) error {
			_, err := a.Merge(ctx, "o/r", 7, MergeRequest{Method: MergeMethodSquash, SHA: headSHA})
			return err
		}, "PUT", "/repos/o/r/pulls/7/merge", map[string]any{"merge_method": "squash", "sha": headSHA}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, got := fakeActions(t, tc.status, `{"merged":true,"sha":"abc"}`)
			if err := tc.call(a); err != nil {
				t.Fatal(err)
			}
			if len(*got) != 1 {
				t.Fatalf("calls = %d", len(*got))
			}
			g := (*got)[0]
			if g.method != tc.method || g.path != tc.path || g.auth != "Bearer tok" {
				t.Fatalf("sent %s %s auth=%q", g.method, g.path, g.auth)
			}
			if tc.body != nil {
				want, _ := json.Marshal(tc.body)
				have, _ := json.Marshal(g.body)
				if string(want) != string(have) {
					t.Fatalf("body = %s, want %s", have, want)
				}
			}
		})
	}
}

func TestActionAdminRefusesBadInputBeforeSending(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, got := fakeActions(t, http.StatusOK, `{}`)
	long := strings.Repeat("x", 3000)
	many := map[string]string{}
	for i := range 26 {
		many["k"+string(rune('a'+i))] = "v"
	}
	for name, err := range map[string]error{
		"repo":            a.Rerun(ctx, "../etc", 1),
		"run id":          a.Cancel(ctx, "o/r", 0),
		"workflow path":   a.Dispatch(ctx, "o/r", "../x.yml", "main", nil),
		"workflow ext":    a.Dispatch(ctx, "o/r", "ci.sh", "main", nil),
		"ref":             a.Dispatch(ctx, "o/r", "ci.yml", "a b", nil),
		"input key":       a.Dispatch(ctx, "o/r", "ci.yml", "main", map[string]string{"a b": "1"}),
		"input value":     a.Dispatch(ctx, "o/r", "ci.yml", "main", map[string]string{"a": long}),
		"too many inputs": a.Dispatch(ctx, "o/r", "ci.yml", "main", many),
		"approve sha":     a.Approve(ctx, "o/r", 1, "main", ""),
		"approve number":  a.Approve(ctx, "o/r", 0, headSHA, ""),
		"approve body":    a.Approve(ctx, "o/r", 1, headSHA, long+long),
		"merge sha": func() error {
			_, err := a.Merge(ctx, "o/r", 1, MergeRequest{Method: "merge", SHA: ""})
			return err
		}(),
		"merge method": func() error {
			_, err := a.Merge(ctx, "o/r", 1, MergeRequest{Method: "force", SHA: headSHA})
			return err
		}(),
	} {
		if !errors.Is(err, ErrActionInput) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if len(*got) != 0 {
		t.Fatalf("%d requests leaked", len(*got))
	}
}

func TestActionAdminSurfacesGitHubStatus(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusConflict, http.StatusUnprocessableEntity} {
		a, _ := fakeActions(t, status, `{"message":"nope"}`)
		_, err := a.Merge(context.Background(), "o/r", 1, MergeRequest{Method: "merge", SHA: headSHA})
		var api *APIError
		if !errors.As(err, &api) || api.Status != status {
			t.Errorf("status %d: err = %v", status, err)
		}
	}
}

func TestMergeMethodsReadsTheRepositoryFlags(t *testing.T) {
	t.Parallel()
	a, got := fakeActions(t, http.StatusOK, `{"allow_merge_commit":false,"allow_squash_merge":true,"allow_rebase_merge":true}`)
	m, err := a.MergeMethods(context.Background(), "o/r")
	if err != nil || (*got)[0].path != "/repos/o/r" {
		t.Fatalf("m = %+v err = %v", m, err)
	}
	if strings.Join(m.Allowed(), ",") != "squash,rebase" || m.Allows("merge") || !m.Allows("squash") || m.Allows("x") {
		t.Fatalf("allowed = %v", m.Allowed())
	}
}

func TestValidRefAcceptsOnlyBareNamesAndHeadsOrTagsRefs(t *testing.T) {
	t.Parallel()
	for ref, want := range map[string]bool{
		"main":                 true,
		"release/1.x":          true,
		"v1.2.3":               true,
		"refs/heads/feature/x": true,
		"refs/tags/v1":         true,
		"refs/pull/7/head":     false,
		"refs/remotes/o/main":  false,
		"refs/heads/../x":      false,
		"a..b":                 false,
		"-flag":                false,
		"branch/":              false,
		"/branch":              false,
		"a@{1}":                false,
		"topic.lock":           false,
		"refs/heads/x.lock/y":  false,
		"a//b":                 false,
		"trailing.":            false,
		".hidden":              false,
		"a b":                  false,
		"line\nbreak":          false,
		"":                     false,
	} {
		if ValidRef(ref) != want {
			t.Errorf("ValidRef(%q) = %v, want %v", ref, !want, want)
		}
	}
}

func TestActionRepoRefusesTheReservedLocalOwner(t *testing.T) {
	t.Parallel()
	for repo, want := range map[string]bool{"o/r": true, "local/x": false, "LOCAL/x": false, "locals/x": true} {
		if ValidActionRepo(repo) != want {
			t.Errorf("ValidActionRepo(%q) = %v", repo, !want)
		}
	}
}

func TestRepoPermissionsFailClosed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		reply        string
		write, merge bool
	}{
		{"missing object", `{}`, false, false},
		{"read only", `{"permissions":{"pull":true,"push":false}}`, false, false},
		{"writer", `{"permissions":{"push":true}}`, true, false},
		{"maintainer", `{"permissions":{"push":true,"maintain":true}}`, true, true},
		{"admin", `{"permissions":{"push":true,"admin":true}}`, true, true},
		{"maintain without push", `{"permissions":{"maintain":true}}`, false, false},
	} {
		a, _ := fakeActions(t, http.StatusOK, tc.reply)
		info, err := a.Repo(context.Background(), "o/r")
		if err != nil || info.Permissions.CanWrite() != tc.write || info.Permissions.CanMerge() != tc.merge {
			t.Errorf("%s: %+v %v", tc.name, info.Permissions, err)
		}
	}
}

func TestCheckMergeAndApproveGateOnWhatGitHubReports(t *testing.T) {
	t.Parallel()
	pull := func(state string, draft bool, sha, mergeable, author string) string {
		b, _ := json.Marshal(map[string]any{"state": state, "draft": draft, "mergeable_state": mergeable, "head": map[string]string{"sha": sha}, "user": map[string]string{"login": author}})
		return string(b)
	}
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		reply string
		actor string
		code  string
	}{
		{"clean", pull("open", false, headSHA, "clean", "ann"), "bob", ""},
		{"has hooks", pull("open", false, headSHA, "has_hooks", "ann"), "bob", ""},
		{"unstable", pull("open", false, headSHA, "unstable", "ann"), "bob", ""},
		{"blocked", pull("open", false, headSHA, "blocked", "ann"), "bob", GateBlocked},
		{"dirty", pull("open", false, headSHA, "dirty", "ann"), "bob", GateConflicts},
		{"behind", pull("open", false, headSHA, "behind", "ann"), "bob", GateBehind},
		{"unknown", pull("open", false, headSHA, "unknown", "ann"), "bob", GateNotReady},
		{"draft", pull("open", true, headSHA, "clean", "ann"), "bob", GateDraft},
		{"closed", pull("closed", false, headSHA, "clean", "ann"), "bob", GateNotOpen},
		{"head moved", pull("open", false, "ffffffffffffffffffffffffffffffffffffffff", "clean", "ann"), "bob", GateHeadChanged},
	} {
		a, _ := fakeActions(t, http.StatusOK, tc.reply)
		err := a.CheckMerge(ctx, "o/r", 7, headSHA, tc.actor)
		var g *Gate
		switch {
		case tc.code == "" && err != nil, tc.code != "" && (!errors.As(err, &g) || g.Code != tc.code):
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
	a, _ := fakeActions(t, http.StatusOK, pull("open", false, headSHA, "clean", "Ann"))
	var g *Gate
	if err := a.CheckApprove(ctx, "o/r", 7, headSHA, "ann"); !errors.As(err, &g) || g.Code != GateSelfApproval {
		t.Errorf("self approval: %v", err)
	}
	if err := a.CheckApprove(ctx, "o/r", 7, headSHA, "bob"); err != nil {
		t.Errorf("other approver: %v", err)
	}
}

func TestAuthorMergeNeedsAnIndependentHumanApproval(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		reviews string
		ok      bool
	}{
		{"none", `[]`, false},
		{"only the app", `[{"state":"APPROVED","user":{"login":"mitoshi[bot]","type":"Bot"}}]`, false},
		{"only the author", `[{"state":"APPROVED","user":{"login":"Ann","type":"User"}}]`, false},
		{"approval then changes requested", `[{"state":"APPROVED","user":{"login":"bob","type":"User"}},{"state":"CHANGES_REQUESTED","user":{"login":"bob","type":"User"}}]`, false},
		{"another person", `[{"state":"APPROVED","user":{"login":"bob","type":"User"}}]`, true},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/reviews") {
				_, _ = io.WriteString(w, tc.reviews)
				return
			}
			_, _ = io.WriteString(w, `{"state":"open","mergeable_state":"clean","head":{"sha":"`+headSHA+`"},"user":{"login":"ann"}}`)
		}))
		a := ActionAdmin{C: NewClient("tok", srv.URL)}
		err := a.CheckMerge(context.Background(), "o/r", 7, headSHA, "ANN")
		var g *Gate
		if tc.ok && err != nil || !tc.ok && (!errors.As(err, &g) || g.Code != GateSelfApproval) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		srv.Close()
	}
}
