package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func ssoCookieCall(f *ssoFixture, c *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", ssoPublicURL)
	req.AddCookie(c)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func ssoIngestToken(t *testing.T, f *ssoFixture, c *http.Cookie) issuedToken {
	t.Helper()
	rec := ssoCookieCall(f, c, http.MethodPost, "/api/tokens", `{"name":"ci","scopes":["ingest"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create ingest token: %d %s", rec.Code, rec.Body)
	}
	return decodeIssued(t, rec)
}

func ssoIngest(f *ssoFixture, secret string) int {
	return postIngest(f.h, "/api/ingest?repo=o/web&run_id=5&run_attempt=1", secret, ndjson(`{"job_id":1}`)).Code
}

func ownerTokensRevoked(t *testing.T, f *ssoFixture, owner string) []model.APIToken {
	t.Helper()
	list, err := f.srv.tokenSvc.List(context.Background(), model.TokenOwner{Kind: model.OwnerUser, Name: owner})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestIngestTokenDiesWithScimDeprovision(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		kill func(t *testing.T, f *ssoFixture, id string)
	}{
		{"patch active false", func(t *testing.T, f *ssoFixture, id string) {
			scimOK(t, f, "PATCH", "/scim/v2/Users/"+id, `{"Operations":[{"op":"replace","value":{"active":false}}]}`, 200)
		}},
		{"delete", func(t *testing.T, f *ssoFixture, id string) {
			scimOK(t, f, "DELETE", "/scim/v2/Users/"+id, "", 204)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newSSOFixtureWith(t, ssoSystemPolicy)
			alice := f.signIn(t, "alice", []string{"contractors"}, "alice")
			bystander := f.signIn(t, "carol", []string{"contractors"}, "carol")
			admin := f.signIn(t, "bob", []string{"platform"}, "bob")
			f.allow("alice", "o/web")
			f.allow("carol", "o/web")
			f.allow("bob", "o/web")
			tok := ssoIngestToken(t, f, alice)
			kept := ssoIngestToken(t, f, bystander)
			id := scimUser(t, f, "alice@corp.example", "ext-a")
			scimUser(t, f, "carol@corp.example", "ext-c")
			if got := ssoIngest(f, tok.Secret); got >= 400 {
				t.Fatalf("before deprovision: %d", got)
			}
			tc.kill(t, f, id)
			if got := ssoIngest(f, tok.Secret); got != http.StatusUnauthorized {
				t.Fatalf("ingest token survived deprovision: %d", got)
			}
			if got := ssoIngest(f, kept.Secret); got >= 400 {
				t.Fatalf("another person's token was revoked: %d", got)
			}
			for _, tk := range ownerTokensRevoked(t, f, "alice") {
				if tk.RevokedAt == nil {
					t.Errorf("token %s of the deprovisioned owner is not revoked", tk.ID)
				}
			}
			list := ssoCookieCall(f, admin, http.MethodGet, "/api/admin/tokens", "")
			if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"status":"revoked"`) {
				t.Fatalf("admin list does not show the revoked token: %d %s", list.Code, list.Body)
			}
			var found bool
			for _, r := range f.auditRows(t, "_system") {
				if r.Action == "token.revoke" && r.Target == tok.ID && strings.Contains(r.Detail, "reason=owner_deprovisioned") {
					found = true
				}
			}
			if !found {
				t.Errorf("no token.revoke audit with reason=owner_deprovisioned for %s", tok.ID)
			}
		})
	}
}

func TestAccessRevokeLoginRevokesTheOwnersTokens(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	alice := f.signIn(t, "alice", []string{"contractors"}, "alice")
	admin := f.signIn(t, "bob", []string{"platform"}, "bob")
	f.allow("alice", "o/web")
	f.allow("bob", "o/web")
	tok := ssoIngestToken(t, f, alice)
	if got := ssoIngest(f, tok.Secret); got >= 400 {
		t.Fatalf("before revoke: %d", got)
	}
	if rec := ssoCookieCall(f, admin, http.MethodPost, "/api/admin/access/revoke", `{"login":"alice"}`); rec.Code != http.StatusOK {
		t.Fatalf("revoke login: %d %s", rec.Code, rec.Body)
	}
	if got := ssoIngest(f, tok.Secret); got != http.StatusUnauthorized {
		t.Fatalf("ingest token survived revoke login: %d", got)
	}
	for _, tk := range ownerTokensRevoked(t, f, "alice") {
		if tk.RevokedAt == nil {
			t.Errorf("token %s not revoked", tk.ID)
		}
	}
}
