package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func fakeServer(secret string) *httptest.Server {
	var mu sync.Mutex
	seen := map[string]bool{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m := hmac.New(sha256.New, []byte(secret))
		m.Write(body)
		if !hmac.Equal([]byte("sha256="+hex.EncodeToString(m.Sum(nil))), []byte(r.Header.Get("X-Hub-Signature-256"))) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		dup := seen[r.Header.Get("X-GitHub-Delivery")]
		seen[r.Header.Get("X-GitHub-Delivery")] = true
		mu.Unlock()
		state := "accepted"
		if dup {
			state = "duplicate"
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": state})
	}))
}

func TestReplayAgainstFakeServer(t *testing.T) {
	t.Parallel()
	srv := fakeServer("s3cret")
	defer srv.Close()
	got := replay(context.Background(), srv.Client(), srv.URL, "testdata", "s3cret", "t1")
	if len(got) != 4 {
		t.Fatalf("outcomes = %d, want 4", len(got))
	}
	for _, o := range got {
		if !o.ok {
			t.Errorf("%s: HTTP %d %q did not match the expectation", o.label, o.code, o.state)
		}
	}
}

func TestReplayFlagsWrongSecret(t *testing.T) {
	t.Parallel()
	srv := fakeServer("other")
	defer srv.Close()
	for _, o := range replay(context.Background(), srv.Client(), srv.URL, "testdata", "s3cret", "t2")[:2] {
		if o.ok || o.code != http.StatusUnauthorized {
			t.Errorf("%s: want a mismatch with 401, got HTTP %d ok=%v", o.label, o.code, o.ok)
		}
	}
}
