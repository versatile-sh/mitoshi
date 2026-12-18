package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPostDoesNotFollowRedirectsWithTheKey(t *testing.T) {
	t.Parallel()
	var leaked atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "" {
			leaked.Store(true)
		}
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	c := &Client{
		Provider: "t", HTTP: origin.Client(), Base: origin.URL,
		Headers: map[string]string{"X-Api-Key": "secret"}, Scrub: func(s string) string { return s },
	}
	_, err := c.Post(context.Background(), "/v1", map[string]string{}, nil)
	var pe *Error
	if !errors.As(err, &pe) || pe.Kind != ErrProtocol {
		t.Fatalf("err = %v, want a protocol error", err)
	}
	if leaked.Load() {
		t.Fatal("the key reached the redirect target")
	}
}
