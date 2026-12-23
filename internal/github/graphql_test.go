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
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func noJitter(d time.Duration) time.Duration { return 0 }

func TestRetryAfterPausesEveryCall(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "30")
		http.Error(w, `{"message":"slow down"}`, http.StatusForbidden)
	}))
	defer srv.Close()
	now := time.Unix(1_800_000_000, 0)
	c := NewClient("t", srv.URL)
	c.jitter = noJitter
	c.now = func() time.Time { return now }
	var rl *RateLimitError
	if err := c.GetJSON(context.Background(), "/x", &struct{}{}); !errors.As(err, &rl) || !rl.Reset.Equal(now.Add(30*time.Second)) {
		t.Fatalf("first err = %v", err)
	}
	if err := c.Send(context.Background(), http.MethodPost, "/y", nil, nil); !errors.As(err, &rl) || !rl.Reset.Equal(now.Add(30*time.Second)) {
		t.Fatalf("paused err = %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("server calls = %d, want 1", calls.Load())
	}
	now = now.Add(31 * time.Second)
	_ = c.GetJSON(context.Background(), "/x", &struct{}{})
	if calls.Load() != 2 {
		t.Fatalf("server calls after pause = %d, want 2", calls.Load())
	}
}

func TestPauseAddsJitter(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	c := NewClient("t", "")
	c.now = func() time.Time { return now }
	c.jitter = func(time.Duration) time.Duration { return 5 * time.Second }
	c.pause(tokenID("t"), now.Add(10*time.Second))
	if until, ok := c.blockedUntil(tokenID("t")); !ok || !until.Equal(now.Add(15*time.Second)) {
		t.Fatalf("until = %v ok = %v", until, ok)
	}
}

func TestInFlightCapped(t *testing.T) {
	t.Parallel()
	var cur, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		cur.Add(-1)
		_, _ = fmt.Fprint(w, `{}`)
	}))
	defer srv.Close()
	c := NewClient("t", srv.URL)
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = c.GetJSON(context.Background(), fmt.Sprintf("/p/%d", i), &struct{}{})
		}()
	}
	wg.Wait()
	if peak.Load() > maxInFlight {
		t.Fatalf("peak in flight = %d, cap %d", peak.Load(), maxInFlight)
	}
}

func TestGraphQLURL(t *testing.T) {
	t.Parallel()
	for base, want := range map[string]string{
		"":                           "https://api.github.com/graphql",
		"https://ghe.example/api/v3": "https://ghe.example/api/graphql",
		"http://127.0.0.1:1":         "http://127.0.0.1:1/graphql",
	} {
		if got := NewClient("", base).graphQLURL(); got != want {
			t.Errorf("%q: got %q want %q", base, got, want)
		}
	}
}

func graphQLReply(t *testing.T, repos map[string]string) string {
	t.Helper()
	data := map[string]any{"rateLimit": map[string]any{"cost": 1, "remaining": 4999, "resetAt": "2026-12-18T10:00:00Z"}}
	for alias, sha := range repos {
		data[alias] = map[string]any{"pullRequests": map[string]any{"nodes": []any{map[string]any{
			"number": 7, "title": "t", "state": "OPEN", "isDraft": false, "url": "https://x/7", "createdAt": "2026-12-16T09:00:00Z", "updatedAt": "2026-12-18T09:00:00Z",
			"reviewDecision": nil, "mergeable": "CONFLICTING",
			"author": map[string]any{"login": "a"}, "headRefName": "f", "headRefOid": sha, "baseRefName": "main",
			"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"statusCheckRollup": map[string]any{"contexts": map[string]any{
				"pageInfo": map[string]any{"hasNextPage": false},
				"nodes": []any{
					map[string]any{"__typename": "CheckRun", "name": "build", "status": "COMPLETED", "conclusion": "FAILURE"},
					map[string]any{"__typename": "StatusContext"},
				},
			}}}}}},
		}}}}
	}
	raw, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

type repliesWith func(r *http.Request) (status int, body string)

func (f repliesWith) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := f(r)
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestPullRequestsOfTwoReposShareOneGraphQLRequest(t *testing.T) {
	t.Parallel()
	synctest.Test(t, pullRequestsShareOneRequest)
}

