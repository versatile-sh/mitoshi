package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type gqlRecorder struct {
	mu    sync.Mutex
	auth  map[string]string
	posts map[string]int
}

func newGQLServer(t *testing.T, failOwner string) (*httptest.Server, *gqlRecorder) {
	t.Helper()
	rec := &gqlRecorder{auth: map[string]string{}, posts: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		owner, _ := body.Variables["o0"].(string)
		rec.mu.Lock()
		rec.auth[owner] = r.Header.Get("Authorization")
		rec.posts[owner]++
		rec.mu.Unlock()
		if owner == failOwner {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"message":"boom"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"r0":{"pullRequests":{"nodes":[]}}}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func TestGraphQLCarriesTheInstallationTokenOfEachOwner(t *testing.T) {
	t.Parallel()
	srv, rec := newGQLServer(t, "")
	c := NewClient("fallback", srv.URL)
	c.tokenFor = func(_ context.Context, owner string) (string, error) { return "tok-" + owner, nil }
	p := NewPRSource(c).(*prSource)
	res := p.PullRequestsBatch(context.Background(), []string{"a/x", "b/y"}, "open", 5)
	for _, repo := range []string{"a/x", "b/y"} {
		if res[repo].Err != nil {
			t.Fatalf("%s: %v", repo, res[repo].Err)
		}
	}
	if rec.auth["a"] != "Bearer tok-a" || rec.auth["b"] != "Bearer tok-b" {
		t.Fatalf("authorization per owner = %v", rec.auth)
	}
}

func TestGraphQLFailureOfOneOwnerKeepsTheOthersOnGraphQL(t *testing.T) {
	t.Parallel()
	srv, rec := newGQLServer(t, "bad")
	p := NewPRSource(NewClient("t", srv.URL)).(*prSource)
	repos := []string{"good/x", "bad/y"}
	p.PullRequestsBatch(context.Background(), repos, "open", 5)
	p.PullRequestsBatch(context.Background(), repos, "open", 5)
	if rec.posts["good"] != 2 || rec.posts["bad"] != 1 {
		t.Fatalf("graphql posts = %v, want good=2 bad=1", rec.posts)
	}
}

func TestSameHostComparesSchemeAndPort(t *testing.T) {
	t.Parallel()
	c := NewClient("t", "https://api.github.com")
	for raw, want := range map[string]bool{
		"https://api.github.com/x":      true,
		"http://api.github.com/x":       false,
		"https://api.github.com:8443/x": false,
		"https://evil.example/x":        false,
	} {
		if got := c.sameHost(raw); got != want {
			t.Errorf("sameHost(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestRateLimitBlocksOnlyTheLimitedTokenAndClampsRetryAfter(t *testing.T) {
	t.Parallel()
	var calls sync.Map
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		n, _ := calls.LoadOrStore(auth, new(int))
		*n.(*int)++
		if auth == "Bearer tok-a" {
			w.Header().Set("Retry-After", "99999999")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"slow down"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	now := time.Unix(1_800_000_000, 0)
	c := NewClient("t", srv.URL)
	c.now = func() time.Time { return now }
	c.tokenFor = func(_ context.Context, owner string) (string, error) { return "tok-" + owner, nil }
	var rl *RateLimitError
	err := c.GetJSON(context.Background(), "/repos/a/r/x", &struct{}{})
	if !asRateLimit(err, &rl) || rl.Reset.After(now.Add(maxPause)) {
		t.Fatalf("err = %v, want a rate limit clamped to %v", err, maxPause)
	}
	if err := c.GetJSON(context.Background(), "/repos/a/r/x", &struct{}{}); !asRateLimit(err, &rl) {
		t.Fatalf("second call = %v", err)
	}
	if err := c.GetJSON(context.Background(), "/repos/b/r/x", &struct{}{}); err != nil {
		t.Fatalf("other owner blocked: %v", err)
	}
	if n, _ := calls.Load("Bearer tok-a"); *n.(*int) != 1 {
		t.Fatalf("limited token reached the server %d times", *n.(*int))
	}
}

func asRateLimit(err error, target **RateLimitError) bool {
	rl, ok := err.(*RateLimitError)
	if ok {
		*target = rl
	}
	return ok
}
