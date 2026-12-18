package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func seedSession(t *testing.T, server string) string {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir, err := CredentialDir(os.Getenv, os.UserHomeDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveCredential(dir, Credential{Server: server, Login: "alice", Session: "secret-session", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return credentialFile(dir, server)
}

func TestLogoutCallsTheServerAndDeletesTheCredential(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/logout" && r.Method == http.MethodPost {
			gotAuth = r.Header.Get("Authorization")
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}))
	defer srv.Close()
	file := seedSession(t, srv.URL)
	var out, errb bytes.Buffer
	if code := MainLogout(context.Background(), []string{"--server", srv.URL}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if gotAuth != "Bearer secret-session" {
		t.Fatalf("server saw %q", gotAuth)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("credential kept: %v", err)
	}
	if strings.Contains(out.String()+errb.String(), "secret-session") {
		t.Fatal("secret printed")
	}
	if code := MainLogout(context.Background(), []string{"--server", srv.URL}, &out, &errb); code != 0 {
		t.Fatalf("second logout exit %d", code)
	}
}

func TestLogoutStillDeletesWhenTheServerIsGone(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	file := seedSession(t, url)
	srv.Close()
	var out, errb bytes.Buffer
	if code := MainLogout(context.Background(), []string{"--server", url}, &out, &errb); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("credential kept")
	}
}

func TestTokenPrintsTheSavedSessionOnlyOnRequest(t *testing.T) {
	const server = "http://127.0.0.1:7797"
	seedSession(t, server)
	var out, errb bytes.Buffer
	if code := MainToken(context.Background(), []string{"--server", server}, &out, &errb); code != 0 || strings.TrimSpace(out.String()) != "secret-session" {
		t.Fatalf("exit %d out=%q err=%q", code, out.String(), errb.String())
	}
	out.Reset()
	if code := MainToken(context.Background(), []string{"--server", "http://127.0.0.1:1"}, &out, &errb); code != 1 || out.Len() != 0 {
		t.Fatalf("unsigned server: exit %d out=%q", code, out.String())
	}
}
