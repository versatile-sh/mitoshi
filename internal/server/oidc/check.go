package oidc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

// Names are the words of the configuration that the steps of a check point to.
type Names struct {
	Secret string
	Guide  string
}

type checker struct {
	p     *IDP
	n     Names
	d     *idpDiscovery
	steps []auth.CheckStep
}

func (c *checker) add(status, name, fix, format string, a ...any) {
	c.steps = append(c.steps, auth.CheckStep{Name: name, Status: status, Found: fmt.Sprintf(format, a...), Fix: fix})
}

var checkNames = []string{"discovery", "clock", "keys", "client", "redirect", "scopes", "claims", "level", "sign-out"}

// Check asks the provider everything that a sign-in needs, with a made-up code and without a person, and says what to fix.
func (p *IDP) Check(ctx context.Context, n Names) []auth.CheckStep {
	c := &checker{p: p, n: n}
	if !c.discovery(ctx) {
		for _, name := range checkNames[1:] {
			c.add(auth.CheckSkipped, name, "", "the provider did not answer")
		}
		return c.steps
	}
	c.clock()
	c.keys(ctx)
	c.client(ctx)
	c.redirect(ctx)
	c.scopes()
	c.claims()
	c.level()
	c.signOut()
	return c.steps
}

func (c *checker) discovery(ctx context.Context) bool {
	d, err := c.p.discovery(ctx)
	if err == nil {
		c.d = d
		c.add(auth.CheckOK, "discovery", "", "it answers, and calls itself %s", d.Issuer)
		return true
	}
	fix := "Check the issuer, the DNS, the proxy and the certificate authorities of this machine: it must open " + c.p.discoveryURL() + "."
	if auth.ReasonOf(err) == auth.ReasonIssuer {
		fix = "Write the issuer exactly as the provider does, with or without the last slash. See " + c.n.Guide + "."
	}
	c.add(auth.CheckFail, "discovery", fix, "%s", detailOf(err))
	return false
}

func detailOf(err error) string {
	var r *auth.Refusal
	if errors.As(err, &r) && r.Detail != "" {
		return auth.ErrorText(r.Detail)
	}
	return auth.ErrorText(err.Error())
}

func (c *checker) clock() {
	c.p.mu.Lock()
	skew := c.p.skew.Abs().Round(time.Second)
	c.p.mu.Unlock()
	if skew > oidcSkew {
		c.add(auth.CheckFail, "clock", "Set the clock of this machine from a time server; tokens are refused when the clocks differ by more than a minute.", "the clocks are %s apart", skew)
		return
	}
	c.add(auth.CheckOK, "clock", "", "the clocks agree")
}

func (c *checker) keys(ctx context.Context) {
	fix := "Let the client sign its ID tokens with RS256 or ES256. See " + c.n.Guide + "."
	if len(c.d.Algorithms) > 0 && !slices.Contains(c.d.Algorithms, "RS256") && !slices.Contains(c.d.Algorithms, "ES256") {
		c.add(auth.CheckFail, "keys", fix, "it signs with neither RS256 nor ES256")
		return
	}
	c.p.mu.Lock()
	keys, err := c.p.fetchKeys(ctx, c.d)
	c.p.mu.Unlock()
	switch {
	case err != nil:
		c.add(auth.CheckFail, "keys", "This machine must open "+c.d.JWKSURI+".", "%s", detailOf(err))
	case len(keys) == 0:
		c.add(auth.CheckFail, "keys", fix, "it publishes no key that Mitoshi accepts")
	default:
		c.add(auth.CheckOK, "keys", "", "it publishes %d %s", len(keys), plural(len(keys), "key", "keys"))
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (c *checker) client(ctx context.Context) {
	out, err := c.p.redeem(ctx, c.d, "mitoshi-auth-check", httpx.RandomToken(48))
	if err != nil {
		c.add(auth.CheckFail, "client", "This machine must reach "+c.d.TokenEndpoint+".", "%s", detailOf(err))
		return
	}
	word := auth.ErrorWord(out.err)
	switch reason := auth.ReasonOf(out.refusal()); {
	case reason == auth.ReasonClient:
		c.add(auth.CheckFail, "client", "Copy the client id into client_id and the client secret into "+c.n.Secret+" again. A secret that has expired needs a new one.", "it refuses the client: %d %s", out.status, word)
	case out.err == "invalid_grant" || out.err == "invalid_request":
		c.add(auth.CheckOK, "client", "", "it refuses the made-up code, not the client")
	default:
		c.add(auth.CheckWarn, "client", "Sign in once to be sure.", "it answers %d %s", out.status, word)
	}
}

func (c *checker) redirect(ctx context.Context) {
	back := c.p.redirectURI()
	register := "Register exactly " + back + " as a redirect address of the client."
	q := c.p.authorizeQuery(httpx.RandomToken(24), httpx.RandomToken(24), httpx.RandomToken(48))
	q.Set("prompt", "none")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, withQuery(c.d.AuthorizationEndpoint, q), nil)
	if err != nil {
		c.add(auth.CheckFail, "redirect", register, "the authorization endpoint is not an address")
		return
	}
	req.Header.Set("Accept", "text/html")
	resp, err := c.p.still().Do(req)
	if err != nil {
		c.add(auth.CheckWarn, "redirect", register, "the authorization endpoint does not answer this machine; the browser of a person may still reach it")
		return
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxJWKSBodyBytes))
	word, home, broken := answered(resp, back)
	switch {
	case home && slices.Contains([]string{"", "login_required", "interaction_required", "account_selection_required", "consent_required"}, word):
		c.add(auth.CheckOK, "redirect", "", "it sends people back to %s", back)
	case home && word == "invalid_scope":
		c.add(auth.CheckFail, "redirect", "Allow these scopes for the client, or set scopes to the ones it has.", "it refuses the scopes %s", strings.Join(c.p.Scopes, " "))
	case home:
		c.add(auth.CheckFail, "redirect", "Compare the client with "+c.n.Guide+".", "it sends people back with %s", auth.ErrorWord(word))
	case broken:
		c.add(auth.CheckFail, "redirect", register, "it does not send people back to Mitoshi (%d)", resp.StatusCode)
	default:
		c.add(auth.CheckWarn, "redirect", register+" Then sign in once to be sure.", "it shows a page of its own, so this check cannot tell")
	}
}

