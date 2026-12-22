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
	"testing"
	"time"
)

func readsOf(t *testing.T, h http.HandlerFunc) *DiagSource {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil)
}

func TestRunsSinceStopsAtItsLimitAndSaysHowFarItReached(t *testing.T) {
	t.Parallel()
	newest := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	calls := 0
	d := readsOf(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		q := r.URL.Query()
		if q.Get("created") != ">=2026-12-01T00:00:00Z" || q.Get("per_page") != "100" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		page := 1
		_, _ = fmt.Sscan(q.Get("page"), &page)
		w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?per_page=100&created=%s&page=%d>; rel="next"`, r.Host, r.URL.Path, "%3E%3D2026-12-01T00:00:00Z", page+1))
		var runs []string
		for i := range 100 {
			at := newest.Add(-time.Duration((page-1)*99+i) * time.Hour)
			runs = append(runs, fmt.Sprintf(`{"id":%d,"name":"CI","status":"completed","conclusion":"success","created_at":%q,"updated_at":%q,"run_attempt":1}`, 100000-(page-1)*99-i, at.Format(time.RFC3339), at.Add(time.Minute).Format(time.RFC3339)))
		}
		_, _ = fmt.Fprintf(w, `{"total_count":450,"workflow_runs":[%s]}`, strings.Join(runs, ","))
	})
	h, err := d.RunsSince(context.Background(), "o/r", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 150)
	if err != nil || calls != 2 || len(h.Runs) != 199 || h.Total != 450 {
		t.Fatalf("%d runs of %d in %d calls, %v", len(h.Runs), h.Total, calls, err)
	}
	if want := newest.Add(-198 * time.Hour); !h.From.Equal(want) || h.Runs[0].Repo != "o/r" || h.Runs[0].CompletedAt == nil {
		t.Errorf("from = %v, want %v", h.From, want)
	}
}

func TestAShortHistoryIsWhole(t *testing.T) {
	t.Parallel()
	d := readsOf(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"total_count":1,"workflow_runs":[{"id":1,"created_at":"2026-12-02T00:00:00Z","status":"queued"}]}`))
	})
	if h, err := d.RunsSince(context.Background(), "o/r", time.Now(), 500); err != nil || !h.From.IsZero() || len(h.Runs) != 1 {
		t.Errorf("history = %+v, %v", h, err)
	}
	if _, err := d.RunsSince(context.Background(), "not-a-repository", time.Now(), 5); err == nil {
		t.Error("a bad repository was accepted")
	}
}

func TestRunsOnCountsOneDay(t *testing.T) {
	t.Parallel()
	d := readsOf(t, func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query(); q.Get("created") != "2026-12-03T00:00:00Z..2026-12-03T23:59:59Z" || q.Get("per_page") != "1" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"total_count":87,"workflow_runs":[]}`))
	})
	if n, err := d.RunsOn(context.Background(), "o/r", time.Date(2026, 12, 3, 15, 0, 0, 0, time.UTC)); err != nil || n != 87 {
		t.Errorf("runs = %d, %v", n, err)
	}
}

func TestCachesReadTheUsageTheListAndTheLimit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		limit string
		want  int64
		known bool
	}{
		"limit readable": {`{"max_cache_size_gb":25}`, 25 << 30, true},
		"limit refused":  {"", 10 << 30, false},
	} {
		d := readsOf(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/o/r/actions/cache/usage":
				_, _ = w.Write([]byte(`{"full_name":"o/r","active_caches_size_in_bytes":3000,"active_caches_count":2}`))
			case "/repos/o/r/actions/caches":
				_, _ = w.Write([]byte(`{"total_count":2,"actions_caches":[{"id":1,"ref":"refs/heads/main","key":"k-1","last_accessed_at":"2026-12-20T00:00:00.5Z","created_at":"2026-12-19T00:00:00Z","size_in_bytes":2000},{"id":2,"ref":"refs/pull/3/merge","key":"k-2","last_accessed_at":"2026-12-20T00:00:00Z","created_at":"2026-12-19T00:00:00Z","size_in_bytes":1000}]}`))
			case "/repos/o/r/actions/cache/storage-limit":
				if c.limit == "" {
					http.Error(w, `{"message":"Must have admin rights"}`, http.StatusForbidden)
					return
				}
				_, _ = w.Write([]byte(c.limit))
			default:
				http.NotFound(w, r)
			}
		})
		s, err := d.Caches(context.Background(), "o/r")
		if err != nil || s.LimitBytes != c.want || s.LimitKnown != c.known || !s.Whole || len(s.Entries) != 2 || s.SizeBytes != 3000 {
			t.Errorf("%s: %+v, %v", name, s, err)
		}
	}
}

func TestStorageThatMayNotBeReadCarriesTheStatus(t *testing.T) {
	t.Parallel()
	d := readsOf(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"Resource not accessible by integration"}`, http.StatusForbidden)
	})
	var api *APIError
	if _, err := d.Caches(context.Background(), "o/r"); !errors.As(err, &api) || api.Status != http.StatusForbidden {
		t.Errorf("caches: %v", err)
	}
	if _, err := d.Artifacts(context.Background(), "o/r"); !errors.As(err, &api) || api.Status != http.StatusForbidden {
		t.Errorf("artifacts: %v", err)
	}
}

