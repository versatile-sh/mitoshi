package github

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const contextReply = `{"data":{"repository":{"pullRequest":{"reviewDecision":"CHANGES_REQUESTED","mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED",
"body":"## Why\r\nShards are slow.\u0007\n\n- [x] tests","bodyHTML":"<h2>Why</h2><p>Shards are slow.</p>","createdAt":"2026-12-17T10:00:00Z","additions":30,"deletions":9,"changedFiles":4,
"commits":{"totalCount":3},"labels":{"nodes":[{"name":"perf","color":"A2EEEF"},{"name":"  ci   speed ","color":"#zz"},{"name":"","color":"ffffff"}]},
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
	if got.Body != "## Why\nShards are slow.\n\n- [x] tests" || got.BodyTruncated {
		t.Fatalf("body = %q cut=%v", got.Body, got.BodyTruncated)
	}
	if got.BodyHTML != "<h2>Why</h2><p>Shards are slow.</p>" {
		t.Fatalf("body html = %q", got.BodyHTML)
	}
	if got.Commits != 3 || got.Additions != 30 || got.Deletions != 9 || got.ChangedFiles != 4 || got.CreatedAt == nil || got.CreatedAt.Day() != 17 {
		t.Fatalf("size = %+v", got)
	}
	if len(got.Labels) != 2 || got.Labels[0] != (model.PRLabel{Name: "perf", Color: "a2eeef"}) || got.Labels[1] != (model.PRLabel{Name: "ci speed"}) {
		t.Fatalf("labels = %+v", got.Labels)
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
	if err != nil || got.Available || got.Closing == nil || got.Reviews == nil || got.Labels == nil {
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

func TestCleanBodyCutsOnARuneEdge(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", maxBodyBytes-1) + "é tail"
	got, cut := cleanBody(long)
	if !cut || len(got) > maxBodyBytes || !utf8.ValidString(got) {
		t.Fatalf("cut=%v len=%d valid=%v", cut, len(got), utf8.ValidString(got))
	}
	if got, cut := cleanBody("  keep\ttabs\nand lines\x1b[31m  "); cut || got != "keep\ttabs\nand lines[31m" {
		t.Fatalf("got %q", got)
	}
}

func TestCleanLabelsCapsTheList(t *testing.T) {
	t.Parallel()
	in := make([]model.PRLabel, 30)
	for i := range in {
		in[i] = model.PRLabel{Name: strings.Repeat("x", 200), Color: "00FF00"}
	}
	out := cleanLabels(in)
	if len(out) != maxLabels || len(out[0].Name) != maxLabelBytes || out[0].Color != "00ff00" {
		t.Fatalf("got %d labels, first %d bytes %q", len(out), len(out[0].Name), out[0].Color)
	}
}

func TestBoundedHTMLDropsOversizedBodies(t *testing.T) {
	if got := boundedHTML("<p>ok</p>"); got != "<p>ok</p>" {
		t.Fatalf("small = %q", got)
	}
	if got := boundedHTML(strings.Repeat("a", maxBodyHTMLBytes+1)); got != "" {
		t.Fatalf("oversized kept %d bytes", len(got))
	}
	if got := boundedHTML("\xff<p>"); got != "" {
		t.Fatalf("invalid utf-8 kept %q", got)
	}
}
