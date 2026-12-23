package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/tokens"
	"github.com/versatile-sh/mitoshi/internal/store"
)

type noRoomInTheLog struct{ model.Store }

func (noRoomInTheLog) Audit(context.Context, model.AuditEntry) error {
	return errors.New("the disk is full")
}

func pairOf(login, issuer, sub string) string {
	raw, _ := json.Marshal(map[string]string{"login": login, "issuer": issuer, "sub": sub})
	return string(raw)
}

func (f *ssoFixture) linksShown(t *testing.T, c *http.Cookie, search string) []string {
	t.Helper()
	rec := ssoCookieCall(f, c, http.MethodGet, "/api/admin/access/links?q="+search, "")
	var doc struct {
		Links []struct {
			Login, Provider, Issuer, Sub string
			Since                        time.Time
		}
		More bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != http.StatusOK || doc.More {
		t.Fatalf("links: %d %s", rec.Code, rec.Body)
	}
	var out []string
	for _, l := range doc.Links {
		if l.Issuer != f.idp.URL || l.Provider != f.auth.ProviderOf(f.idp.URL) || !l.Since.Equal(f.now) {
			t.Errorf("link = %+v", l)
		}
		out = append(out, l.Login+"="+l.Sub)
	}
	return out
}

func TestAReleasedAccountGoesToThePersonWhoHasIt(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	admin := f.signIn(t, "bob", []string{"platform"}, "bob")
	old := f.signIn(t, "alice", []string{"contractors"}, "alice")
	f.allow("alice", "o/web")
	token := ssoIngestToken(t, f, old)
	made := f.idpLogin(t, nil, f.idToken("alice-made-again", []string{"contractors"}, nil)).session
	if q := saidAtLogin(t, f.answerLink(t, made, made, account("alice"), nil)); q.Get("reason") != auth.ReasonTaken {
		t.Fatalf("a second person took the account: %v", q)
	}
	f.auth.Providers = []auth.ProviderInfo{{ID: "partner", DisplayName: "Partner", Issuer: "https://other.example"}, {ID: "company", DisplayName: "Company", Issuer: f.idp.URL}}
	if name, none := f.auth.ProviderOf(f.idp.URL), f.auth.ProviderOf(""); name != "Company" || none != "" {
		t.Fatalf("the provider of the links = %q, of no issuer %q", name, none)
	}
	if got := f.linksShown(t, admin, "ALI"); strings.Join(got, " ") != "alice=alice" {
		t.Fatalf("links = %v", got)
	}
	if got := f.linksShown(t, admin, ""); len(got) != 2 {
		t.Fatalf("links = %v", got)
	}
	rec := ssoCookieCall(f, admin, http.MethodPost, "/api/admin/access/release", pairOf("Alice", f.idp.URL, "alice"))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"sessions":2}` {
		t.Fatalf("release: %d %s", rec.Code, rec.Body)
	}
	if got := f.get("/api/runs?repo=o/web", old).Code; got != http.StatusUnauthorized {
		t.Fatalf("the session of the released account answers %d", got)
	}
	if kept := ownerTokensRevoked(t, f, "alice"); len(kept) != 1 || kept[0].RevokedAt == nil || ssoIngest(f, token.Secret) != http.StatusUnauthorized {
		t.Fatalf("the token of the released account lives: %+v", kept)
	}
	if got := f.linksShown(t, admin, "ali"); got != nil {
		t.Fatalf("links after the release = %v", got)
	}
	now, code := f.link(t, made, "alice")
	if code != http.StatusSeeOther || now == nil || f.get("/api/runs?repo=o/web", now).Code != http.StatusOK {
		t.Fatalf("the person who has the account could not link it: %d", code)
	}
	if row := f.lastRow(t, auth.ActionRelease); row.Actor != "bob/bob" || row.Target != "alice" || !strings.HasPrefix(row.Detail, "issuer="+f.idp.URL+` subject="alice"`) {
		t.Errorf("audit row = %+v", row)
	}
	if rec := ssoCookieCall(f, admin, http.MethodPost, "/api/admin/access/release", pairOf("alice", f.idp.URL, "alice")); rec.Code != http.StatusNotFound {
		t.Errorf("a link that is gone: %d", rec.Code)
	}
}

func TestALinkIsReleasedOnlyByAnAdminAndOnTheRecord(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	admin := f.signIn(t, "bob", []string{"platform"}, "bob")
	other := f.signIn(t, "alice", []string{"contractors"}, "alice")
	pair := pairOf("alice", f.idp.URL, "alice")
	const release, links = "/api/admin/access/release", "/api/admin/access/links"
	for _, c := range []struct {
		why, method, path, body string
		who                     *http.Cookie
		origin                  string
		want                    int
	}{
		{"nobody reads", http.MethodGet, links, "", nil, "", http.StatusUnauthorized},
		{"nobody releases", http.MethodPost, release, pair, nil, ssoPublicURL, http.StatusUnauthorized},
		{"a person without the right reads", http.MethodGet, links, "", other, "", http.StatusNotFound},
		{"a person without the right releases", http.MethodPost, release, pair, other, ssoPublicURL, http.StatusNotFound},
		{"another site", http.MethodPost, release, pair, admin, "https://elsewhere.example", http.StatusForbidden},
		{"no subject", http.MethodPost, release, pairOf("alice", f.idp.URL, ""), admin, ssoPublicURL, http.StatusBadRequest},
		{"no account", http.MethodPost, release, pairOf(" ", f.idp.URL, "alice"), admin, ssoPublicURL, http.StatusBadRequest},
		{"an unknown field", http.MethodPost, release, `{"login":"alice","all":true}`, admin, ssoPublicURL, http.StatusBadRequest},
		{"another issuer", http.MethodPost, release, pairOf("alice", "https://other.example", "alice"), admin, ssoPublicURL, http.StatusNotFound},
		{"another subject", http.MethodPost, release, pairOf("alice", f.idp.URL, "bob"), admin, ssoPublicURL, http.StatusNotFound},
		{"a long search", http.MethodGet, links + "?q=" + strings.Repeat("a", 201), "", admin, "", http.StatusBadRequest},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if c.who != nil {
			req.AddCookie(c.who)
		}
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, want %d: %s", c.why, rec.Code, c.want, rec.Body)
		}
	}
	f.srv.auditW.Store = noRoomInTheLog{f.store}
	if rec := ssoCookieCall(f, admin, http.MethodPost, release, pair); rec.Code != http.StatusInternalServerError {
		t.Errorf("a release that is not recorded: %d", rec.Code)
	}
	if got := f.linksShown(t, admin, "alice"); len(got) != 1 {
		t.Errorf("links = %v, want the one of alice untouched", got)
	}
}

func TestOnePersonOfTwoClientsHasOneLink(t *testing.T) {
	t.Parallel()
	f := newSSOFixture(t)
	first := f.signIn(t, "alice", []string{"contractors"}, "alice")
	f.auth.IDP = nil
	if first == nil || f.lastRow(t, "link").Target != "alice" {
		t.Fatal("alice is not linked")
	}
	ctx := context.Background()
	for why, l := range map[string]state.Link{
		"the same person through another client": {Issuer: f.idp.URL, Subject: "alice", Login: "alice"},
		"the same subject at another issuer":     {Issuer: "https://other.example", Subject: "alice", Login: "alice-of-the-other"},
	} {
		if err := f.auth.State.Links.Bind(ctx, l); err != nil {
			t.Errorf("%s: %v", why, err)
		}
	}
}

func accessCommand(args ...string) (code int, out, errs string) {
	var o, e bytes.Buffer
	code = MainAccess(context.Background(), args, &o, &e)
	return code, o.String(), e.String()
}

func sharedConfig(t *testing.T, dsn, mode, issuer string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"listen": "127.0.0.1:0", "public_url": "https://ci.example.test", "store": dsn, "repos": []string{"o/web"},
		"session_key_env": "MITOSHI_SESSION_KEY",
		"github": map[string]any{
			"app_id": 5, "installation_id": 7, "private_key_file": "/nowhere/app.pem", "client_id": "cid",
			"client_secret_env": "MITOSHI_CLIENT_SECRET", "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET",
		},
		"auth": map[string]any{
			"providers": []any{map[string]any{"id": "company", "kind": "oidc", "display_name": "Company", "issuer": issuer, "client_id": "mitoshi", "client_secret_env": "COMPANY_SECRET"}},
			"bindings":  []any{map[string]any{"provider": "company", "group": "platform", "role": "admin"}},
		},
		"platform": map[string]any{"mode": mode, "leader": map[string]any{"enabled": mode == "ha"}, "bus": map[string]any{"enabled": mode == "ha"}},
	})
	path := filepath.Join(t.TempDir(), "server.json")
	if err != nil || os.WriteFile(path, raw, 0o600) != nil {
		t.Fatal("the configuration was not written")
	}
	return path
}

func TestTheCommandReleasesTheLinksOfAProvider(t *testing.T) {
	dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("MITOSHI_TEST_POSTGRES_DSN not set")
	}
	mark := strings.ToLower(rand.Text()[:8])
	issuer, other := "https://sso.example.test/realms/"+mark, "https://partner.example.test/"+mark
	path, shared, ctx := sharedConfig(t, dsn, "ha", issuer), postgresStatesForTest(t, dsn), context.Background()
	for i, l := range []state.Link{{Issuer: issuer, Subject: "vera", Login: "vera-" + mark}, {Issuer: issuer, Subject: "tess", Login: "tess-" + mark}, {Issuer: other, Subject: "vera", Login: "dora-" + mark}} {
		l.Since = time.Date(2026, 12, 1+i, 0, 0, 0, 0, time.UTC)
		if err := shared.Links.Bind(ctx, l); err != nil {
			t.Fatal(err)
		}
		if err := shared.Sessions.Put(ctx, state.Session{ID: l.Login, Login: l.Login, Sub: l.Subject, Exp: time.Now().Add(time.Hour), Seen: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	maker := tokens.New(tokens.Config{Store: st.(model.TokenStore)})
	if _, err := maker.Create(ctx, tokens.CreateInput{Name: "ci", OwnerKind: model.OwnerUser, Owner: "vera-" + mark, CreatedBy: "vera-" + mark, Scopes: []string{model.ScopeRead}}); err != nil {
		t.Fatal(err)
	}
	left := func() string {
		var out []string
		for _, who := range []string{"vera", "tess", "dora"} {
			links, err := shared.Links.Find(ctx, state.LinkQuery{Login: who + "-" + mark})
			_, in, err2 := shared.Sessions.Get(ctx, who+"-"+mark, time.Now())
			if err != nil || err2 != nil || (len(links) == 1) != in {
				t.Fatalf("%s: links %v, a session %v, %v %v", who, links, in, err, err2)
			}
			if in {
				out = append(out, who)
			}
		}
		return strings.Join(out, " ")
	}
	code, out, errs := accessCommand("release", "--config", path, "--provider", "company")
	want := fmt.Sprintf("  tess-%[1]s is linked to tess of %[2]s since 2026-12-02\n  vera-%[1]s is linked to vera of %[2]s since 2026-12-01\nnothing was changed; ", mark, issuer)
	if code != 0 || !strings.HasPrefix(out, want) || errs != "" || left() != "vera tess dora" {
		t.Fatalf("a look: %d %q %q, left %s", code, out, errs, left())
	}
	if code, out, errs = accessCommand("release", "--config", path, "--provider", "company", "--apply"); code != 0 || out != "released: 2, sessions ended: 2, API tokens revoked: 1\n" || left() != "dora" {
		t.Fatalf("the release: %d %q %q, left %s", code, out, errs, left())
	}
	if code, _, errs = accessCommand("release", "--config", path, "--provider", "company", "--apply"); code != 1 || errs != "mitoshi: access: there is no such link\n" {
		t.Errorf("a second time: %d %q", code, errs)
	}
	if code, _, _ = accessCommand("release", "--config", path, "--provider", issuer, "--user", "dora-"+mark, "--apply"); code != 1 || left() != "dora" {
		t.Errorf("an account of another provider: %d, left %q", code, left())
	}
	if code, out, errs = accessCommand("release", "--config", path, "--user", "Dora-"+mark, "--apply"); code != 0 || left() != "" {
		t.Errorf("one account: %d %q %q, left %q", code, out, errs, left())
	}
	rows, err := st.(store.Reader).AuditEntries(ctx, rbac.SystemTenant)
	if err != nil {
		t.Fatal(err)
	}
	said, ended := map[string]string{}, ""
	for _, r := range rows {
		switch {
		case r.Actor != "operator":
		case r.Action == auth.ActionRelease:
			said[strings.TrimSuffix(r.Target, "-"+mark)] = r.Detail
		case r.Action == tokens.ActionRevoke && strings.Contains(r.Detail, mark):
			ended = r.Detail
		}
	}
	if said["vera"] != `issuer=`+issuer+` subject="vera" via=command` || said["tess"] == "" || said["dora"] == "" {
		t.Errorf("audit rows = %v", said)
	}
	if ended != "name=ci owner=user:vera-"+mark+" reason=owner_deprovisioned via=command" {
		t.Errorf("audit row of the token = %q", ended)
	}
}

func TestTheAccessCommandSaysWhatItNeeds(t *testing.T) {
	t.Parallel()
	alone := sharedConfig(t, "memory", "single", "https://sso.example.test")
	for args, want := range map[string]string{
		"":                            "say what to do: explain or release.",
		"forget":                      "say what to do: explain or release.",
		"release":                     "it needs --config <file>, and --user <login> or --provider <id>.",
		"release --config " + alone:   "it needs --user <login> or --provider <id>.",
		"release --user x --repo o/r": "mitoshi access release has no flag --repo.",
		"explain --apply":             "mitoshi access explain has no flag --apply.",
		"explain --user x":            "it needs --config <file> and --repo <owner/name>.",
		"release --config " + alone + " --user x": "this server keeps the links in its memory",
	} {
		if code, out, errs := accessCommand(strings.Fields(args)...); code == 0 || out != "" || !strings.Contains(errs, want) {
			t.Errorf("mitoshi access %s: %d %q %q, want %q", args, code, out, errs, want)
		}
	}
}
