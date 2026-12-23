package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestEveryReadNamesTheRightItNeeds(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"/repos/o/r/actions/runs?per_page=30":                               "actions",
		"/repos/o/r/actions/jobs/5/logs":                                    "actions",
		"/repos/o/r/actions/runners":                                        "administration",
		"/repos/o/r/branches/main/protection/required_status_checks":        "administration",
		"/repos/o/r/branches/release/1.x/protection/required_status_checks": "administration",
		"/orgs/o/actions/runners":                                           "organization_self_hosted_runners",
		"/repos/o/r/commits/abc1234/check-runs?per_page=100":                "checks",
		"/repos/o/r/check-runs/5/annotations":                               "checks",
		"/repos/o/r/commits/abc1234":                                        "contents",
		"/repos/o/r/contents/.github/workflows/ci.yml?ref=abc1234":          "contents",
		"/repos/o/r/deployments":                                            "deployments",
		"/repos/o/r/pulls/7/files":                                          "pull_requests",
		"/repos/o/r":                                                        "",
		"/rate_limit":                                                       "",
		"/user/repos":                                                       "",
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://github.example/api/v3"+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := rightOf(req); got != want {
			t.Errorf("%s needs %q, want %q", path, got, want)
		}
		req.Method = http.MethodPost
		if got := rightOf(req); got != "" {
			t.Errorf("a change at %s counts as a read of %q", path, got)
		}
	}
}

func TestAClientKnowsWhichReadsWorked(t *testing.T) {
	t.Parallel()
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, "line") }))
	defer storage.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/logs"):
			http.Redirect(w, r, storage.URL, http.StatusFound)
		case strings.HasSuffix(r.URL.Path, "/check-runs"):
			http.Error(w, `{"message":"Resource not accessible by personal access token"}`, http.StatusForbidden)
		case strings.HasSuffix(r.URL.Path, "/graphql"):
			_, _ = fmt.Fprint(w, `{"data":{"viewer":{}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewClient("github_pat_test", srv.URL)
	if got := c.Tried(); len(got) != 0 {
		t.Fatalf("before the first read = %v", got)
	}
	for _, path := range []string{"/repos/o/r/actions/jobs/5/logs", "/repos/o/r/commits/abc1234/check-runs", "/repos/o/r/contents/ci.yml"} {
		resp, err := c.Get(context.Background(), path)
		if err == nil {
			_ = resp.Body.Close()
		}
	}
	var out struct{}
	if _, err := c.GraphQL(context.Background(), `query { viewer { pullRequests { totalCount } } }`, nil, &out); err != nil {
		t.Fatal(err)
	}
	want := []ReadTried{{Right: "actions", Worked: true}, {Right: "checks"}, {Right: "pull_requests", Worked: true}}
	if got := c.Tried(); !slices.Equal(got, want) {
		t.Fatalf("tried = %v, want %v: an address that GitHub does not know says nothing of a right", got, want)
	}
}
