package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

type brokenLinks struct{ state.Links }

func (brokenLinks) Bind(context.Context, string, string) error {
	return errors.New("the database is away")
}

func asBrowser(cookies ...*http.Cookie) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Accept", "text/html")
		for _, c := range cookies {
			r.AddCookie(c)
		}
	}
}

func saidAtLogin(t *testing.T, rec *httptest.ResponseRecorder) url.Values {
	t.Helper()
	path, said, _ := strings.Cut(rec.Header().Get("Location"), "?")
	q, err := url.ParseQuery(said)
	if err != nil || rec.Code != http.StatusSeeOther || path != "/login" {
		t.Fatalf("not at the sign-in page: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	return q
}

func (f *ssoFixture) answerLink(t *testing.T, asks, comes *http.Cookie, answer url.Values, meanwhile func(*ssoFixture)) *httptest.ResponseRecorder {
	t.Helper()
	rec := do(f.h, http.MethodGet, "/auth/link", asBrowser(asks))
	at, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || rec.Code != http.StatusFound {
		t.Fatalf("the link did not start: %d %v", rec.Code, err)
	}
	if meanwhile != nil {
		meanwhile(f)
	}
	q := url.Values{"state": {at.Query().Get("state")}}
	for k, v := range answer {
		q[k] = v
	}
	return do(f.h, http.MethodGet, "/auth/link/callback?"+q.Encode(), asBrowser(cookieNamed(rec, auth.OAuthCookie), comes))
}

func (f *ssoFixture) lastRow(t *testing.T, action string) model.AuditEntry {
	t.Helper()
	rows := f.auditRows(t, "_system")
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Action == action {
			return rows[i]
		}
	}
	t.Fatalf("no %s in the audit log", action)
	return model.AuditEntry{}
}

func account(login string) url.Values { return url.Values{"code": {"gh-" + login}} }

func TestARefusedLinkSaysWhy(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, sub, reason, target string
		answer                    url.Values
		elsewhere                 bool
		meanwhile                 func(*ssoFixture)
	}{
		{name: "another person has the GitHub account", sub: "mallory", answer: account("alice"), target: "alice", reason: auth.ReasonTaken},
		{name: "the person has another GitHub account", sub: "alice", answer: account("alice-at-home"), target: "alice-at-home", reason: auth.ReasonOther},
		{name: "the policy file names another account", sub: "erin", answer: account("not-erin"), target: "not-erin", reason: auth.ReasonPinned},
		{name: "taken off the directory in between", sub: "bob", answer: account("bob"), target: "bob", reason: auth.ReasonBlocked, meanwhile: func(f *ssoFixture) {
			_ = f.auth.State.Revocations.Revoke(context.Background(), "bob", f.now.Add(time.Hour))
		}},
		{name: "cancelled at GitHub", sub: "bob", reason: auth.ReasonGitHub, answer: url.Values{"error": {"access_denied"}, "error_description": {"<b>The user\r\nhas denied"}}},
		{name: "a code that GitHub does not take", sub: "bob", reason: auth.ReasonGitHub, answer: url.Values{"code": {"made-up"}}},
		{name: "back after eleven minutes", sub: "bob", answer: account("bob"), reason: auth.ReasonState, meanwhile: func(f *ssoFixture) { f.now = f.now.Add(11 * time.Minute) }},
		{name: "back in another sign-in", sub: "bob", answer: account("bob"), reason: auth.ReasonState, elsewhere: true},
		{name: "the link cannot be written", sub: "bob", answer: account("bob"), target: "bob", reason: auth.ReasonStore, meanwhile: func(f *ssoFixture) {
			f.auth.State.Links = brokenLinks{f.auth.State.Links}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSSOFixture(t)
			_ = f.signIn(t, "alice", []string{"platform"}, "alice")
			var said syncBuffer
			f.srv.authH.Log = slog.New(slog.NewTextHandler(&said, nil))
			asks := f.idpLogin(t, nil, f.idToken(tc.sub, nil, nil)).session
			comes := asks
			if tc.elsewhere {
				comes = f.idpLogin(t, nil, f.idToken("carol", nil, nil)).session
			}
			rec := f.answerLink(t, asks, comes, tc.answer, tc.meanwhile)
			q := saidAtLogin(t, rec)
			if q.Get("error") != "link_refused" || q.Get("reason") != tc.reason || q.Get("request") == "" {
				t.Errorf("the page is told %v, want the reason %s", q, tc.reason)
			}
			if cookieNamed(rec, auth.SessionCookie) != nil {
				t.Error("a refused link gave a session")
			}
			row := f.lastRow(t, "link.refused")
			if !strings.Contains(row.Detail, "reason="+tc.reason) || !strings.Contains(row.Detail, "req="+q.Get("request")) || row.Target != tc.target {
				t.Errorf("audit row = %+v", row)
			}
			if tc.reason != auth.ReasonState && (row.Actor != tc.sub || !strings.Contains(row.Detail, "provider=idp") || q.Get("provider") != "idp") {
				t.Errorf("nobody can tell whose link it was: %+v, %v", row, q)
			}
			if log := said.String(); !strings.Contains(log, tc.reason) || !strings.Contains(log, "request_id="+q.Get("request")) {
				t.Errorf("the log of the server does not say why: %s", log)
			}
			if strings.ContainsAny(row.Detail, "<>\r\n") || strings.Contains(rec.Header().Get("Location"), "denied") {
				t.Errorf("the text of GitHub went on: %q, %q", row.Detail, rec.Header().Get("Location"))
			}
		})
	}
}

