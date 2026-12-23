package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnlyTheSignOnPageOfAnOrganizationIsTakenFromGitHub(t *testing.T) {
	t.Parallel()
	const request = "?authorization_request=AZSCKtL4U8yX1H3s_-="
	for _, c := range []struct{ name, api, header, want string }{
		{"GitHub", "", "required; url=https://github.com/orgs/acme-inc/sso" + request, "https://github.com/orgs/acme-inc/sso?authorization_request=AZSCKtL4U8yX1H3s_-%3D"},
		{"an Enterprise Server", "https://ghes.example.org/api/v3", "required; url=https://ghes.example.org/orgs/acme/sso", "https://ghes.example.org/orgs/acme/sso"},
		{"a tenant of ghe.com", "https://api.acme.ghe.com", "required; url=https://acme.ghe.com/orgs/acme/sso", "https://acme.ghe.com/orgs/acme/sso"},
		{"what it does not need is dropped", "", "required; url=https://github.com/orgs/acme/sso" + request + "&return_to=https://evil.example#x", "https://github.com/orgs/acme/sso?authorization_request=AZSCKtL4U8yX1H3s_-%3D"},
		{"a strange request is dropped", "", "required; url=https://github.com/orgs/acme/sso?authorization_request=%3Cscript%3E", "https://github.com/orgs/acme/sso"},
		{"another host", "", "required; url=https://evil.example/orgs/acme/sso" + request, ""},
		{"a host that looks like GitHub", "", "required; url=https://github.com.evil.example/orgs/acme/sso", ""},
		{"a host behind a name", "", "required; url=https://github.com@evil.example/orgs/acme/sso", ""},
		{"a name before the host", "", "required; url=https://someone@github.com/orgs/acme/sso", ""},
		{"GitHub without encryption", "", "required; url=http://github.com/orgs/acme/sso", ""},
		{"GitHub, and an Enterprise Server is configured", "https://ghes.example.org/api/v3", "required; url=https://github.com/orgs/acme/sso", ""},
		{"another page of GitHub", "", "required; url=https://github.com/login/oauth/authorize?client_id=x", ""},
		{"a way out of the page", "", "required; url=https://github.com/orgs/acme/sso/../../../evil", ""},
		{"a script", "", "required; url=javascript:alert(1)", ""},
		{"no address", "", "required", ""},
	} {
		away, page := NewClient("t", c.api).signOn(http.Header{"X-Github-Sso": {c.header}})
		if !away || page != c.want {
			t.Errorf("%s: %v %q, want %q", c.name, away, page, c.want)
		}
	}
	for _, header := range []string{"", "partial-results; organizations=1,2"} {
		if away, page := NewClient("t", "").signOn(http.Header{"X-Github-Sso": {header}}); away || page != "" {
			t.Errorf("%q: %v %q, want nothing", header, away, page)
		}
	}
}

func TestTheSignOnPageIsRememberedForAWhileAndNeverWrittenDown(t *testing.T) {
	t.Parallel()
	const path, page = "/repos/acme/web/actions/runs", "/orgs/acme/sso?authorization_request=once"
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Header().Set("X-GitHub-SSO", "required; url=http://"+r.Host+page)
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"message":"Resource protected by organization SAML enforcement."}`)
	}))
	defer srv.Close()
	cache := &memCache{}
	c := NewClient("t", srv.URL)
	c.SetCache(cache)
	for range 2 {
		_, _, err := c.getBody(t.Context(), path)
		var api *APIError
		if !errors.As(err, &api) || !api.SSO || api.AllowPage != srv.URL+page {
			t.Fatalf("refused with %+v", err)
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times, want the refusal remembered", asked)
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	for key, e := range cache.m {
		t.Errorf("written down: %s %s", key, e.Body)
	}
}

func TestTheListSaysHowManyOrganizationsAreMissing(t *testing.T) {
	t.Parallel()
	header, unchanged := "", false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if header != "" && r.URL.Query().Get("page") == "1" {
			w.Header().Set("X-GitHub-SSO", header)
		}
		if unchanged {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"`+header+`"`)
		_, _ = fmt.Fprint(w, `[{"full_name":"ana/notes"}]`)
	}))
	defer srv.Close()
	c := NewClient("t", srv.URL)
	for _, step := range []struct {
		name, header string
		unchanged    bool
		want         int
	}{
		{"everything is there", "", false, 0},
		{"two are left out", "partial-results; organizations=21955855,20582480", false, 2},
		{"nothing changed, and GitHub does not repeat it", "", true, 2},
		{"one was let in", "partial-results; organizations=20582480", false, 1},
		{"all were let in", "", false, 0},
	} {
		header, unchanged = step.header, step.unchanged
		if _, _, err := c.ViewerRepos(WithAsk(context.Background()), 0); err != nil {
			t.Fatal(err)
		}
		if got := c.LeftOut(); got != step.want {
			t.Errorf("%s: %d, want %d", step.name, got, step.want)
		}
	}
}