func TestArtifactsStopAfterThreePages(t *testing.T) {
	t.Parallel()
	calls := 0
	d := readsOf(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?page=%d>; rel="next"`, r.Host, r.URL.Path, calls+1))
		_, _ = fmt.Fprintf(w, `{"total_count":900,"artifacts":[{"id":%d,"name":"report","size_in_bytes":10,"expired":false,"created_at":"2026-12-19T00:00:00Z","expires_at":"2026-12-26T00:00:00Z","workflow_run":{"id":7,"head_branch":"main"}},{"id":0,"name":"broken"}]}`, calls)
	})
	s, err := d.Artifacts(context.Background(), "o/r")
	if err != nil || calls != 3 || len(s.Entries) != 3 || s.Whole || s.Count != 900 || s.Entries[0].RunID != 7 {
		t.Errorf("%d calls, %+v, %v", calls, s, err)
	}
}

func factsServer(t *testing.T, pages ...string) (*DiagSource, *[]map[string]any) {
	t.Helper()
	asked := &[]map[string]any{}
	return readsOf(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var q struct {
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &q)
		*asked = append(*asked, q.Variables)
		_, _ = w.Write([]byte(pages[min(len(*asked), len(pages))-1]))
	}), asked
}

const pullNode = `{"number":%d,"title":"t","url":"https://github.com/o/r/pull/1","baseRefName":"main","headRefName":"h","createdAt":"2026-12-10T00:00:00Z","mergedAt":%q,"updatedAt":%q,"author":null,"mergeCommit":{"oid":"abc"},"commits":{"nodes":[{"commit":{"authoredDate":"2026-12-09T00:00:00Z"}}]},"files":{"totalCount":2,"nodes":[{"path":"README.md"}]}}`

func TestDeliveryFactsFollowEachListAsFarAsItGoes(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	d, asked := factsServer(t,
		`{"data":{"repository":{"defaultBranchRef":{"name":"trunk"},"pullRequests":{"pageInfo":{"hasNextPage":true,"endCursor":"P1"},"nodes":[`+fmt.Sprintf(pullNode, 1, "2026-12-11T00:00:00Z", "2026-12-20T00:00:00Z")+`]},"deployments":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[{"databaseId":5,"environment":"production","commitOid":"abc","createdAt":"2026-12-12T00:00:00Z","ref":{"name":"main"},"latestStatus":{"logUrl":"","environmentUrl":"https://example.com"},"statuses":{"nodes":[{"state":"SUCCESS","createdAt":"2026-12-12T00:05:00Z"},{"state":"IN_PROGRESS","createdAt":"2026-12-12T00:01:00Z"}]}}]}}}}`,
		`{"data":{"repository":{"defaultBranchRef":{"name":"trunk"},"pullRequests":{"pageInfo":{"hasNextPage":true,"endCursor":"P2"},"nodes":[`+fmt.Sprintf(pullNode, 2, "2026-12-13T00:00:00Z", "2026-12-14T00:00:00Z")+`,`+fmt.Sprintf(pullNode, 3, "2026-12-01T00:00:00Z", "2026-12-13T00:00:00Z")+`,`+fmt.Sprintf(pullNode, 4, "2026-12-01T00:00:00Z", "2026-12-02T00:00:00Z")+`]}}}}`,
	)
	f, err := d.DeliveryFacts(context.Background(), "o/r", since)
	if err != nil || len(*asked) != 2 || f.DefaultBranch != "trunk" {
		t.Fatalf("facts = %+v, %v after %d queries", f, err, len(*asked))
	}
	if second := (*asked)[1]; second["withDeploys"] != false || second["pulls"] != "P1" {
		t.Errorf("second query = %v", second)
	}
	if len(f.Pulls) != 2 || f.Pulls[0].Number != 2 || f.Pulls[1].FileCount != 2 || f.Pulls[1].FirstCommitAt == nil || !f.PullsFrom.IsZero() {
		t.Errorf("pulls = %+v", f.Pulls)
	}
	if len(f.Deployments) != 1 || f.Deployments[0].States[1].State != "success" || f.Deployments[0].URL != "https://example.com" || f.DeploymentsUnread {
		t.Errorf("deployments = %+v", f.Deployments)
	}
}

func TestDeliveryFactsStopAfterThreePagesAndSayFromWhen(t *testing.T) {
	t.Parallel()
	d, asked := factsServer(t, `{"data":{"repository":{"defaultBranchRef":{"name":"main"},"pullRequests":{"pageInfo":{"hasNextPage":true,"endCursor":"P"},"nodes":[`+fmt.Sprintf(pullNode, 1, "2026-12-11T00:00:00Z", "2026-12-20T00:00:00Z")+`]},"deployments":null}},"errors":[{"type":"FORBIDDEN","message":"no","path":["repository","deployments"]}]}`)
	f, err := d.DeliveryFacts(context.Background(), "o/r", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(*asked) != maxFactPages || !f.PullsFrom.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) || !f.DeploymentsUnread {
		t.Errorf("facts = %+v, %v after %d queries", f, err, len(*asked))
	}
	gone, _ := factsServer(t, `{"data":{"repository":null}}`)
	var api *APIError
	if _, err := gone.DeliveryFacts(context.Background(), "o/r", time.Now()); !errors.As(err, &api) || api.Status != 404 {
		t.Errorf("a repository that is gone: %v", err)
	}
}
