package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

const contextReply = `{"data":{"repository":{"pullRequest":{"reviewDecision":"CHANGES_REQUESTED","mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED",
"closingIssuesReferences":{"nodes":[{"number":12,"title":"Crash on save","state":"OPEN","url":"https://github.com/o/r/issues/12"}]},
"latestReviews":{"nodes":[{"state":"APPROVED","author":{"login":"amy"}},{"state":"CHANGES_REQUESTED","author":{"login":"bob"}},{"state":"COMMENTED","author":null}]}}}}}`

func contextSource(t *testing.T, reply string, status int, hits *atomic.Int32) *prSource {
	t.Helper()
	return newPRTestSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "closingIssuesReferences") {
			t.Errorf("query = %s", body)
		}
		hits.Add(1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
}

func TestPullRequestContextMapsGraphQL(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	p := contextSource(t, contextReply, 200, &hits)
	got, err := p.PullRequestContext(context.Background(), "o/r", 7)
	if err != nil || !got.Available || got.ReviewDecision != "CHANGES_REQUESTED" || got.MergeState != "BLOCKED" || got.Mergeable != "MERGEABLE" {
		t.Fatalf("got %+v err=%v", got, err)
	}
	if len(got.Closing) != 1 || got.Closing[0].Number != 12 || got.Closing[0].State != "OPEN" {
		t.Fatalf("closing = %+v", got.Closing)
	}
	if len(got.Reviews) != 2 || got.Reviews[1].Author != "bob" || got.Reviews[1].State != "CHANGES_REQUESTED" {
		t.Fatalf("reviews = %+v", got.Reviews)
	}
	if _, err := p.PullRequestContext(context.Background(), "o/r", 7); err != nil || hits.Load() != 1 {
		t.Fatalf("second call must come from the cache: hits=%d err=%v", hits.Load(), err)
	}
}

func TestPullRequestContextUnavailableWhenGraphQLFails(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	p := contextSource(t, `{"message":"nope"}`, 403, &hits)
	got, err := p.PullRequestContext(context.Background(), "o/r", 7)
	if err != nil || got.Available || got.Closing == nil || got.Reviews == nil {
		t.Fatalf("got %+v err=%v", got, err)
	}
	if _, err := p.PullRequestContext(context.Background(), "o/r", 8); err != nil || hits.Load() != 1 {
		t.Fatalf("a failed owner must back off: hits=%d err=%v", hits.Load(), err)
	}
}

func TestPullRequestContextMissingPullRequest(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	p := contextSource(t, `{"data":{"repository":{"pullRequest":null}}}`, 200, &hits)
	if _, err := p.PullRequestContext(context.Background(), "o/r", 9); err == nil {
		t.Fatal("want not found")
	}
}
