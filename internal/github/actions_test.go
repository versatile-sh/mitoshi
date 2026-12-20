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
