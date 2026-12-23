// Package authcheck tests the sign-in of a team server from the outside: every provider, its client, its addresses and who gets a role.
package authcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
	"github.com/versatile-sh/mitoshi/internal/server/srvconfig"
)

const (
	clientTimeout = 10 * time.Second
	answerLimit   = 64 << 10
	falseCode     = "mitoshi-auth-check"
)

// Address is one address of this server that somebody registers at the provider.
type Address struct {
	Use string `json:"use"`
	URL string `json:"url"`
}

// Result is what was found about one provider.
type Result struct {
	ID       string           `json:"id"`
	Kind     string           `json:"kind"`
	Name     string           `json:"name"`
	Issuer   string           `json:"issuer,omitempty"`
	Guide    string           `json:"guide"`
	Steps    []auth.CheckStep `json:"steps"`
	Register []Address        `json:"register,omitempty"`
}

// Failed reports whether a step has to be fixed before people can sign in.
func (r Result) Failed() bool {
	return slices.ContainsFunc(r.Steps, func(s auth.CheckStep) bool { return s.Status == auth.CheckFail })
}

// Options are what a check needs besides the configuration; an empty Only checks every provider and a nil Bindings leaves out who gets a role.
type Options struct {
	Getenv   func(string) string
	HTTP     *http.Client
	Only     string
	Bindings []rbac.Binding
}

// Run checks the providers at the same time and keeps the order of the configuration.
func Run(ctx context.Context, cfg srvconfig.Config, opt Options) []Result {
	var list []auth.ProviderConfig
	for _, p := range Providers(cfg) {
		if opt.Only == "" || p.ID == opt.Only {
			list = append(list, p)
		}
	}
	out := make([]Result, len(list))
	var wg sync.WaitGroup
	for i, p := range list {
		wg.Go(func() { out[i] = one(ctx, cfg, p, opt) })
	}
	wg.Wait()
	return out
}

// Jobs checks who signs the tokens with which the jobs of GitHub send their measurements.
func Jobs(ctx context.Context, cfg srvconfig.Config, opt Options) Result {
	v := &oidc.OIDCVerifier{Issuer: cfg.OIDC.Issuer, HTTP: opt.HTTP}
	return Result{ID: "jobs", Kind: "jobs", Name: "Tokens of jobs", Issuer: cfg.OIDC.Issuer, Guide: "docs/DEPLOY.md#without-internet-access", Steps: []auth.CheckStep{v.CheckKeys(ctx)}}
}

// Providers are the sign-in methods in effect, whichever section names them.
func Providers(cfg srvconfig.Config) []auth.ProviderConfig {
	switch {
	case cfg.Identity.Provider == "oidc":
		return []auth.ProviderConfig{cfg.IdentityProvider()}
	case len(cfg.Auth.Providers) > 0:
		return cfg.Auth.Providers
	}
	return []auth.ProviderConfig{{ID: auth.GitHubProvider, Kind: auth.GitHubProvider, DisplayName: "GitHub"}}
}

func one(ctx context.Context, cfg srvconfig.Config, p auth.ProviderConfig, opt Options) Result {
	r := Result{ID: p.ID, Kind: p.Kind, Name: p.DisplayName, Issuer: p.Issuer, Guide: auth.GuideOf(p.Kind), Register: addresses(cfg, p)}
	name, secret, err := secretOf(cfg, p, opt.Getenv)
	if err != nil {
		r.Steps = append(r.Steps, auth.CheckStep{Name: "secret", Status: auth.CheckFail, Found: strings.TrimPrefix(err.Error(), "config: "), Fix: "Give this process the client secret in " + name + "."})
		secret = secrets.Fixed("")
	} else {
		r.Steps = append(r.Steps, secretStep(name, secret.Get()))
	}
	if p.IsOIDC() {
		idp := oidc.New(p, secret, cfg.PublicURL)
		idp.HTTP = opt.HTTP
		r.Steps = append(r.Steps, idp.Check(ctx, oidc.Names{Secret: name, Guide: r.Guide})...)
	} else {
		r.Steps = append(r.Steps, atGitHub(ctx, cfg, secret, name, opt.HTTP))
	}
	if opt.Bindings != nil {
		r.Steps = append(r.Steps, roles(p, opt.Bindings, cfg.SCIM()))
	}
	return r
}

