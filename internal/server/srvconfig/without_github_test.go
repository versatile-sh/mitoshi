package srvconfig

import (
	"fmt"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func openDoc(github, repos, binding string) string {
	return fmt.Sprintf(`{
  "public_url": "https://m.example.org", "repos": [%s], "session_key_env": "MITOSHI_SESSION_KEY",
  "github": {"client_id": "Iv1.a", "client_secret_env": "MITOSHI_CLIENT_SECRET", "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET"%s},
  "auth": {
    "providers": [{"kind": "okta", "tenant": "acme.okta.com", "client_id": "c", "client_secret_env": "OKTA_SECRET"}],
    "bindings": [{"provider": "okta", "group": "platform", "role": "admin"}, {"provider": "okta", "group": "testers", %s}]
  }}`, repos, github, binding)
}

func TestARepositoryIsOpenedOnlyWhereTheAppReadsIt(t *testing.T) {
	t.Parallel()
	const app = `, "app_id": 7, "installation_id": 9, "private_key_file": "/etc/mitoshi/app.pem"`
	const open = `"role": "viewer", "repos": ["acme/site", "Acme/API"], "without_github": true`
	tests := []struct {
		name, github, repos, binding, want string
	}{
		{"an owner that is served", app, `"acme/*"`, open, ""},
		{"named repositories that are served", app, `"acme/site", "acme/api"`, open, ""},
		{"an auditor needs no App", "", `"acme/*"`, `"role": "auditor", "without_github": true`, ""},
		{"no App", "", `"acme/*"`, open, "binding 2: without_github reads the repositories with the GitHub App; set github.app_id"},
		{"a repository that is not served", app, `"acme/site"`, open, "binding 2: Acme/API is not in repos"},
		{"a whole owner", app, `"acme/*"`, `"role": "viewer", "repos": ["acme/*"], "without_github": true`, `"acme/*" is not owner/name`},
		{"a word in place of true", app, `"acme/*"`, `"role": "viewer", "repos": ["acme/site"], "without_github": "yes"`, "without_github"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := ParseConfig(strings.NewReader(openDoc(tc.github, tc.repos, tc.binding)))
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("refused: %v", err)
			case tc.want == "" && !c.Auth.Bindings[1].WithoutGitHub:
				t.Fatalf("bindings = %+v", c.Auth.Bindings)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestEveryOpenedProblemOfAStoredListIsNamed(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(strings.NewReader(openDoc(`, "app_id": 7, "installation_id": 9, "private_key_file": "/etc/mitoshi/app.pem"`, `"acme/site"`, `"role": "viewer"`)))
	if err != nil {
		t.Fatal(err)
	}
	bad := c.OpenedProblems([]rbac.Binding{
		{Provider: "okta", Group: "a", Role: "viewer", Repos: rbac.GlobList{"other/*"}},
		{Provider: "okta", Group: "b", Role: "viewer", Repos: rbac.GlobList{"acme/site", "acme/api"}, WithoutGitHub: true},
		{Provider: "okta", Group: "c", Role: "viewer", Repos: rbac.GlobList{"other/x"}, WithoutGitHub: true},
	})
	if len(bad) != 2 || !strings.HasPrefix(bad[0].Error(), "binding 2: acme/api ") || !strings.HasPrefix(bad[1].Error(), "binding 3: other/x ") {
		t.Fatalf("problems = %v", bad)
	}
}