func TestAnAccountWithoutAccessIsNotLinked(t *testing.T) {
	t.Parallel()
	f := newOpenFixture(t, rbac.Binding{Provider: auth.LegacyIDPID, GitHubTeam: "acme/web", Role: "viewer"})
	f.auth.Membership = func(_ context.Context, token string) (auth.Membership, error) {
		if token == "tok-ada-at-work" {
			return auth.Membership{Orgs: []string{"acme"}, Teams: []string{"acme/web"}}, nil
		}
		return auth.Membership{}, nil
	}
	ada, _ := f.arrive(t, "ada")
	if q := saidAtLogin(t, f.answerLink(t, ada, ada, account("ada-at-home"), nil)); q.Get("error") != "no_access" {
		t.Fatalf("an account outside the team: %v", q)
	}
	if row := f.lastRow(t, "link.refused"); row.Target != "ada-at-home" || !strings.Contains(row.Detail, "reason=no_access") {
		t.Fatalf("audit row = %+v", row)
	}
	if c, code := f.link(t, ada, "ada-at-work"); code != http.StatusSeeOther || c == nil {
		t.Fatalf("the wrong account of the first try locks the right one out: %d", code)
	}
}

func TestTheLinkAsksWhichAccountOnlyWhenToldTo(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	bob := f.idpLogin(t, nil, f.idToken("bob", nil, nil)).session
	for target, want := range map[string]string{"/auth/link": "", "/auth/link?account=choose": "select_account", "/auth/link?account=consent": ""} {
		rec := do(f.h, http.MethodGet, target, asBrowser(bob))
		at, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || !strings.HasPrefix(at.String(), f.gh.URL+"/login/oauth/authorize?") || at.Query().Get("prompt") != want {
			t.Errorf("%s goes to %v, want the prompt %q", target, at, want)
		}
	}
}

func TestALinkWithoutASignInGoesBackToTheSignInPage(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	for _, target := range []string{"/auth/link", "/auth/link/callback?code=gh-bob&state=x"} {
		if q := saidAtLogin(t, do(f.h, http.MethodGet, target, asBrowser())); q.Get("error") != "link_refused" || q.Get("reason") != auth.ReasonState || q.Get("request") == "" {
			t.Errorf("%s: %v", target, q)
		}
	}
	if row := f.lastRow(t, "link.refused"); row.Actor != "anonymous" {
		t.Errorf("audit row = %+v", row)
	}
	if code := do(f.h, http.MethodGet, "/auth/link", nil).Code; code != http.StatusUnauthorized {
		t.Errorf("a program gets %d, want 401", code)
	}
}

func TestASignInCancelledAtGitHubIsNoRefusalOfTheProvider(t *testing.T) {
	t.Parallel()
	f := newAuthFixture(t)
	h := f.server(t, newFakeHub(), "o/r").Handler()
	rec := do(h, http.MethodGet, "/auth/login", nil)
	at, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	answer := url.Values{"state": {at.Query().Get("state")}, "error": {"access_denied"}}
	q := saidAtLogin(t, do(h, http.MethodGet, "/auth/callback?"+answer.Encode(), asBrowser(cookieNamed(rec, auth.OAuthCookie))))
	if q.Get("error") != "login_failed" || q.Get("reason") != auth.ReasonGitHub || q.Get("provider") != auth.GitHubProvider {
		t.Fatalf("the page is told %v", q)
	}
}
