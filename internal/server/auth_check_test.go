package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthCheckCommand(t *testing.T) {
	key, _ := testKeys(t)
	keys := []any{jwk("one", &key.PublicKey)}
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_services/token/.well-known/jwks" {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
		} else if keys != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
		} else {
			http.Error(w, "away", http.StatusBadGateway)
		}
	}))
	t.Cleanup(gh.Close)
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Setenv("CHECK_WEBHOOK", "w")
	t.Setenv("CHECK_CLIENT", "test-value-of-github")
	t.Setenv("CHECK_SESSION", strings.Repeat("k", 32))
	const base = `{"listen": "127.0.0.1:0", "public_url": "https://m.example.org", "repos": ["acme/*"], "session_key_env": "CHECK_SESSION",
	  "github": {"api_url": %q, "client_id": "c", "client_secret_env": "CHECK_CLIENT", "webhook_secret_env": "CHECK_WEBHOOK"}%s}`
	run := func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := MainAuth(context.Background(), args, &out, &errs)
		return code, out.String(), errs.String()
	}
	plain := write("github.json", fmt.Sprintf(base, gh.URL, ""))
	if code, out, errs := run("check", "--config", plain); code != 0 || !strings.Contains(out, "result: ready") || !strings.Contains(out, "https://m.example.org/auth/callback") {
		t.Fatalf("GitHub alone: exit %d\n%s%s", code, out, errs)
	} else if want := "Tokens of jobs (jobs) " + gh.URL + "/_services/token\n  ok       keys       it publishes 1 key\n  Guide: "; !strings.Contains(out, want) {
		t.Errorf("without who signs the tokens of jobs:\n%s", out)
	}
	for found, broken := range map[string][]any{"jwks status 502": nil, "it publishes no key that Mitoshi accepts": {}} {
		had := keys
		keys = broken
		if code, out, _ := run("check", "--config", plain); code != 1 || !strings.Contains(out, "result: 1 of 2 to fix") || !strings.Contains(out, "  fail     keys       "+found) {
			t.Errorf("keys of jobs, %s: exit %d\n%s", found, code, out)
		}
		keys = had
	}
	okta := write("okta.json", fmt.Sprintf(base, gh.URL, `, "auth": {"providers": [{"kind": "github"},
	  {"kind": "okta", "issuer": "https://127.0.0.1:1", "client_id": "c", "client_secret_env": "CHECK_MISSING"}],
	  "bindings": [{"provider": "github", "github_org": "acme", "role": "viewer"}]}`))
	code, out, _ := run("check", "--config", okta)
	if code != 1 || !strings.Contains(out, "result: 1 of 3 to fix") || !strings.Contains(out, "CHECK_MISSING is empty") || !strings.Contains(out, "AUTH-PROVIDERS.md#okta") {
		t.Fatalf("a broken provider: exit %d\n%s", code, out)
	}
	if strings.Contains(out, "test-value-of-github") {
		t.Fatal("the secret of GitHub was printed")
	}
	code, out, _ = run("check", "--config", okta, "--provider", "github", "--json")
	var doc struct {
		OK        bool
		Providers []struct{ ID string }
		Jobs      *struct{ Issuer string }
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 || !doc.OK || len(doc.Providers) != 1 || doc.Providers[0].ID != "github" || doc.Jobs != nil {
		t.Fatalf("one provider as JSON: exit %d, %v\n%s", code, err, out)
	}
	for _, args := range [][]string{{"check"}, {"--config", plain}, {"check", "--config", okta, "--provider", "nobody"}, {"check", "--config", filepath.Join(dir, "none.json")}} {
		if code, out, errs := run(args...); code != 2 || out != "" || errs == "" {
			t.Errorf("%v: exit %d, %q %q", args, code, out, errs)
		}
	}
}