func answered(resp *http.Response, back string) (word string, home, broken bool) {
	to, err := resp.Location()
	if err != nil {
		return "", false, resp.StatusCode >= http.StatusBadRequest
	}
	bare := *to
	bare.RawQuery, bare.Fragment, bare.RawFragment = "", "", ""
	if bare.String() != back {
		return "", false, strings.Contains(to.Path, "/error")
	}
	if frag, err := url.ParseQuery(to.Fragment); err == nil && frag.Get("error") != "" {
		return frag.Get("error"), true, false
	}
	return to.Query().Get("error"), true, false
}

func missing(want, have []string) []string {
	return slices.DeleteFunc(slices.Clone(want), func(s string) bool { return slices.Contains(have, s) })
}

func (c *checker) scopes() {
	if len(c.d.Scopes) == 0 {
		c.add(auth.CheckSkipped, "scopes", "", "it does not list its scopes")
		return
	}
	if gone := missing(c.p.Scopes, c.d.Scopes); len(gone) > 0 {
		c.add(auth.CheckWarn, "scopes", "Add the scope at the provider when groups or email do not arrive. See "+c.n.Guide+".", "it does not list %s", strings.Join(gone, ", "))
		return
	}
	c.add(auth.CheckOK, "scopes", "", "it knows %s", strings.Join(c.p.Scopes, ", "))
}

func (c *checker) claims() {
	groups := c.p.GroupsClaim
	if groups == "" {
		groups = "groups"
	}
	top, _, nested := strings.Cut(groups, ".")
	want := []string{"auth_time", "email", groups}
	if nested && !slices.Contains(c.d.Claims, groups) {
		want[2] = top
	}
	if len(c.d.Claims) == 0 {
		c.add(auth.CheckSkipped, "claims", "", "it does not list its claims; the first sign-in shows whether %s arrives", groups)
		return
	}
	if gone := missing(want, c.d.Claims); len(gone) > 0 {
		c.add(auth.CheckWarn, "claims", "Many providers list only their standard claims. Add what is missing to the ID token as "+c.n.Guide+" says.", "it does not list %s", strings.Join(gone, ", "))
		return
	}
	c.add(auth.CheckOK, "claims", "", "it can send %s", strings.Join(want, ", "))
}

func (c *checker) level() {
	rule := c.p.Require
	if len(rule.ACR) == 0 && len(rule.AMR) == 0 && rule.MaxAge == 0 {
		c.add(auth.CheckSkipped, "level", "", "no level is asked for; set require to demand a second factor")
		return
	}
	if len(c.d.ACRValues) > 0 && len(rule.ACR) > 0 && len(missing(rule.ACR, c.d.ACRValues)) == len(rule.ACR) {
		c.add(auth.CheckFail, "level", "Use one of the values that it lists: "+auth.ErrorText(strings.Join(c.d.ACRValues, ", "))+".", "it lists none of the values of require.acr, so nobody could sign in")
		return
	}
	var gone []string
	if len(c.d.Claims) > 0 {
		for claim, asked := range map[string]bool{"acr": len(rule.ACR) > 0, "amr": len(rule.AMR) > 0} {
			if asked && !slices.Contains(c.d.Claims, claim) {
				gone = append(gone, claim)
			}
		}
	}
	if slices.Sort(gone); len(gone) > 0 {
		c.add(auth.CheckWarn, "level", "Nobody signs in until the claim arrives. Turn it on as "+c.n.Guide+" says.", "it does not list %s", strings.Join(gone, ", "))
		return
	}
	c.add(auth.CheckOK, "level", "", "it can meet the level that is asked for")
}

func (c *checker) signOut() {
	switch {
	case c.p.EndSession && c.d.EndSessionEndpoint == "":
		c.add(auth.CheckFail, "sign-out", "Set logout to mitoshi, or turn on sign-out by an application at the provider. See "+c.n.Guide+".", "logout is provider, and it has no address to sign out at")
	case c.p.EndSession && c.d.Backchannel:
		c.add(auth.CheckOK, "sign-out", "", "a sign-out here ends the session there too, and it can report its own")
	case c.p.EndSession:
		c.add(auth.CheckOK, "sign-out", "", "a sign-out here ends the session there too")
	case c.d.Backchannel:
		c.add(auth.CheckOK, "sign-out", "", "a sign-out stays in Mitoshi, and it can report its own")
	default:
		c.add(auth.CheckOK, "sign-out", "", "a sign-out stays in Mitoshi")
	}
}
