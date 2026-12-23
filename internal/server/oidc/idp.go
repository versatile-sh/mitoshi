package oidc

import (
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/outbound"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

const (
	idpDiscoveryTTL   = time.Hour
	idpDiscoveryRetry = 5 * time.Second
	providerTimeout   = 10 * time.Second
	defaultReturn     = "post_logout_redirect_uri"
	postMethod        = "client_secret_post"
	basicMethod       = "client_secret_basic"
)

// IDP is a generic OpenID Connect provider used for sign-in; what differs between products is data of auth.Preset.
type IDP struct {
	Issuer       string
	ClientID     string
	ClientSecret *secrets.Value
	PublicURL    string
	GroupsClaim  string
	GroupKeys    bool
	Scopes       []string
	CallbackPath string
	Require      auth.Level
	AskClaims    []string
	EndSession   bool
	LogoutReturn string
	HTTP         *http.Client
	Now          func() time.Time

	mu      sync.Mutex
	disc    *idpDiscovery
	discAt  time.Time
	failed  error
	keys    map[string]crypto.PublicKey
	fetched time.Time
	tried   time.Time
	skew    time.Duration
}

type idpDiscovery struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	EndSessionEndpoint    string   `json:"end_session_endpoint"`
	AuthMethods           []string `json:"token_endpoint_auth_methods_supported"`
	Algorithms            []string `json:"id_token_signing_alg_values_supported"`
	Challenges            []string `json:"code_challenge_methods_supported"`
	Scopes                []string `json:"scopes_supported"`
	Claims                []string `json:"claims_supported"`
	ACRValues             []string `json:"acr_values_supported"`
	Backchannel           bool     `json:"backchannel_logout_supported"`
}

// Identity is the verified result of an IDP sign-in.
type Identity = auth.Identity

func refused(code, format string, a ...any) error {
	return &auth.Refusal{Code: code, Detail: fmt.Sprintf(format, a...)}
}

func (p *IDP) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *IDP) client() *http.Client {
	if p.HTTP != nil {
		return p.HTTP
	}
	return &http.Client{Timeout: providerTimeout, CheckRedirect: outbound.NoRedirect}
}

func (p *IDP) still() *http.Client {
	c := *p.client()
	c.CheckRedirect = outbound.NoRedirect
	return &c
}

// Level is how strongly a person must have signed in at this provider.
func (p *IDP) Level() auth.Level { return p.Require }

func (p *IDP) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := p.client().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if at, err := http.ParseTime(resp.Header.Get("Date")); err == nil {
		p.skew = p.now().Sub(at)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", u, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJWKSBodyBytes)).Decode(v); err != nil {
		return fmt.Errorf("%s did not answer JSON", u)
	}
	return nil
}

func sameScheme(issuer, endpoint string) bool {
	iu, err1 := url.Parse(issuer)
	eu, err2 := url.Parse(endpoint)
	return err1 == nil && err2 == nil && eu.Host != "" && eu.Scheme == iu.Scheme
}

func (p *IDP) discoveryURL() string {
	return strings.TrimRight(p.Issuer, "/") + "/.well-known/openid-configuration"
}

func (p *IDP) discovery(ctx context.Context) (*idpDiscovery, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if p.disc != nil && now.Sub(p.discAt) < idpDiscoveryTTL {
		return p.disc, nil
	}
	if p.failed != nil && now.Sub(p.discAt) < idpDiscoveryRetry && !now.Before(p.discAt) {
		return nil, p.failed
	}
	d, err := p.discover(ctx)
	if err != nil {
		if ctx.Err() == nil && auth.ReasonOf(err) == auth.ReasonUnreachable {
			p.disc, p.failed, p.discAt = nil, err, now
		}
		return nil, err
	}
	p.disc, p.failed, p.discAt = d, nil, now
	return d, nil
}

func (p *IDP) discover(ctx context.Context) (*idpDiscovery, error) {
	var d idpDiscovery
	if err := p.getJSON(ctx, p.discoveryURL(), &d); err != nil {
		return nil, refused(auth.ReasonUnreachable, "%v", err)
	}
	if d.Issuer != p.Issuer {
		return nil, refused(auth.ReasonIssuer, "the provider calls itself %q and the configuration says %q", auth.ErrorText(d.Issuer), p.Issuer)
	}
	for name, u := range map[string]string{"authorization_endpoint": d.AuthorizationEndpoint, "token_endpoint": d.TokenEndpoint, "jwks_uri": d.JWKSURI} {
		if !sameScheme(p.Issuer, u) {
			return nil, refused(auth.ReasonIssuer, "%s of the provider is missing or does not use the scheme of the issuer", name)
		}
	}
	if d.EndSessionEndpoint != "" && !sameScheme(p.Issuer, d.EndSessionEndpoint) {
		d.EndSessionEndpoint = ""
	}
	return &d, nil
}

func (p *IDP) redirectURI() string {
	callback := p.CallbackPath
	if callback == "" {
		callback = "/auth/callback"
	}
	return strings.TrimRight(p.PublicURL, "/") + callback
}