func pullRequestsShareOneRequest(t *testing.T) {
	var gql atomic.Int32
	c := NewClient("t", "https://github.test")
	c.hc.Transport = repliesWith(func(r *http.Request) (int, string) {
		if r.URL.Path != "/graphql" {
			return http.StatusNotFound, `{"message":"Not Found"}`
		}
		gql.Add(1)
		return http.StatusOK, graphQLReply(t, map[string]string{"r0": "aaaaaaa", "r1": "bbbbbbb"})
	})
	p := NewPRSource(c).(*prSource)
	var wg sync.WaitGroup
	got := make([][]model.PRSummary, 2)
	errs := make([]error, 2)
	for i, repo := range []string{"o/a", "o/b"} {
		wg.Go(func() { got[i], errs[i] = p.PullRequests(t.Context(), repo, "open", 30) })
	}
	wg.Wait()
	for i := range got {
		if errs[i] != nil || len(got[i]) != 1 {
			t.Fatalf("repo %d: %v %v", i, got[i], errs[i])
		}
	}
	if gql.Load() != 1 {
		t.Fatalf("graphql requests = %d, want 1", gql.Load())
	}
	if got[0][0].Repo != "o/a" || got[1][0].Repo != "o/b" || got[0][0].HeadSHA != "aaaaaaa" || got[1][0].HeadSHA != "bbbbbbb" {
		t.Fatalf("rows mixed up: %+v %+v", got[0][0], got[1][0])
	}
	r := got[0][0].Checks
	if r.Total != 1 || r.Failure != 1 {
		t.Fatalf("rollup = %+v", r)
	}
}

func TestPullRequestsSayWhatTheyWaitFor(t *testing.T) {
	t.Parallel()
	for name, decision := range map[string]string{"REVIEW_REQUIRED": "REVIEW_REQUIRED", "APPROVED": "APPROVED", model.ReviewNone: ""} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/graphql" {
				http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
				return
			}
			reply := graphQLReply(t, map[string]string{"r0": "aaaaaaa"})
			if decision != "" {
				reply = strings.Replace(reply, `"reviewDecision":null`, `"reviewDecision":"`+decision+`"`, 1)
			}
			_, _ = fmt.Fprint(w, reply)
		}))
		list, err := NewPRSource(NewClient("t", srv.URL)).PullRequests(context.Background(), "o/a", "open", 30)
		srv.Close()
		if err != nil || len(list) != 1 {
			t.Fatalf("%s: list = %v, err = %v", name, list, err)
		}
		if got := list[0]; got.ReviewDecision != name || got.Mergeable != "CONFLICTING" {
			t.Errorf("%s: decision = %q, mergeable = %q", name, got.ReviewDecision, got.Mergeable)
		}
		if at := list[0].CreatedAt; at == nil || !at.Equal(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)) {
			t.Errorf("%s: created at %v", name, at)
		}
	}
}

func TestPullRequestsBatchFallsBackToREST(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/graphql":
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		case "/repos/o/a/pulls":
			_, _ = fmt.Fprint(w, `[]`)
		default:
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		}
	}))
	defer srv.Close()
	p := NewPRSource(NewClient("t", srv.URL)).(*prSource)
	res := p.PullRequestsBatch(context.Background(), []string{"o/a", "bad"}, "open", 5)
	if res["o/a"].Err != nil || res["bad"].Err == nil {
		t.Fatalf("res = %+v", res)
	}
}

func TestPullRequestsBatchRateLimitedGraphQL(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"errors":[{"type":"RATE_LIMITED","message":"limit"}]}`)
	}))
	defer srv.Close()
	p := NewPRSource(NewClient("t", srv.URL)).(*prSource)
	res := p.PullRequestsBatch(context.Background(), []string{"o/a"}, "open", 5)
	var rl *RateLimitError
	if !errors.As(res["o/a"].Err, &rl) {
		t.Fatalf("err = %v", res["o/a"].Err)
	}
}

func TestBuildPRQueryAliasesEveryRepo(t *testing.T) {
	t.Parallel()
	q, vars := buildPRQuery([]string{"o/a", "p/b"}, prQuery{state: "all", limit: 20, checks: namedChecks})
	for _, want := range []string{"r0: repository(owner: $o0, name: $n0)", "r1: repository(owner: $o1, name: $n1)", "rateLimit { cost remaining resetAt }", "createdAt updatedAt reviewDecision mergeable"} {
		if !contains(q, want) {
			t.Errorf("query lacks %q", want)
		}
	}
	if contains(q, "annotations") {
		t.Error("the annotations of a check make the question fifty times as dear, and no list shows them")
	}
	if vars["o1"] != "p" || vars["n1"] != "b" || vars["limit"] != 20 {
		t.Fatalf("vars = %v", vars)
	}
}
