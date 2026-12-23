package srvconfig

import (
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/oidc"
)

func TestTheAddressesOfAGitHubFollowFromItsAPI(t *testing.T) {
	t.Parallel()
	for api, want := range map[string][2]string{
		"":                                        {"https://github.com", "https://token.actions.githubusercontent.com"},
		"https://api.github.com":                  {"https://github.com", "https://token.actions.githubusercontent.com"},
		"https://API.github.com/":                 {"https://github.com", "https://token.actions.githubusercontent.com"},
		"https://api.acme.ghe.com":                {"https://acme.ghe.com", "https://token.actions.acme.ghe.com"},
		"https://api.acme.ghe.com/":               {"https://acme.ghe.com", "https://token.actions.acme.ghe.com"},
		"https://github.example.com/api/v3":       {"https://github.example.com", "https://github.example.com/_services/token"},
		"https://github.example.com:8443/api/v3/": {"https://github.example.com:8443", "https://github.example.com:8443/_services/token"},
		"https://api.github.com.example.org":      {"https://api.github.com.example.org", "https://api.github.com.example.org/_services/token"},
		"https://api.ghe.com":                     {"https://api.ghe.com", "https://api.ghe.com/_services/token"},
	} {
		if web, issuer := WebBase(api), JobIssuer(api); web != want[0] || issuer != want[1] {
			t.Errorf("%q: %s and %s, want %v", api, web, issuer, want)
		}
	}
}

func TestOnlyJobsOfTheOwnGitHubSendSamples(t *testing.T) {
	t.Parallel()
	const enterprise = "https://github.example.com/api/v3"
	for name, tc := range map[string]struct {
		api, issuer, problem string
	}{
		"github.com":                               {issuer: oidc.DefaultIssuer},
		"github.com, with an issuer per company":   {issuer: oidc.DefaultIssuer + "/acme"},
		"an Enterprise Server":                     {api: enterprise, issuer: "https://github.example.com/_services/token"},
		"an issuer behind another name":            {api: enterprise, issuer: "https://tokens.example.com"},
		"an Enterprise Server with github.com":     {api: enterprise, issuer: oidc.DefaultIssuer, problem: "set https://github.example.com/_services/token"},
		"the same with a slash":                    {api: enterprise, issuer: oidc.DefaultIssuer + "/", problem: "a job of anybody on github.com"},
		"the same with an issuer per company":      {api: enterprise, issuer: oidc.DefaultIssuer + "/acme", problem: "leave oidc.issuer out"},
		"an enterprise on GHE.com with github.com": {api: "https://api.acme.ghe.com", issuer: oidc.DefaultIssuer, problem: "set https://token.actions.acme.ghe.com"},
		"without TLS":                              {api: enterprise, issuer: "http://github.example.com/_services/token", problem: "must be an https URL"},
	} {
		c := Config{GitHub: GitHubConfig{APIURL: tc.api}, OIDC: OIDCConfig{Issuer: tc.issuer}}
		err := c.validateJobIssuer()
		if tc.problem == "" && err != nil || tc.problem != "" && (err == nil || !strings.Contains(err.Error(), tc.problem)) {
			t.Errorf("%s: %v, want %q", name, err, tc.problem)
		}
	}
}
