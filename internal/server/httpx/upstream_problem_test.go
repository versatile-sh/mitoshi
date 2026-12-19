package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestUpstreamProblemCarriesTheResumeTimeOfAGitHubRateLimit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
	reset := now.Add(10 * time.Minute)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/run", nil)
	UpstreamProblem(func() time.Time { return now }, w, r, &github.RateLimitError{Reset: reset}, "run unavailable")
	var p model.Problem
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusTooManyRequests || p.Code != model.CodeRateLimited || p.PausedUntil != reset.Format(time.RFC3339) || p.RetryAfterS != 600 {
		t.Fatalf("got %d %+v", w.Code, p)
	}
}
