package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github/githubtest"
)

func statusServer(t *testing.T, scopes *string, code int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/rate_limit" {
			http.NotFound(w, r)
			return
		}
		if scopes != nil {
			w.Header().Set("X-OAuth-Scopes", *scopes)
		}
		if code != http.StatusOK {
			http.Error(w, `{"message":"Bad credentials"}`, code)
			return
		}
		_, _ = fmt.Fprint(w, `{"resources":{"core":{"limit":5000,"remaining":4990,"reset":1700000000}}}`)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestStatusClassicToken(t *testing.T) {
	t.Parallel()
	scopes := "repo, workflow"
	srv, _ := statusServer(t, &scopes, http.StatusOK)
	st := NewClient("tok", srv.URL).Status(context.Background(), "GH_TOKEN")
	if !st.Connected || st.Source != "GH_TOKEN" || st.Problem != "" {
		t.Fatalf("status = %+v", st)
	}
	if len(st.Scopes) != 2 || st.Scopes[0] != "repo" || st.Scopes[1] != "workflow" {
		t.Fatalf("scopes = %v", st.Scopes)
	}
	if st.Rate == nil || st.Rate.Limit != 5000 || st.Rate.Remaining != 4990 || st.Rate.Reset.Unix() != 1700000000 {
		t.Fatalf("rate = %+v", st.Rate)
	}
}

func TestStatusFineGrainedTokenHasNoScopes(t *testing.T) {
	t.Parallel()
	srv, _ := statusServer(t, nil, http.StatusOK)
	st := NewClient("tok", srv.URL).Status(context.Background(), "gh")
	if !st.Connected || st.Scopes != nil {
		t.Fatalf("status = %+v", st)
	}
}

func TestAnEmptyListOfScopesCountsOnlyFromATokenThatHasScopes(t *testing.T) {
	t.Parallel()
	for token, counts := range map[string]bool{
		"ghp_test": true, "gho_test": true, strings.Repeat("0a", 20): true,
		"github_pat_test": false, "ghs_test": false, "ghu_test": false, "tok": false,
	} {
		scopes := ""
		srv, _ := statusServer(t, &scopes, http.StatusOK)
		st := NewClient(token, srv.URL).Status(context.Background(), "gh")
		if !st.Connected || len(st.Scopes) != 0 || (st.Scopes != nil) != counts {
			t.Errorf("a token like %q: scopes = %#v, want them told: %v", token, st.Scopes, counts)
		}
	}
}

func TestStatusBadCredentials(t *testing.T) {
	t.Parallel()
	srv, _ := statusServer(t, nil, http.StatusUnauthorized)
	st := NewClient("tok", srv.URL).Status(context.Background(), "GITHUB_TOKEN")
	if st.Connected || st.Problem != "bad_credentials" || st.Rate != nil {
		t.Fatalf("status = %+v", st)
	}
}

func TestStatusUnreachable(t *testing.T) {
	t.Parallel()
	srv, _ := statusServer(t, nil, http.StatusOK)
	srv.Close()
	st := NewClient("tok", srv.URL).Status(context.Background(), "gh")
	if st.Connected || st.Problem != "unreachable" {
		t.Fatalf("status = %+v", st)
	}
}

