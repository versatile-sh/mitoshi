package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const checkRunsBody = `{"total_count":5,"check_runs":[
{"id":11,"name":"test","status":"completed","conclusion":"failure","started_at":"2026-01-01T00:00:00Z","completed_at":"2026-01-01T00:01:30Z","html_url":"https://github.com/o/r/actions/runs/700/job/11","app":{"name":"GitHub Actions","slug":"github-actions"},"output":{"annotations_count":3}},
{"id":12,"name":"lint","status":"completed","conclusion":"success","started_at":"2026-01-01T00:00:00Z","completed_at":"2026-01-01T00:00:10Z","html_url":"https://github.com/o/r/actions/runs/700/job/12","app":{"name":"GitHub Actions"}},
{"id":13,"name":"build","status":"in_progress","started_at":"2026-01-01T00:00:00Z","html_url":"https://github.com/o/r/actions/runs/700/job/13","app":{"name":"GitHub Actions"}},
{"id":14,"name":"deploy","status":"queued","html_url":"https://github.com/o/r/actions/runs/700/job/14","app":{"name":"GitHub Actions"}},
{"id":15,"name":"mitoshi sampler · test","status":"completed","conclusion":"neutral","app":{"name":"versatile"}}
]}`

func prHandler(t *testing.T, protection int) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/pulls" && r.URL.Query().Get("state") == "closed":
			_, _ = w.Write([]byte(`[{"number":8,"title":"old","state":"closed","merged_at":"2026-01-01T00:00:00Z","user":{"login":"bob"},"head":{"ref":"x","sha":"deadbeef1"},"base":{"ref":"main"},"updated_at":"2026-01-02T00:00:00Z","html_url":"u8"}]`))
		case r.URL.Path == "/repos/o/r/pulls":
			_, _ = w.Write([]byte(`[{"number":7,"title":"feat","state":"open","draft":true,"user":{"login":"amy"},"head":{"ref":"feat","sha":"abc1234"},"base":{"ref":"main"},"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-03T00:00:00Z","html_url":"u7"}]`))
		case r.URL.Path == "/repos/o/r/commits/abc1234/check-runs", r.URL.Path == "/repos/o/r/commits/deadbeef1/check-runs":
			_, _ = w.Write([]byte(checkRunsBody))
		case r.URL.Path == "/repos/o/r/branches/main/protection/required_status_checks":
			if protection != http.StatusOK {
				w.WriteHeader(protection)
				_, _ = w.Write([]byte(`{"message":"Branch not protected"}`))
				return
			}
			_, _ = w.Write([]byte(`{"contexts":["lint"],"checks":[{"context":"test"}]}`))
		case r.URL.Path == "/repos/o/r":
			_, _ = w.Write([]byte(`{"default_branch":"trunk"}`))
		default:
			http.NotFound(w, r)
		}
	})
}

func newPRTestSource(t *testing.T, h http.Handler) *prSource {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	p := NewPRSource(NewClient("t", srv.URL)).(*prSource)
	p.now = func() time.Time { return time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC) }
	return p
}

func TestPullRequestsRollupAndRequired(t *testing.T) {
	t.Parallel()
	p := newPRTestSource(t, prHandler(t, http.StatusOK))
	list, err := p.PullRequests(context.Background(), "o/r", "open", 30)
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	pr := list[0]
	if pr.Number != 7 || pr.Author != "amy" || pr.Branch != "feat" || pr.Base != "main" || !pr.Draft || pr.State != model.PRStateOpen || pr.HeadSHA != "abc1234" {
		t.Fatalf("pr = %+v", pr)
	}
	if pr.CreatedAt == nil || pr.ReviewDecision != "" || pr.Mergeable != "" {
		t.Fatalf("created at %v, decision = %q, mergeable = %q: the REST list knows only the first", pr.CreatedAt, pr.ReviewDecision, pr.Mergeable)
	}
	c := pr.Checks
	if c.Total != 4 || c.Failure != 1 || c.Success != 1 || c.Running != 1 || c.Queued != 1 || c.State != model.RollupFailure {
		t.Fatalf("rollup = %+v", c)
	}
	if len(c.RequiredFailing) != 1 || c.RequiredFailing[0] != "test" {
		t.Fatalf("required failing = %v", c.RequiredFailing)
	}
}

