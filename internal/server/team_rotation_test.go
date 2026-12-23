package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github"
)

func TestANewCredentialKeepsWhatWasReadWithTheOneBefore(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var asked []string
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/pulls/7" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		asked = append(asked, r.Header.Get("Authorization"))
		mu.Unlock()
		_, _ = w.Write([]byte(teamPull))
	}))
	t.Cleanup(gh.Close)
	token, bound := "one", 0
	src := &rotating{
		token:  func(context.Context) (string, error) { return token, nil },
		apiURL: gh.URL,
		bind:   func(*github.Client) { bound++ },
	}
	src.outdated("o/r")
	read := func(ctx context.Context, want ...string) {
		t.Helper()
		pr, err := src.PullRequest(ctx, "o/r", 7)
		if err != nil || pr.Number != 7 {
			t.Fatalf("read %+v, %v", pr, err)
		}
		mu.Lock()
		defer mu.Unlock()
		if !slices.Equal(asked, want) {
			t.Fatalf("GitHub was asked by %q, want %q", asked, want)
		}
	}
	held := github.WithHeld(t.Context())
	read(t.Context(), "Bearer one")
	token = "two"
	read(held, "Bearer one")
	src.outdated("o/r")
	read(held, "Bearer one", "Bearer two")
	if bound != 2 {
		t.Errorf("%d clients were bound to the server, want both", bound)
	}
}
