package github

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheWebAddressOfAGitHubFollowsFromItsAPI(t *testing.T) {
	t.Parallel()
	for api, want := range map[string]string{
		"":                                        "https://github.com",
		"https://api.github.com":                  "https://github.com",
		"https://API.github.com/":                 "https://github.com",
		"https://api.acme.ghe.com":                "https://acme.ghe.com",
		"https://api.acme.ghe.com/":               "https://acme.ghe.com",
		"https://github.example.com/api/v3":       "https://github.example.com",
		"https://github.example.com:8443/api/v3/": "https://github.example.com:8443",
		"https://api.github.com.example.org":      "https://api.github.com.example.org",
		"https://api.ghe.com":                     "https://api.ghe.com",
	} {
		if got := WebOf(api); got != want {
			t.Errorf("%q: %s, want %s", api, got, want)
		}
	}
}

func TestAJobAsksTheGitHubItRunsOn(t *testing.T) {
	t.Parallel()
	const own = "https://github.example.com/api/v3"
	job := func(string) string { return own }
	laptop := func(string) string { return "" }
	for _, c := range []struct {
		given  string
		getenv func(string) string
		want   string
	}{
		{"", job, own}, {"https://api.acme.ghe.com", job, "https://api.acme.ghe.com"}, {"", laptop, ""}, {own, laptop, own},
	} {
		if got := APIURL(c.given, c.getenv); got != c.want {
			t.Errorf("given %q: %q, want %q", c.given, got, c.want)
		}
	}
}

func TestEachGitHubGetsItsOwnTokenOfTheCLI(t *testing.T) {
	bin := t.TempDir()
	keyring := "#!/bin/sh\ncase \"$*\" in\n" +
		"'auth token --hostname github.com') echo of-github-com ;;\n" +
		"'auth token --hostname github.example.com') echo of-the-company ;;\n" +
		"*) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(keyring), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range append([]string{"PATH"}, tokenEnvNames...) {
		t.Setenv(name, "")
	}
	t.Setenv("PATH", bin)
	for api, want := range map[string]string{
		"":                                       "of-github-com",
		"https://api.github.com":                 "of-github-com",
		"https://github.example.com/api/v3":      "of-the-company",
		"https://github.example.com:8443/api/v3": "of-the-company",
		"https://other.example.org/api/v3":       "",
	} {
		token, source, err := TokenSource(t.Context(), api)
		if token != want || (err == nil) != (want != "") || (source == SourceGH) != (want != "") {
			t.Errorf("%q: %q from %q, %v, want %q", api, token, source, err, want)
		}
		if err != nil && !strings.Contains(err.Error(), "gh auth login") {
			t.Errorf("%q: %v does not say how to sign in", api, err)
		}
	}
	t.Setenv("GITHUB_TOKEN", "of-the-job")
	if token, source, err := TokenSource(t.Context(), "https://other.example.org/api/v3"); token != "of-the-job" || source != "GITHUB_TOKEN" || err != nil {
		t.Errorf("%q from %q, %v", token, source, err)
	}
}
