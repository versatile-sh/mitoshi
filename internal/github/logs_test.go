package github

import (
	"bytes"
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

type nopSource struct{ model.Source }

func newDiag(t *testing.T, h http.Handler) (*DiagSource, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return NewDiagSource(nopSource{}, NewClient("tok", srv.URL), nil), srv
}

func TestJobLogFollowsRedirectWithoutLeakingToken(t *testing.T) {
	t.Parallel()
	var blobAuth atomic.Value
	blob := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		blobAuth.Store(r.Header.Get("Authorization"))
		_, _ = w.Write([]byte("2026-12-01T10:00:00.0000000Z hello\n"))
	}))
	defer blob.Close()
	var apiAuth atomic.Value
	d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/actions/jobs/42/logs" {
			http.NotFound(w, r)
			return
		}
		apiAuth.Store(r.Header.Get("Authorization"))
		http.Redirect(w, r, strings.Replace(blob.URL, "127.0.0.1", "localhost", 1)+"/logs/42", http.StatusFound)
	}))
	l, err := d.JobLog(context.Background(), "o/r", 42, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(l.Text, "hello") || l.Truncated || l.SkippedLines != 0 {
		t.Errorf("log = %+v", l)
	}
	if apiAuth.Load() != "Bearer tok" {
		t.Errorf("api auth = %v", apiAuth.Load())
	}
	if got, _ := blobAuth.Load().(string); got != "" {
		t.Errorf("token leaked to the blob host: %q", got)
	}
}

func TestJobLogCachesCompletedJobs(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("line\n"))
	}))
	for i := 0; i < 3; i++ {
		if _, err := d.JobLog(context.Background(), "o/r", 7, true); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}
	if _, err := d.JobLog(context.Background(), "o/r", 8, true); err != nil || calls.Load() != 2 {
		t.Fatalf("another job: err %v calls %d", err, calls.Load())
	}
}

func TestJobLogRunningJobIsNotReadyAndNeverCached(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("partial\n"))
	}))
	if _, err := d.JobLog(context.Background(), "o/r", 9, false); !errors.Is(err, model.ErrLogNotReady) {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("a running job must not hit GitHub")
	}
	if _, err := d.JobLog(context.Background(), "o/r", 9, true); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestJobLogErrorMapping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status int
		want   error
	}{
		{http.StatusNotFound, model.ErrLogGone},
		{http.StatusGone, model.ErrLogGone},
		{http.StatusConflict, model.ErrLogNotReady},
	}
	for _, tc := range tests {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			t.Parallel()
			d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, `{"message":"x"}`, tc.status)
			}))
			if _, err := d.JobLog(context.Background(), "o/r", 1, true); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestJobLogRateLimitIsPropagated(t *testing.T) {
	t.Parallel()
	d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		http.Error(w, `{"message":"secondary rate limit"}`, http.StatusForbidden)
	}))
	_, err := d.JobLog(context.Background(), "o/r", 1, true)
	var rl *RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v", err)
	}
}

func TestJobLogRejectsBadRepo(t *testing.T) {
	t.Parallel()
	d, _ := newDiag(t, http.NotFoundHandler())
	if _, err := d.JobLog(context.Background(), "no-slash", 1, true); err == nil {
		t.Fatal("want an error")
	}
}

func TestReadTailKeepsTheEndAndCountsSkippedLines(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	for i := 1; i <= 1000; i++ {
		b.WriteString("line-")
		b.WriteString(strings.Repeat("x", 90))
		b.WriteString("\n")
	}
	b.WriteString("the end\n")
	total := strings.Count(b.String(), "\n")
	l, err := readTail(&b, 10_000)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Truncated || len(l.Text) > 10_000 || !strings.HasSuffix(l.Text, "the end\n") {
		t.Fatalf("tail = %d bytes truncated %v", len(l.Text), l.Truncated)
	}
	if !strings.HasPrefix(l.Text, "line-") {
		t.Errorf("tail does not start at a line: %q", l.Text[:20])
	}
	if got := strings.Count(l.Text, "\n") + l.SkippedLines; got != total {
		t.Errorf("kept %d + skipped %d lines = %d, want %d", strings.Count(l.Text, "\n"), l.SkippedLines, got, total)
	}
}

