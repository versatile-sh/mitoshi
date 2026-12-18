package model

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestProblemCodeFor(t *testing.T) {
	t.Parallel()
	tests := map[int]string{
		400: CodeBadRequest, 401: CodeUnauthenticated, 403: CodeForbidden, 404: CodeNotFound, 409: CodeConflict,
		413: CodeBadRequest, 429: CodeRateLimited, 500: CodeInternal, 502: CodeUpstreamUnavailable,
		503: CodeUpstreamUnavailable, 504: CodeUpstreamUnavailable,
	}
	for status, want := range tests {
		if got := ProblemCodeFor(status); got != want {
			t.Errorf("%d: got %s want %s", status, got, want)
		}
	}
}

func TestNewProblemJSONShape(t *testing.T) {
	t.Parallel()
	p := NewProblem(http.StatusNotFound, "", "no such run", "/api/run", "req-1")
	raw, _ := json.Marshal(p)
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"type": "https://mitoshi.versatile.sh/problems/not_found", "title": "Not Found", "status": float64(404),
		"detail": "no such run", "code": "not_found", "instance": "/api/run", "request_id": "req-1",
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s = %v, want %v", k, m[k], v)
		}
	}
	if _, ok := m["retry_after_s"]; ok {
		t.Error("retry_after_s present when zero")
	}
	if got := NewProblem(http.StatusConflict, CodeNotLinked, "", "/", "").Code; got != CodeNotLinked {
		t.Errorf("explicit code lost: %s", got)
	}
}
