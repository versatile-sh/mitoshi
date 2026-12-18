package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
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

func TestStatusTokenWithoutScopes(t *testing.T) {
	t.Parallel()
	scopes := ""
	srv, _ := statusServer(t, &scopes, http.StatusOK)
	st := NewClient("tok", srv.URL).Status(context.Background(), "gh")
	if st.Scopes == nil || len(st.Scopes) != 0 {
		t.Fatalf("scopes = %#v", st.Scopes)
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

func TestTokenSourceOrder(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "")
	t.Setenv("GH_TOKEN", "b")
	t.Setenv("GITHUB_TOKEN", "c")
	tok, src, err := TokenSource(context.Background())
	if err != nil || tok != "b" || src != "GH_TOKEN" {
		t.Fatalf("got %q %q %v", tok, src, err)
	}
	t.Setenv("MITOSHI_TOKEN", "a")
	if tok, src, _ := TokenSource(context.Background()); tok != "a" || src != "MITOSHI_TOKEN" {
		t.Fatalf("got %q %q", tok, src)
	}
}

func TestTokenSourceNone(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("PATH", t.TempDir())
	if tok, src, err := TokenSource(context.Background()); err == nil || tok != "" || src != "" {
		t.Fatalf("got %q %q %v", tok, src, err)
	}
}