func TestReadTailSmallInputIsUntouched(t *testing.T) {
	t.Parallel()
	l, err := readTail(strings.NewReader("a\nb\n"), 1000)
	if err != nil || l.Text != "a\nb\n" || l.Truncated || l.SkippedLines != 0 {
		t.Fatalf("tail = %+v err %v", l, err)
	}
}

func TestLogCacheEvictsOldestWithinBudget(t *testing.T) {
	t.Parallel()
	c := newLogCache()
	big := model.JobLog{Text: strings.Repeat("x", logCacheBudget/2)}
	c.put("a", big)
	c.put("b", big)
	c.put("c", big)
	if _, ok := c.get("a"); ok {
		t.Error("oldest entry must be evicted")
	}
	if _, ok := c.get("b"); !ok {
		t.Error("middle entry must stay")
	}
	if _, ok := c.get("c"); !ok {
		t.Error("newest entry must stay")
	}
}

func TestAnnotationsMapLevelsAndCapText(t *testing.T) {
	t.Parallel()
	d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/check-runs/5/annotations" {
			http.NotFound(w, r)
			return
		}
		long := strings.Repeat("m", 5000)
		_, _ = w.Write([]byte(`[{"path":"a.go","start_line":3,"end_line":4,"annotation_level":"failure","title":"T","message":"` + long + `"},{"path":".github","start_line":1,"end_line":1,"annotation_level":"weird","title":"","message":"n"}]`))
	}))
	got, err := d.Annotations(context.Background(), "o/r", 5)
	if err != nil || len(got) != 2 {
		t.Fatalf("annotations = %+v err %v", got, err)
	}
	if got[0].Level != "failure" || got[0].Path != "a.go" || got[0].StartLine != 3 || got[0].JobID != 5 || len(got[0].Message) != maxAnnotationLen {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Level != "notice" {
		t.Errorf("unknown level = %q", got[1].Level)
	}
}

func TestCheckSuites(t *testing.T) {
	t.Parallel()
	d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/commits/abc1234/check-suites" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"check_suites":[{"id":7,"status":"queued","created_at":"2026-12-01T10:00:00Z","latest_check_runs_count":0,"app":{"slug":"github-actions"}}]}`))
	}))
	got, err := d.CheckSuites(context.Background(), "o/r", "abc1234")
	if err != nil || len(got) != 1 || got[0].App != "github-actions" || got[0].RunCount != 0 || got[0].Status != "queued" || !got[0].CreatedAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("suites = %+v err %v", got, err)
	}
	if _, err := d.CheckSuites(context.Background(), "o/r", "../etc"); err == nil {
		t.Fatal("sha must be validated")
	}
}

func TestRunArtifactsListsMetadataOnly(t *testing.T) {
	t.Parallel()
	d, _ := newDiag(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/actions/runs/7/artifacts" || r.URL.Query().Get("per_page") != "100" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"total_count":150,"artifacts":[{"id":1,"name":"dist","size_in_bytes":2048,"expired":false,"created_at":"2026-12-01T10:00:00Z","expires_at":"2027-03-01T10:00:00Z","archive_download_url":"https://x/zip"},{"id":2,"name":"old","size_in_bytes":9,"expired":true}]}`))
	}))
	got, more, err := d.RunArtifacts(context.Background(), "o/r", 7)
	if err != nil || len(got) != 2 || !more {
		t.Fatalf("artifacts = %+v more=%v err=%v", got, more, err)
	}
	if got[0].Name != "dist" || got[0].SizeBytes != 2048 || got[0].ExpiresAt == nil || got[0].Expired || !got[1].Expired || got[1].CreatedAt != nil {
		t.Errorf("mapped = %+v", got)
	}
}
