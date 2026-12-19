package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDiagProblemOnARateLimitNamesWhenTheWaitEnds(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/runs/o/r/1/1/jobs/2/log", nil)
	before := time.Now()
	DiagProblem(w, r, http.StatusTooManyRequests, "rate_limited", "GitHub rate limit", "limited", 60)
	var p struct {
		RetryAfterS int    `json:"retry_after_s"`
		PausedUntil string `json:"paused_until"`
	}
	if err := json.NewDecoder(w.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	until, err := time.Parse(time.RFC3339, p.PausedUntil)
	if err != nil {
		t.Fatalf("paused_until %q: %v", p.PausedUntil, err)
	}
	if d := until.Sub(before); d < 59*time.Second || d > 62*time.Second {
		t.Fatalf("paused_until is %v after the request, want about 60s", d)
	}
	if w.Header().Get("Retry-After") != "60" {
		t.Fatalf("Retry-After = %q", w.Header().Get("Retry-After"))
	}
}

func TestDiagProblemWithoutARateLimitHasNoPause(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	DiagProblem(w, r, http.StatusNotFound, "not_found", "Job not found", "no such job", 0)
	var p map[string]any
	_ = json.NewDecoder(w.Body).Decode(&p)
	if _, ok := p["paused_until"]; ok {
		t.Fatalf("unexpected paused_until in %v", p)
	}
}
