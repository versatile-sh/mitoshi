package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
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

func closedPage(t *testing.T, contexts ...map[string]any) string {
	t.Helper()
	nodes := make([]any, len(contexts))
	for i, c := range contexts {
		nodes[i] = map[string]any{
			"number": 9 - i, "title": "t", "state": "MERGED", "mergedAt": "2026-12-18T09:00:00Z", "url": "https://x", "updatedAt": "2026-12-18T09:00:00Z",
			"headRefName": "f", "headRefOid": "abc1234", "baseRefName": "main",
			"commits": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{"statusCheckRollup": map[string]any{"contexts": c}}}}},
		}
	}
	raw, err := json.Marshal(map[string]any{"data": map[string]any{"r0": map[string]any{"pullRequests": map[string]any{
		"pageInfo": map[string]any{"hasNextPage": false, "endCursor": ""}, "nodes": nodes,
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func counted(states ...any) map[string]any {
	list := []any{}
	for i := 0; i < len(states); i += 2 {
		list = append(list, map[string]any{"state": states[i], "count": states[i+1]})
	}
	return map[string]any{"checkRunCountsByState": list}
}

func namedCheck(name, conclusion string) map[string]any {
	return map[string]any{"__typename": "CheckRun", "name": name, "status": "COMPLETED", "conclusion": conclusion}
}

func answering(t *testing.T, replies ...string) (p model.PRPageSource, asked *[]string) {
	t.Helper()
	asked = &[]string{}
	c := NewClient("t", "https://github.test")
	c.hc.Transport = repliesWith(func(r *http.Request) (int, string) {
		var body struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		*asked = append(*asked, r.URL.Path+" "+body.Query)
		if len(*asked) > len(replies) {
			return http.StatusNotFound, `{"message":"Not Found"}`
		}
		return http.StatusOK, replies[len(*asked)-1]
	})
	return NewPRSource(c).(model.PRPageSource), asked
}

func TestGitHubCountsTheChecksOfClosedPullRequests(t *testing.T) {
	t.Parallel()
	p, asked := answering(t, closedPage(t,
		counted("SUCCESS", 112, "FAILURE", 1, "TIMED_OUT", 1, "ACTION_REQUIRED", 1, "STARTUP_FAILURE", 1, "CANCELLED", 2, "SKIPPED", 3, "STALE", 1, "NEUTRAL", 0),
		counted("SUCCESS", 2, "IN_PROGRESS", 1, "QUEUED", 1, "WAITING", 1, "PENDING", 1),
		nil,
	))
	page, err := p.PullRequestsPage(t.Context(), "o/r", "closed", 100, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 1 || !strings.Contains((*asked)[0], "checkRunCountsByState") || strings.Contains((*asked)[0], "__typename") {
		t.Fatalf("%d requests, want one that asks for no single check: %q", len(*asked), *asked)
	}
	none := []string{}
	for i, want := range []model.CheckRollup{
		{Total: 122, Success: 112, Failure: 4, Cancelled: 2, Skipped: 4, State: model.RollupFailure, RequiredFailing: none},
		{Total: 6, Success: 2, Running: 1, Queued: 3, State: model.RollupRunning, RequiredFailing: none},
		{State: model.RollupNeutral, RequiredFailing: none},
	} {
		if got := page.PRs[i].Checks; !reflect.DeepEqual(got, want) {
			t.Errorf("pull request %d: %+v, want %+v", page.PRs[i].Number, got, want)
		}
	}
}

func TestAClosedPullRequestLeavesOutTheChecksOfTheSampler(t *testing.T) {
	t.Parallel()
	named := map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": []any{
		map[string]any{"__typename": "CheckRun", "name": "test", "status": "COMPLETED", "conclusion": "SUCCESS"},
		map[string]any{"__typename": "CheckRun", "name": samplerPrefix + " · test", "status": "COMPLETED", "conclusion": "NEUTRAL"},
	}}
	p, asked := answering(t, closedPage(t, named), closedPage(t, named))
	for i, ask := range []struct{ repo, state string }{{"o/r", "all"}, {"O/R", "closed"}} {
		page, err := p.PullRequestsPage(t.Context(), ask.repo, ask.state, 100, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(*asked) != i+1 || !strings.Contains((*asked)[i], "__typename") {
			t.Fatalf("%s: %d requests, want one that asks for the names: %q", ask.state, len(*asked), *asked)
		}
		if got := page.PRs[0].Checks; got.Total != 1 || got.Success != 1 {
			t.Errorf("%s: rollup = %+v, want the one check that is not of the sampler", ask.state, got)
		}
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