func withQuery(endpoint string, q url.Values) string {
	sep := "?"
	if strings.Contains(endpoint, "?") {
		sep = "&"
	}
	return endpoint + sep + q.Encode()
}

// AuthorizeURL returns the IDP authorization URL for the code flow with PKCE S256, state and nonce, and the level that Require asks for.
func (p *IDP) AuthorizeURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	d, err := p.discovery(ctx)
	if err != nil {
		return "", err
	}
	return withQuery(d.AuthorizationEndpoint, p.authorizeQuery(state, nonce, verifier)), nil
}

func (p *IDP) authorizeQuery(state, nonce, verifier string) url.Values {
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", p.ClientID)
	q.Set("redirect_uri", p.redirectURI())
	q.Set("scope", strings.Join(p.Scopes, " "))
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", auth.PKCEChallenge(verifier))
	q.Set("code_challenge_method", "S256")
	q.Set("max_age", fmt.Sprint(int(p.Require.Life().Seconds())))
	if len(p.Require.ACR) > 0 {
		q.Set("acr_values", strings.Join(p.Require.ACR, " "))
	}
	if len(p.AskClaims) > 0 {
		q.Set("claims", askedClaims(p.AskClaims))
	}
	return q
}

func askedClaims(names []string) string {
	want := map[string]map[string]bool{}
	for _, n := range names {
		want[n] = map[string]bool{"essential": true}
	}
	b, _ := json.Marshal(map[string]any{"id_token": want})
	return string(b)
}

type tokenAnswer struct {
	status  int
	idToken string
	err     string
	text    string
}

func (p *IDP) redeem(ctx context.Context, d *idpDiscovery, code, verifier string) (tokenAnswer, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", p.redirectURI())
	form.Set("code_verifier", verifier)
	basic := !slices.Contains(d.AuthMethods, postMethod) && (len(d.AuthMethods) == 0 || slices.Contains(d.AuthMethods, basicMethod))
	if !basic {
		form.Set("client_id", p.ClientID)
		form.Set("client_secret", p.ClientSecret.Get())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return tokenAnswer{}, refused(auth.ReasonUnreachable, "the token endpoint is not an address")
	}
	if basic {
		req.SetBasicAuth(url.QueryEscape(p.ClientID), url.QueryEscape(p.ClientSecret.Get()))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := p.still().Do(req)
	if err != nil {
		return tokenAnswer{}, refused(auth.ReasonUnreachable, "%v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		IDToken     string `json:"id_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJWKSBodyBytes)).Decode(&out); err != nil && resp.StatusCode == http.StatusOK {
		return tokenAnswer{}, refused(auth.ReasonToken, "the token endpoint did not answer JSON")
	}
	return tokenAnswer{status: resp.StatusCode, idToken: out.IDToken, err: out.Error, text: auth.ErrorText(out.Description)}, nil
}

func (a tokenAnswer) refusal() error {
	if a.status == http.StatusOK && a.err == "" {
		if a.idToken == "" {
			return refused(auth.ReasonToken, "the provider sent no ID token")
		}
		return nil
	}
	code := auth.ReasonCode
	if a.status == http.StatusUnauthorized || a.err == "invalid_client" || a.err == "unauthorized_client" {
		code = auth.ReasonClient
	}
	detail := fmt.Sprintf("the token endpoint answered %d %s", a.status, auth.ErrorWord(a.err))
	if a.text != "" {
		detail += fmt.Sprintf(": %q", a.text)
	}
	return refused(code, "%s", detail)
}

// Exchange trades the authorization code for an ID token and verifies it against nonce.
func (p *IDP) Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error) {
	d, err := p.discovery(ctx)
	if err != nil {
		return Identity{}, err
	}
	out, err := p.redeem(ctx, d, code, verifier)
	if err != nil {
		return Identity{}, err
	}
	if err := out.refusal(); err != nil {
		return Identity{}, err
	}
	return p.VerifyIDToken(ctx, out.idToken, nonce)
}

// LogoutURL is the address that ends the session at the provider and comes back to the dashboard; it is empty when a sign-out stays here.
func (p *IDP) LogoutURL(ctx context.Context, hint string) (string, error) {
	if !p.EndSession {
		return "", nil
	}
	d, err := p.discovery(ctx)
	if err != nil {
		return "", err
	}
	if d.EndSessionEndpoint == "" {
		return "", errors.New("the provider has no end_session_endpoint")
	}
	back := p.LogoutReturn
	if back == "" {
		back = defaultReturn
	}
	q := url.Values{"client_id": {p.ClientID}, back: {p.logoutReturn()}}
	if hint != "" && back == defaultReturn {
		q.Set("id_token_hint", hint)
	}
	return withQuery(d.EndSessionEndpoint, q), nil
}

func (p *IDP) logoutReturn() string { return strings.TrimRight(p.PublicURL, "/") + "/" }
