package server

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

func explainCfg(t *testing.T, extra string) srvconfig.Config {
	t.Helper()
	cfg, err := srvconfig.ParseConfig(strings.NewReader(strings.Replace(simpleConfigJSON, "%s", extra, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func ghAnswer(read, checked bool) GitHubReadFunc {
	return func(context.Context, string, string) (bool, bool, string) {
		return read, checked, "test answer"
	}
}

func TestExplainAccessSimpleMode(t *testing.T) {
	t.Parallel()
	cfg := explainCfg(t, `, "access": {"admins": ["alice"]}`)
	cases := []struct {
		name  string
		user  string
		repo  string
		gh    GitHubReadFunc
		allow bool
		want  string
	}{
		{"member with github access", "bob", "acme/web", ghAnswer(true, true), true, "read_runs: allow (rule binding-viewer"},
		{"no github access", "bob", "acme/web", ghAnswer(false, true), false, "github read: deny"},
		{"github not checked", "bob", "acme/web", ghAnswer(false, false), true, "github read: not checked"},
		{"repo outside the org", "bob", "other/tool", ghAnswer(true, true), false, "repos allowlist: deny"},
		{"admin", "Alice", "acme/web", ghAnswer(true, true), true, "access.admins"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ex, err := ExplainAccess(context.Background(), cfg, c.user, c.repo, c.gh)
			if err != nil {
				t.Fatal(err)
			}
			if ex.Allow != c.allow || !strings.Contains(strings.Join(ex.Steps, "\n"), c.want) {
				t.Fatalf("allow=%v steps:\n%s", ex.Allow, strings.Join(ex.Steps, "\n"))
			}
		})
	}
}

func TestExplainAccessDefaultRoleNoneDenies(t *testing.T) {
	t.Parallel()
	cfg := explainCfg(t, `, "access": {"default_role": "none"}`)
	ex, err := ExplainAccess(context.Background(), cfg, "bob", "acme/web", ghAnswer(true, true))
	if err != nil || ex.Allow || !strings.Contains(strings.Join(ex.Steps, "\n"), "default-deny") {
		t.Fatalf("%v allow=%v\n%s", err, ex.Allow, strings.Join(ex.Steps, "\n"))
	}
}

func TestExplainAccessRejectsBadRepo(t *testing.T) {
	t.Parallel()
	if _, err := ExplainAccess(context.Background(), explainCfg(t, ""), "bob", "nope", ghAnswer(true, true)); err == nil {
		t.Fatal("bad repo accepted")
	}
}

func TestMainAccessBeforeSetupPointsToSetup(t *testing.T) {
	t.Parallel()
	cfg := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(cfg, []byte("public_url: https://m.example.org\norg: acme\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	got := MainAccess(context.Background(), []string{"explain", "--config", cfg, "--user", "alice", "--repo", "acme/api"}, &out, &errOut)
	if got != 2 || !strings.Contains(errOut.String(), "server --config "+cfg+" --setup` first") {
		t.Fatalf("exit %d: %s", got, errOut.String())
	}
}

func TestExplainAccessNamesWhoReadsWithoutGitHub(t *testing.T) {
	t.Parallel()
	cfg := explainCfg(t, `, "repos": ["acme/web", "acme/api"], "auth": {
    "providers": [{"kind": "github"}, {"kind": "okta", "tenant": "acme.okta.com", "client_id": "c", "client_secret_env": "OKTA_SECRET"}],
    "bindings": [{"provider": "github", "github_org": "acme", "role": "viewer"},
      {"provider": "okta", "group": "testers", "role": "viewer", "repos": ["acme/web"]}]}`)
	cfg.Auth.Bindings[1].WithoutGitHub = true
	const opened = "binding 2 also opens acme/web, read only, to people of okta who have no GitHub account (group=testers)"
	for repo, want := range map[string]bool{"acme/web": true, "acme/api": false} {
		ex, err := ExplainAccess(context.Background(), cfg, "bob", repo, ghAnswer(true, true))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(strings.Join(ex.Steps, "\n"), opened); got != want {
			t.Errorf("%s: %s", repo, strings.Join(ex.Steps, "\n"))
		}
	}
}
