package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func pageReply(t *testing.T, number int, hasNext bool, end string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"data": map[string]any{"r0": map[string]any{"pullRequests": map[string]any{
		"pageInfo": map[string]any{"hasNextPage": hasNext, "endCursor": end},
		"nodes": []any{map[string]any{
			"number": number, "title": "t", "state": "CLOSED", "url": "https://x", "updatedAt": "2026-12-18T09:00:00Z",
			"headRefName": "f", "headRefOid": "abc1234", "baseRefName": "main",
			"commits": map[string]any{"nodes": []any{}},
		}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPullRequestsPageFollowsGraphQLCursor(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var afters []any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		var body struct {
			Variables map[string]any `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		afters = append(afters, body.Variables["after"])
		mu.Unlock()
		if body.Variables["after"] == "c1" {
			_, _ = fmt.Fprint(w, pageReply(t, 1, false, "c2"))
			return
		}
		_, _ = fmt.Fprint(w, pageReply(t, 2, true, "c1"))
	}))
	defer srv.Close()
	ps := NewPRSource(NewClient("t", srv.URL)).(model.PRPageSource)
	first, err := ps.PullRequestsPage(context.Background(), "o/r", "closed", 100, "")
	if err != nil || !first.HasMore || first.Next != "c1" || first.PRs[0].Number != 2 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, err := ps.PullRequestsPage(context.Background(), "o/r", "closed", 100, first.Next)
	if err != nil || second.HasMore || second.PRs[0].Number != 1 {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	if len(afters) != 2 || afters[0] != nil || afters[1] != "c1" {
		t.Fatalf("after variables = %v", afters)
	}
}

func TestPullRequestsPageRESTFallbackPagesByNumber(t *testing.T) {
	t.Parallel()
	var pages []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/pulls" {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		mu.Lock()
		pages = append(pages, r.URL.Query().Get("page"))
		mu.Unlock()
		if r.URL.Query().Get("page") == "2" {
			_, _ = fmt.Fprint(w, `[]`)
			return
		}
		_, _ = fmt.Fprint(w, `[{"number":9,"state":"closed","head":{"sha":"abc1234"},"base":{"ref":"main"},"updated_at":"2026-01-02T00:00:00Z"}]`)
	}))
	defer srv.Close()
	ps := NewPRSource(NewClient("t", srv.URL)).(model.PRPageSource)
	first, err := ps.PullRequestsPage(context.Background(), "o/r", "closed", 1, "")
	if err != nil || !first.HasMore || first.Next != "rest:2" {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, err := ps.PullRequestsPage(context.Background(), "o/r", "closed", 1, first.Next)
	if err != nil || second.HasMore || len(second.PRs) != 0 {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	if strings.Join(pages, ",") != "1,2" {
		t.Fatalf("pages = %v", pages)
	}
}

func TestPullRequestsPageRejectsForeignCursorOnREST(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}))
	defer srv.Close()
	ps := NewPRSource(NewClient("t", srv.URL)).(model.PRPageSource)
	if _, err := ps.PullRequestsPage(context.Background(), "o/r", "open", 5, "Y3Vyc29y"); err == nil {
		t.Fatal("graphql cursor accepted on the REST path")
	}
}

func TestPRCountsMapsOneQuery(t *testing.T) {
	t.Parallel()
	var gql atomic.Int32
	var query atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		query.Store(body.Query)
		gql.Add(1)
		_, _ = fmt.Fprint(w, `{"data":{"repository":{"open":{"totalCount":3},"closed":{"totalCount":185},"all":{"totalCount":188}}}}`)
	}))
	defer srv.Close()
	cs := NewPRSource(NewClient("t", srv.URL)).(model.PRCountSource)
	got, err := cs.PRCounts(context.Background(), "o/r")
	if err != nil || got != (model.PRCounts{Open: 3, Closed: 185, All: 188}) {
		t.Fatalf("counts=%+v err=%v", got, err)
	}
	if q, _ := query.Load().(string); gql.Load() != 1 || !strings.Contains(q, "states: [CLOSED, MERGED]") {
		t.Fatalf("requests=%d query=%q", gql.Load(), q)
	}
}

func TestPRCountsUnavailableWhenGraphQLFails(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}))
	defer srv.Close()
	cs := NewPRSource(NewClient("t", srv.URL)).(model.PRCountSource)
	for range 2 {
		if _, err := cs.PRCounts(context.Background(), "o/r"); err == nil {
			t.Fatal("counts succeeded without GraphQL")
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("requests = %d, want 1 (back-off after the first failure)", hits.Load())
	}
}
