package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenErrorCarriesLoginHint(t *testing.T) {
	for _, n := range tokenEnvNames {
		t.Setenv(n, "")
	}
	t.Setenv("PATH", t.TempDir())
	_, err := Token(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "gh auth login") {
		t.Fatalf("want a gh auth login hint, got %v", err)
	}
}

func TestOnlyItsOwnTokenIsRefused(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		code := http.StatusNotFound
		if strings.HasPrefix(r.URL.Path, "/repos/acme/") || r.URL.Path == "/user" {
			code = http.StatusUnauthorized
		}
		http.Error(w, `{"message":"no"}`, code)
	}))
	defer srv.Close()
	c := NewClient("own", srv.URL)
	c.tokenFor = func(_ context.Context, owner string) (string, error) {
		return map[string]string{"acme": "of-the-app"}[owner], nil
	}
	for _, step := range []struct {
		path string
		want bool
	}{{"/repos/other/web", false}, {"/repos/acme/web", false}, {"/user", true}} {
		if err := c.GetJSON(context.Background(), step.path, &struct{}{}); err == nil || c.TokenRefused() != step.want {
			t.Errorf("%s: %v, refused %v, want %v", step.path, err, c.TokenRefused(), step.want)
		}
	}
}

func TestTheAccountsOfGHAreWhereItKeepsThem(t *testing.T) {
	t.Setenv("HOME", "/home/octocat")
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"GH_CONFIG_DIR": "/a", "XDG_CONFIG_HOME": "/b"}, "/a/hosts.yml"},
		{map[string]string{"XDG_CONFIG_HOME": "/b"}, "/b/gh/hosts.yml"},
		{nil, "/home/octocat/.config/gh/hosts.yml"},
	} {
		if got := AccountsFile(func(name string) string { return c.env[name] }); filepath.ToSlash(got) != c.want {
			t.Errorf("%v: %s, want %s", c.env, got, c.want)
		}
	}
}
