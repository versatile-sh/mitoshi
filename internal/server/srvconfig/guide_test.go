package srvconfig

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
)

func TestEveryExampleOfTheProviderGuideLoads(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../docs/AUTH-PROVIDERS.md")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile("(?s)```yaml\n(.*?)```").FindAllStringSubmatch(string(raw), -1) {
		doc := "public_url: https://mitoshi.example.com\norg: acme\nsession_key_env: MITOSHI_SESSION_KEY\n"
		if !strings.HasPrefix(m[1], "github:") {
			doc += "github:\n  client_id: Iv1.abc\n  client_secret_env: MITOSHI_GITHUB_SECRET\n  webhook_secret_env: MITOSHI_WEBHOOK_SECRET\n"
			doc += m[1]
		} else {
			doc += m[1] + "  webhook_secret_env: MITOSHI_WEBHOOK_SECRET\n"
			seen[auth.GitHubProvider] = true
		}
		c, err := LoadConfig(writeFile(t, "server.yaml", doc))
		if err != nil {
			t.Errorf("%v in\n%s", err, m[1])
			continue
		}
		for _, p := range c.Auth.Providers {
			seen[p.Kind] = true
		}
	}
	for _, p := range auth.Presets() {
		if !seen[p.Kind] {
			t.Errorf("the guide has no example of %s", p.Kind)
		}
	}
	if !seen[auth.GitHubProvider] {
		t.Error("the guide has no example of GitHub alone")
	}
}
