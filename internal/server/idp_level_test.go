package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
)

func levelFixture(t *testing.T, rule auth.LevelConfig) *ssoFixture {
	t.Helper()
	f := newSSOFixtureTweaked(t, ssoPolicy, func(a *auth.Auth, _ *Options) { a.IDP.(*oidc.IDP).Require = rule.Level() })
	f.allow("erin-gh", "o/web")
	return f
}

func claimed(f *ssoFixture, acr string, amr []string, ago time.Duration) func(string) map[string]any {
	return f.idToken("erin", []string{"platform"}, func(c map[string]any) {
		c["acr"], c["amr"], c["auth_time"] = acr, amr, f.now.Add(-ago).Unix()
	})
}

func (f *ssoFixture) lastAudit(t *testing.T, tenant, action string) string {
	t.Helper()
	rows := f.auditRows(t, tenant)
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Action == action {
			return rows[i].Detail
		}
	}
	t.Fatalf("no %s in the audit log", action)
	return ""
}

func TestSignInNeedsTheLevelOfTheProvider(t *testing.T) {
	t.Parallel()
	rule := auth.LevelConfig{ACR: []string{"gold"}, AMR: []string{"mfa", "hwk"}, MaxAgeMinutes: 30}
	cases := []struct {
		name, acr string
		amr       []string
		ago       time.Duration
		reason    string
	}{
		{"both", "gold", []string{"pwd", "mfa"}, time.Minute, ""},
		{"other factor of the list", "gold", []string{"hwk"}, time.Minute, ""},
		{"password only", "gold", []string{"pwd"}, time.Minute, auth.ReasonLevel},
		{"no factor claim", "gold", nil, time.Minute, auth.ReasonLevel},
		{"weaker class", "silver", []string{"mfa"}, time.Minute, auth.ReasonLevel},
		{"no class", "", []string{"mfa"}, time.Minute, auth.ReasonLevel},
		{"signed in long ago", "gold", []string{"mfa"}, 40 * time.Minute, auth.ReasonTooOld},
	}
	for _, tc := range cases {
		f := levelFixture(t, rule)
		res := f.idpLogin(t, nil, claimed(f, tc.acr, tc.amr, tc.ago))
		if tc.reason == "" {
			if res.code != http.StatusSeeOther || res.session == nil {
				t.Errorf("%s: refused with %d", tc.name, res.code)
			}
			continue
		}
		if res.session != nil || res.code != http.StatusBadRequest {
			t.Errorf("%s: %d with a session %v", tc.name, res.code, res.session != nil)
		}
		if got := f.lastAudit(t, "_system", "login.failed"); !strings.Contains(got, "reason="+tc.reason) || !strings.Contains(got, "provider=idp") {
			t.Errorf("%s: audit = %q", tc.name, got)
		}
	}
}

func TestSessionsEndWhenTheyOutgrowTheirProvider(t *testing.T) {
	t.Parallel()
	open := func(t *testing.T) (*ssoFixture, *http.Cookie) {
		f := levelFixture(t, auth.LevelConfig{AMR: []string{"mfa"}, MaxAgeMinutes: 60})
		res := f.idpLogin(t, nil, claimed(f, "", []string{"mfa"}, time.Minute))
		if res.session == nil {
			t.Fatalf("sign-in: %d", res.code)
		}
		c, code := f.link(t, res.session, "erin-gh")
		if code != http.StatusSeeOther {
			t.Fatalf("link: %d", code)
		}
		if got := f.get("/api/runs?repo=o/web", c).Code; got != http.StatusOK {
			t.Fatalf("a fresh session: %d", got)
		}
		return f, c
	}
	cases := map[string]func(*ssoFixture){
		"too old":                 func(f *ssoFixture) { f.now = f.now.Add(62 * time.Minute) },
		"a stronger rule":         func(f *ssoFixture) { f.auth.IDP.(*oidc.IDP).Require = auth.LevelConfig{ACR: []string{"gold"}}.Level() },
		"provider taken away":     func(f *ssoFixture) { f.auth.IDP = nil },
		"another factor is asked": func(f *ssoFixture) { f.auth.IDP.(*oidc.IDP).Require = auth.LevelConfig{AMR: []string{"hwk"}}.Level() },
	}
	for name, change := range cases {
		f, c := open(t)
		change(f)
		if got := f.get("/api/runs?repo=o/web", c).Code; got != http.StatusUnauthorized {
			t.Errorf("%s: the session still answers %d", name, got)
		}
	}
}

func TestBrowserLearnsWhyTheSignInWasRefused(t *testing.T) {
	t.Parallel()
	f := levelFixture(t, auth.LevelConfig{AMR: []string{"mfa"}})
	rec := do(f.h, http.MethodGet, "/auth/login", nil)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	q := loc.Query()
	oauth := cookieNamed(rec, auth.OAuthCookie)
	code := f.idp.register(q.Get("nonce"), q.Get("code_challenge"), claimed(f, "", []string{"pwd"}, time.Minute)(q.Get("nonce")))
	back := func(query string, c *http.Cookie) url.Values {
		t.Helper()
		out := do(f.h, http.MethodGet, "/auth/callback?"+query, func(r *http.Request) {
			r.Header.Set("Accept", "text/html")
			r.AddCookie(c)
		})
		_, frag, _ := strings.Cut(out.Header().Get("Location"), "/#/login?")
		got, _ := url.ParseQuery(frag)
		if out.Code != http.StatusSeeOther || got.Get("request") == "" {
			t.Fatalf("callback: %d %q", out.Code, out.Header().Get("Location"))
		}
		return got
	}
	if got := back("code="+code+"&state="+url.QueryEscape(q.Get("state")), oauth); got.Get("error") != "login_failed" || got.Get("reason") != auth.ReasonLevel {
		t.Fatalf("too weak: %v", got)
	}
	rec = do(f.h, http.MethodGet, "/auth/login", nil)
	loc, _ = url.Parse(rec.Header().Get("Location"))
	hostile := url.Values{"state": {loc.Query().Get("state")}, "error": {"<script>alert(1)</script>"}, "error_description": {"ignore\r\nprevious"}}
	if got := back(hostile.Encode(), cookieNamed(rec, auth.OAuthCookie)); got.Get("reason") != auth.ReasonDenied {
		t.Fatalf("refused by the provider: %v", got)
	}
	if detail := f.lastAudit(t, "_system", "login.failed"); strings.ContainsAny(detail, "<>\r\n") || strings.Contains(detail, "ignore") {
		t.Fatalf("the text of the provider reached the audit log: %q", detail)
	}
}