func TestPullRequestsMergedStateAndInvalidState(t *testing.T) {
	t.Parallel()
	p := newPRTestSource(t, prHandler(t, http.StatusNotFound))
	list, err := p.PullRequests(context.Background(), "o/r", "closed", 10)
	if err != nil || len(list) != 1 || list[0].State != model.PRStateMerged {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	if len(list[0].Checks.RequiredFailing) != 0 {
		t.Fatalf("required failing without protection: %v", list[0].Checks.RequiredFailing)
	}
	if _, err := p.PullRequests(context.Background(), "o/r", "bogus", 10); err == nil {
		t.Fatal("invalid state accepted")
	}
}

func TestChecksFieldsAndSamplerExcluded(t *testing.T) {
	t.Parallel()
	p := newPRTestSource(t, prHandler(t, http.StatusForbidden))
	checks, err := p.Checks(context.Background(), "o/r", "abc1234", "main")
	if err != nil || len(checks) != 4 {
		t.Fatalf("checks=%d err=%v", len(checks), err)
	}
	test := checks[0]
	if test.ID != 11 || test.RunID != 700 || test.JobID != 11 || test.DurationS != 90 || test.AnnotationsCount != 3 || test.App != "GitHub Actions" || test.Required {
		t.Fatalf("test check = %+v", test)
	}
	if running := checks[2]; running.DurationS != 300 || running.Status != model.StatusInProgress {
		t.Fatalf("running check = %+v", running)
	}
	for _, c := range checks {
		if strings.HasPrefix(c.Name, samplerPrefix) {
			t.Fatalf("sampler check kept: %+v", c)
		}
	}
	if _, err := p.Checks(context.Background(), "o/r", "../etc", "main"); err == nil {
		t.Fatal("invalid sha accepted")
	}
}

func TestRequiredChecksCachedAndPaginated(t *testing.T) {
	t.Parallel()
	var protectionHits, pages atomic.Int32
	var srvURL string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/branches/main/protection/required_status_checks":
			protectionHits.Add(1)
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible"}`))
		case "/repos/o/r/commits/abc1234/check-runs":
			pages.Add(1)
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write([]byte(`{"check_runs":[{"id":2,"name":"b","status":"completed","conclusion":"success"}]}`))
				return
			}
			w.Header().Set("Link", `<`+srvURL+`/repos/o/r/commits/abc1234/check-runs?per_page=100&page=2>; rel="next"`)
			_, _ = w.Write([]byte(`{"check_runs":[{"id":1,"name":"a","status":"completed","conclusion":"success"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	p := NewPRSource(NewClient("t", srv.URL)).(*prSource)
	for range 2 {
		checks, err := p.Checks(context.Background(), "o/r", "abc1234", "main")
		if err != nil || len(checks) != 2 {
			t.Fatalf("checks=%d err=%v", len(checks), err)
		}
	}
	if protectionHits.Load() != 1 {
		t.Fatalf("branch protection read %d times, want 1", protectionHits.Load())
	}
	if pages.Load() != 4 {
		t.Fatalf("check-run pages fetched %d times, want 4", pages.Load())
	}
}

func TestOpenPRCountAndDefaultBranch(t *testing.T) {
	t.Parallel()
	p := newPRTestSource(t, prHandler(t, http.StatusOK))
	n, err := p.OpenPRCount(context.Background(), "o/r")
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	b, err := p.DefaultBranch(context.Background(), "o/r")
	if err != nil || b != "trunk" {
		t.Fatalf("branch=%q err=%v", b, err)
	}
}

func TestPullRequestsPropagatesRateLimit(t *testing.T) {
	t.Parallel()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/o/r/pulls" {
			_, _ = w.Write([]byte(`[{"number":1,"head":{"sha":"abc1234"},"base":{"ref":"main"}}]`))
			return
		}
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"secondary rate limit"}`))
	})
	p := newPRTestSource(t, h)
	_, err := p.PullRequests(context.Background(), "o/r", "open", 5)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v", err)
	}
}