func secretOf(cfg srvconfig.Config, p auth.ProviderConfig, getenv func(string) string) (name string, v *secrets.Value, err error) {
	env, file := p.ClientSecretEnv, p.ClientSecretFile
	if p.IsOIDC() {
		v, err = srvconfig.SecretOf(getenv, p)
	} else {
		env, file = cfg.GitHub.ClientSecretEnv, cfg.GitHub.ClientSecretFile
		v, err = cfg.GitHubSecret(getenv)
	}
	if file != "" {
		return "the file " + file, v, err
	}
	return "the variable " + env, v, err
}

func secretStep(name, text string) auth.CheckStep {
	if strings.TrimSpace(text) != text {
		return auth.CheckStep{Name: "secret", Status: auth.CheckWarn, Found: "it starts or ends with a space", Fix: "Remove the space from " + name + "."}
	}
	return auth.CheckStep{Name: "secret", Status: auth.CheckOK, Found: "read from " + name}
}

func addresses(cfg srvconfig.Config, p auth.ProviderConfig) []Address {
	base := strings.TrimRight(cfg.PublicURL, "/")
	if !p.IsOIDC() {
		return []Address{{"Callback URL", base + "/auth/callback"}, {"Callback URL to link an account", base + "/auth/link/callback"}}
	}
	out := []Address{{"Redirect address", base + oidc.CallbackPath(p.ID)}}
	if p.Logout == auth.LogoutProvider {
		out = append(out, Address{"Address after a sign-out", base + "/"})
	}
	out = append(out, Address{"Back-channel logout", base + oidc.BackchannelPath(p.ID)})
	if s := cfg.SCIM(); s.On() && s.Provider == p.ID {
		out = append(out, Address{"SCIM", base + "/scim/v2"})
	}
	return out
}

func roles(p auth.ProviderConfig, bindings []rbac.Binding, scim srvconfig.SCIMConfig) auth.CheckStep {
	var names []string
	for _, b := range bindings {
		if b.Provider == p.ID && !slices.Contains(names, b.Role) {
			names = append(names, b.Role)
		}
	}
	if scim.Provider == p.ID {
		for _, g := range scim.GroupRoles {
			if !slices.Contains(names, g.Role) {
				names = append(names, g.Role)
			}
		}
	}
	if len(names) == 0 {
		return auth.CheckStep{Name: "roles", Status: auth.CheckWarn, Found: "no binding names it, so nobody who signs in with it gets a role", Fix: "Add a binding with provider " + p.ID + " in auth.bindings or on the Access page."}
	}
	slices.Sort(names)
	return auth.CheckStep{Name: "roles", Status: auth.CheckOK, Found: "bindings give " + strings.Join(names, ", ")}
}

func atGitHub(ctx context.Context, cfg srvconfig.Config, secret *secrets.Value, name string, hc *http.Client) auth.CheckStep {
	step := func(status, found, fix string) auth.CheckStep {
		return auth.CheckStep{Name: "client", Status: status, Found: found, Fix: fix}
	}
	web := github.WebOf(cfg.GitHub.APIURL)
	form := url.Values{"client_id": {cfg.GitHub.ClientID}, "client_secret": {secret.Get()}, "code": {falseCode}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, web+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return step(auth.CheckFail, "the address of GitHub is not valid", "Check github.api_url.")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	c := http.Client{Timeout: clientTimeout}
	if hc != nil {
		c = *hc
	}
	c.CheckRedirect = outbound.NoRedirect
	resp, err := c.Do(req)
	if err != nil {
		return step(auth.CheckFail, "GitHub did not answer", "This machine must reach "+web+".")
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, answerLimit)).Decode(&out)
	switch {
	case out.Error == "bad_verification_code":
		return step(auth.CheckOK, "GitHub refuses the made-up code, not the client", "")
	case out.Error == "incorrect_client_credentials" || resp.StatusCode == http.StatusNotFound:
		return step(auth.CheckFail, "GitHub refuses the client", "Copy the client id into github.client_id and the client secret into "+name+" again.")
	}
	return step(auth.CheckWarn, fmt.Sprintf("GitHub answers %d %s", resp.StatusCode, auth.ErrorWord(out.Error)), "Sign in once to be sure.")
}
