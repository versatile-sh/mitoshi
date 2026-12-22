package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
)

func fakeGH(t *testing.T) (signIn func(token string)) {
	t.Helper()
	bin, conf := t.TempDir(), t.TempDir()
	script := "#!/bin/sh\necho asked >> \"$GH_CONFIG_DIR/asked\"\nread -r token < \"$GH_CONFIG_DIR/token\" && echo \"$token\"\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"MITOSHI_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		t.Setenv(name, "")
	}
	t.Setenv("PATH", bin)
	t.Setenv("GH_CONFIG_DIR", conf)
	at := time.Now()
	return func(token string) {
		at = at.Add(time.Second)
		for name, body := range map[string]string{"token": token + "\n", "hosts.yml": "github.com:\n"} {
			if err := os.WriteFile(filepath.Join(conf, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(filepath.Join(conf, "hosts.yml"), at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func timesAsked(t *testing.T) int {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(os.Getenv("GH_CONFIG_DIR"), "asked"))
	return strings.Count(string(b), "\n")
}

func TestServeStartsAnewWhenAPersonSignsIn(t *testing.T) {
	signIn := fakeGH(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer one":
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		case r.URL.Path == "/user":
			_, _ = io.WriteString(w, `{"login":"octocat"}`)
		default:
			_, _ = io.WriteString(w, `[]`)
		}
	}))
	defer api.Close()
	ctx, cancel := context.WithCancel(context.Background())
	out, errb := &lockedBuf{}, &lockedBuf{}
	done := make(chan int, 1)
	go func() {
		done <- MainServe(ctx, []string{"--addr", "127.0.0.1:0", "--open=false", "--api-url", api.URL}, out, errb)
	}()
	until := func(what string) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); !strings.Contains(out.String(), what); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("no %q in %q, stderr %q", what, out.String(), errb.String())
			}
		}
	}
	until("not signed in")
	signIn("one")
	until("octocat, with the token of the gh CLI")
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var addresses []string
	for line := range strings.Lines(out.String()) {
		if at, ok := strings.CutPrefix(line, "mitoshi listening on "); ok {
			addresses = append(addresses, at)
		}
	}
	if len(addresses) != 2 || addresses[0] != addresses[1] {
		t.Errorf("listened on %q, want the same address twice", addresses)
	}
}

func TestSignInAsksOnlyWhenItCanHelp(t *testing.T) {
	signIn := fakeGH(t)
	var refused atomic.Bool
	s := &signInWatch{held: "one", missing: refused.Load, file: github.AccountsFile(os.Getenv)}
	looks := func(n int) (found bool) {
		for range n {
			found = s.look(context.Background()) || found
		}
		return found
	}
	signIn("two")
	if looks(10) || timesAsked(t) != 0 {
		t.Errorf("a token that works was replaced, or gh was asked %d times", timesAsked(t))
	}
	signIn("one")
	refused.Store(true)
	if looks(10) || timesAsked(t) != signInTries {
		t.Errorf("the refused token was taken again, or gh was asked %d times, want %d", timesAsked(t), signInTries)
	}
	signIn("two")
	if !s.look(context.Background()) || timesAsked(t) != signInTries+1 {
		t.Errorf("the new token was not noticed at once: gh was asked %d times", timesAsked(t))
	}
}