func TestAGitHubThatCountsNoRequestsIsConnected(t *testing.T) {
	t.Parallel()
	about := func(code int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/meta" {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(code)
			_, _ = fmt.Fprint(w, body)
		}
	}
	for name, c := range map[string]struct {
		answer http.HandlerFunc
		want   Status
	}{
		"an Enterprise Server": {func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-OAuth-Scopes", "repo, workflow")
			githubtest.WithoutLimit(w, r)
		}, Status{Source: "gh", Connected: true, NoLimit: true, Scopes: []string{"repo", "workflow"}}},
		"an address without an API":   {http.NotFound, Status{Source: "gh", Problem: "http_404"}},
		"a web page with that name":   {about(http.StatusOK, "<!doctype html><title>Meta</title>"), Status{Source: "gh", Problem: "http_404"}},
		"an answer without a version": {about(http.StatusOK, `{"domains":{}}`), Status{Source: "gh", Problem: "http_404"}},
		"a token that it refuses":     {about(http.StatusUnauthorized, `{"message":"Bad credentials"}`), Status{Source: "gh", Problem: "bad_credentials"}},
		"a server that is in trouble": {about(http.StatusBadGateway, ""), Status{Source: "gh", Problem: "http_502"}},
		"a server that then goes away": {func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/meta" {
				panic(http.ErrAbortHandler)
			}
			http.NotFound(w, r)
		}, Status{Source: "gh", Problem: "unreachable"}},
	} {
		srv := httptest.NewServer(c.answer)
		t.Cleanup(srv.Close)
		got := NewClient("tok", srv.URL).Status(t.Context(), "gh")
		if (got.Err == nil) != got.Connected {
			t.Errorf("%s: connected %v with the error %v", name, got.Connected, got.Err)
		}
		if got.Err = nil; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestStatusFuncCachesForTTL(t *testing.T) {
	t.Parallel()
	srv, calls := statusServer(t, nil, http.StatusOK)
	c := NewClient("tok", srv.URL)
	now := time.Unix(1700000000, 0)
	c.now = func() time.Time { return now }
	probe := c.StatusFunc("gh", time.Minute)
	probe(context.Background())
	probe(context.Background())
	if calls.Load() != 1 {
		t.Fatalf("calls within ttl = %d", calls.Load())
	}
	now = now.Add(2 * time.Minute)
	probe(context.Background())
	if calls.Load() != 2 {
		t.Fatalf("calls after ttl = %d", calls.Load())
	}
}

func TestAGitHubThatGivesNoAnswerIsAskedAgainSoon(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		answer  http.HandlerFunc
		after   time.Duration
		problem string
	}{
		{"no answer", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, askSoon, ""},
		{"a refused token, which GitHub blocks when it comes too often", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }, askSoon, "bad_credentials"},
		{"a refused token, later", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }, time.Minute, ""},
	} {
		var back atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !back.Load() {
				c.answer(w, r)
				return
			}
			_, _ = fmt.Fprint(w, `{}`)
		}))
		defer srv.Close()
		client := NewClient("tok", srv.URL)
		now := time.Unix(1700000000, 0)
		client.now = func() time.Time { return now }
		probe := client.StatusFunc("gh", time.Minute)
		if st := probe(t.Context()); st.Connected {
			t.Fatalf("%s: %+v", c.name, st)
		}
		back.Store(true)
		now = now.Add(c.after)
		if st := probe(t.Context()); st.Problem != c.problem || st.Connected != (c.problem == "") {
			t.Errorf("%s, after %s: %+v", c.name, c.after, st)
		}
	}
}

func TestTokenSourceOrder(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "")
	t.Setenv("GH_TOKEN", "b")
	t.Setenv("GITHUB_TOKEN", "c")
	tok, src, err := TokenSource(context.Background(), "")
	if err != nil || tok != "b" || src != "GH_TOKEN" {
		t.Fatalf("got %q %q %v", tok, src, err)
	}
	t.Setenv("MITOSHI_TOKEN", "a")
	if tok, src, _ := TokenSource(context.Background(), ""); tok != "a" || src != "MITOSHI_TOKEN" {
		t.Fatalf("got %q %q", tok, src)
	}
}

func TestTokenSourceNone(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("PATH", t.TempDir())
	if tok, src, err := TokenSource(context.Background(), ""); err == nil || tok != "" || src != "" {
		t.Fatalf("got %q %q %v", tok, src, err)
	}
}

func TestARefusalHasANameAndTheWordsOfGitHubWhenItHasNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		err         error
		name, words string
	}{
		{&APIError{Status: 403, Message: "Resource protected by organization SAML enforcement.", SSO: true}, "sso_required", ""},
		{&APIError{Status: 403, Message: "Resource not accessible by personal access token"}, "no_permission", ""},
		{&APIError{Status: 403, Message: "Resource not accessible by integration"}, "no_permission", ""},
		{&APIError{Status: 403, Message: "`acme` forbids access via a personal access token (classic)."}, "http_403", "`acme` forbids access via a personal access token (classic)."},
		{&APIError{Status: 403, Message: strings.Repeat("é", 400)}, "http_403", strings.Repeat("é", maxWords) + "…"},
		{&APIError{Status: 403, Message: "Forbidden"}, "http_403", ""},
		{&APIError{Status: 404, Message: "Not Found"}, "http_404", ""},
		{&APIError{Status: 401, Message: "Bad credentials"}, "bad_credentials", ""},
		{&RateLimitError{}, "rate_limited", ""},
		{errors.New("dial tcp: no route"), "unreachable", ""},
	} {
		words := ""
		if api := (*APIError)(nil); errors.As(c.err, &api) {
			words = api.Words()
		}
		if got := ProblemOf(fmt.Errorf("listing: %w", c.err)); got != c.name || words != c.words {
			t.Errorf("%v: %q %q, want %q %q", c.err, got, words, c.name, c.words)
		}
	}
}
