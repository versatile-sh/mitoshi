package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/tokens"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func (s *fakeStore) tokenStore() model.TokenStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tok == nil {
		mem, err := store.Open("memory")
		if err != nil {
			panic(err)
		}
		s.tok = mem.(model.TokenStore)
	}
	return s.tok
}

func (s *fakeStore) PutToken(ctx context.Context, t model.APIToken) error {
	return s.tokenStore().PutToken(ctx, t)
}

func (s *fakeStore) GetToken(ctx context.Context, id string) (model.APIToken, bool, error) {
	return s.tokenStore().GetToken(ctx, id)
}

func (s *fakeStore) TokenByHash(ctx context.Context, hash string) (model.APIToken, bool, error) {
	return s.tokenStore().TokenByHash(ctx, hash)
}

func (s *fakeStore) ListTokens(ctx context.Context, o model.TokenOwner) ([]model.APIToken, error) {
	return s.tokenStore().ListTokens(ctx, o)
}

func (s *fakeStore) RevokeToken(ctx context.Context, id string, at time.Time) (model.APIToken, bool, error) {
	return s.tokenStore().RevokeToken(ctx, id, at)
}

func (s *fakeStore) RevokeTokensOf(ctx context.Context, o model.TokenOwner, at time.Time) ([]model.APIToken, error) {
	return s.tokenStore().RevokeTokensOf(ctx, o, at)
}

func (s *fakeStore) TouchToken(ctx context.Context, id string, at time.Time, every time.Duration) (bool, error) {
	return s.tokenStore().TouchToken(ctx, id, at, every)
}

func (s *fakeStore) PutServiceAccount(ctx context.Context, sa model.ServiceAccount) (bool, error) {
	return s.tokenStore().PutServiceAccount(ctx, sa)
}

func (s *fakeStore) GetServiceAccount(ctx context.Context, name string) (model.ServiceAccount, bool, error) {
	return s.tokenStore().GetServiceAccount(ctx, name)
}

func (s *fakeStore) ListServiceAccounts(ctx context.Context) ([]model.ServiceAccount, error) {
	return s.tokenStore().ListServiceAccounts(ctx)
}

func (s *fakeStore) DeleteServiceAccount(ctx context.Context, name string, at time.Time) (bool, error) {
	return s.tokenStore().DeleteServiceAccount(ctx, name, at)
}

func tokenCall(f *bindingFixture, c *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", govOrigin)
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func bearerCall(f *bindingFixture, secret, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.7:4000"
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

type issuedToken struct {
	ID     string   `json:"id"`
	Secret string   `json:"secret"`
	Hint   string   `json:"hint"`
	Status string   `json:"status"`
	Scopes []string `json:"scopes"`
	Repos  []string `json:"repos"`
}

func createToken(t *testing.T, f *bindingFixture, c *http.Cookie, body string) issuedToken {
	t.Helper()
	rec := tokenCall(f, c, http.MethodPost, "/api/tokens", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create token: %d %s", rec.Code, rec.Body)
	}
	return decodeIssued(t, rec)
}

func decodeIssued(t *testing.T, rec *httptest.ResponseRecorder) issuedToken {
	t.Helper()
	var out issuedToken
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.Secret, model.TokenPrefix) || len(out.Secret) < 40 {
		t.Fatalf("secret = %q", out.Secret)
	}
	return out
}

func tokenViewer(t *testing.T) (*bindingFixture, *http.Cookie) {
	t.Helper()
	f := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web", "o/api")
	f.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	f.readable["tok-alice|o/web"] = true
	f.readable["tok-alice|o/api"] = true
	return f, login(t, f.authFixture, f.h)
}

func TestAPITokenLifecycleIsAuditedAndRevocable(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	tok := createToken(t, f, c, `{"name":"laptop","scopes":["read"]}`)
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusOK {
		t.Fatalf("read with the token: %d", got)
	}
	list := tokenCall(f, c, http.MethodGet, "/api/tokens", "")
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), tok.Secret) || strings.Contains(list.Body.String(), `"hash"`) {
		t.Fatalf("list leaks the secret or the hash: %d %s", list.Code, list.Body)
	}
	if !strings.Contains(list.Body.String(), `"name":"laptop"`) || !strings.Contains(list.Body.String(), `"last_used_at":"`) {
		t.Fatalf("list lacks the token or its last use: %s", list.Body)
	}
	if rec := tokenCall(f, c, http.MethodDelete, "/api/tokens/"+tok.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("revoked token: %d", got)
	}
	if n := len(govEntries(f.st, "token.create")); n != 1 {
		t.Errorf("token.create entries = %d", n)
	}
	if n := len(govEntries(f.st, "token.revoke")); n != 1 {
		t.Errorf("token.revoke entries = %d", n)
	}
	denied := govEntries(f.st, "token.denied")
	if len(denied) != 1 || !strings.Contains(denied[0].Detail, "reason=revoked") {
		t.Errorf("token.denied entries = %+v", denied)
	}
	for _, e := range f.st.audits {
		if strings.Contains(e.Detail, tok.Secret) || strings.Contains(e.Target, tok.Secret) {
			t.Fatalf("audit entry holds the secret: %+v", e)
		}
	}
}

func TestAPITokenRefusesUnknownMalformedAndOtherPeoplesTokens(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	for _, secret := range []string{"mts_" + strings.Repeat("A", 43), "mts_short"} {
		if got := bearerCall(f, secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusUnauthorized {
			t.Errorf("%q: %d", secret, got)
		}
	}
	tok := createToken(t, f, c, `{"name":"x","scopes":["read"]}`)
	if rec := tokenCall(f, c, http.MethodDelete, "/api/tokens/nope", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id: %d", rec.Code)
	}
	other := f.srv.tokenSvc
	if _, err := other.Revoke(context.Background(), tok.ID, model.TokenOwner{Kind: model.OwnerUser, Name: "mallory"}); err == nil {
		t.Error("another owner revoked the token")
	}
}

func TestAPITokenScopeIsTheCeiling(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	read := createToken(t, f, c, `{"name":"r","scopes":["read"]}`)
	ingest := createToken(t, f, c, `{"name":"i","scopes":["ingest"]}`)
	admin := createToken(t, f, c, `{"name":"a","scopes":["admin"]}`)
	for _, tc := range []struct {
		name         string
		secret       string
		method, path string
		want         int
	}{
		{"read reads", read.Secret, http.MethodGet, "/api/runs?repo=o/web", http.StatusOK},
		{"read cannot write", read.Secret, http.MethodPost, "/api/settings/cache/clear", http.StatusForbidden},
		{"read stays out of admin", read.Secret, http.MethodGet, "/api/admin/access", http.StatusForbidden},
		{"ingest reads nothing", ingest.Secret, http.MethodGet, "/api/runs?repo=o/web", http.StatusForbidden},
		{"admin scope is capped by the viewer role", admin.Secret, http.MethodGet, "/api/admin/access", http.StatusNotFound},
		{"admin scope reads like the owner", admin.Secret, http.MethodGet, "/api/runs?repo=o/web", http.StatusOK},
		{"a token never lists tokens", admin.Secret, http.MethodGet, "/api/tokens", http.StatusForbidden},
		{"a token never mints tokens", admin.Secret, http.MethodPost, "/api/tokens", http.StatusForbidden},
	} {
		if got := bearerCall(f, tc.secret, tc.method, tc.path, "{}").Code; got != tc.want {
			t.Errorf("%s: %s %s = %d, want %d", tc.name, tc.method, tc.path, got, tc.want)
		}
	}
	if len(govEntries(f.st, "token.denied")) < 3 {
		t.Errorf("scope denials were not audited: %v", f.st.auditActions())
	}
}

func TestAPITokenRepoRestriction(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	tok := createToken(t, f, c, `{"name":"web only","scopes":["read"],"repos":["O/Web"]}`)
	if len(tok.Repos) != 1 || tok.Repos[0] != "o/web" {
		t.Fatalf("repos = %v", tok.Repos)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusOK {
		t.Errorf("inside the limit: %d", got)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/api", "").Code; got != http.StatusNotFound {
		t.Errorf("outside the limit: %d", got)
	}
	var found bool
	for _, e := range govEntries(f.st, "token.denied") {
		found = found || strings.Contains(e.Detail, "reason=repo_not_allowed")
	}
	if !found {
		t.Error("the repository refusal was not audited")
	}
}

func TestAPITokenCreationRules(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	for name, body := range map[string]string{
		"no name":       `{"scopes":["read"]}`,
		"no scope":      `{"name":"x"}`,
		"bad scope":     `{"name":"x","scopes":["root"]}`,
		"bad repo":      `{"name":"x","scopes":["read"],"repos":["web"]}`,
		"past the max":  `{"name":"x","scopes":["read"],"expires_in_days":4000}`,
		"negative days": `{"name":"x","scopes":["read"],"expires_in_days":-1}`,
		"unknown field": `{"name":"x","scopes":["read"],"owner":"bob"}`,
	} {
		if rec := tokenCall(f, c, http.MethodPost, "/api/tokens", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := tokenCall(f, nil, http.MethodPost, "/api/tokens", `{"name":"x","scopes":["read"]}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/tokens", strings.NewReader(`{"name":"x","scopes":["read"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(c)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("foreign origin: %d", rec.Code)
	}
	if len(f.st.audits) > 0 && len(govEntries(f.st, "token.create")) != 0 {
		t.Error("a refused request was recorded as a creation")
	}
}

func TestAPITokenLimitPerOwner(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	for i := 0; i < model.MaxTokensPerOwner; i++ {
		createToken(t, f, c, `{"name":"n","scopes":["read"]}`)
	}
	if rec := tokenCall(f, c, http.MethodPost, "/api/tokens", `{"name":"over","scopes":["read"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("over the limit: %d %s", rec.Code, rec.Body)
	}
}

func TestAPITokenDiesWhenTheOwnerLosesAccess(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	tok := createToken(t, f, c, `{"name":"x","scopes":["read"]}`)
	f.setMember(auth.Membership{}, nil)
	f.now = f.now.Add(10 * time.Minute)
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("after the owner lost every binding: %d", got)
	}
}

func TestAdminListsAndRevokesEveryToken(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	f.readable["tok-alice|o/web"] = true
	tok := createToken(t, f, c, `{"name":"mine","scopes":["read"]}`)
	list := tokenCall(f, c, http.MethodGet, "/api/admin/tokens", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"name":"mine"`) {
		t.Fatalf("admin list: %d %s", list.Code, list.Body)
	}
	if rec := tokenCall(f, c, http.MethodDelete, "/api/admin/tokens/"+tok.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("admin revoke: %d %s", rec.Code, rec.Body)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusUnauthorized {
		t.Errorf("after the admin revoke: %d", got)
	}
	v, vc := tokenViewer(t)
	if rec := tokenCall(v, vc, http.MethodGet, "/api/admin/tokens", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a viewer lists every token: %d", rec.Code)
	}
}

func TestServiceAccountActsWithItsRoleAndDiesWithIt(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	put := tokenCall(f, c, http.MethodPut, "/api/admin/service-accounts/ci-bot", `{"role":"viewer","repos":["o/web"],"description":"nightly"}`)
	if put.Code != http.StatusCreated {
		t.Fatalf("create account: %d %s", put.Code, put.Body)
	}
	if rec := tokenCall(f, c, http.MethodPut, "/api/admin/service-accounts/ci-bot", `{"role":"viewer","repos":["o/web"],"description":"nightly"}`); rec.Code != http.StatusOK {
		t.Fatalf("update account: %d", rec.Code)
	}
	if rec := tokenCall(f, c, http.MethodPut, "/api/admin/service-accounts/bad.name", `{"role":"viewer"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad name: %d", rec.Code)
	}
	if rec := tokenCall(f, c, http.MethodPut, "/api/admin/service-accounts/ci-bot", `{"role":"superuser"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad role: %d", rec.Code)
	}
	mint := tokenCall(f, c, http.MethodPost, "/api/admin/service-accounts/ci-bot/tokens", `{"name":"nightly","scopes":["read"]}`)
	if mint.Code != http.StatusCreated {
		t.Fatalf("mint: %d %s", mint.Code, mint.Body)
	}
	var tok issuedToken
	_ = json.Unmarshal(mint.Body.Bytes(), &tok)
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusOK {
		t.Errorf("service account inside its binding: %d", got)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/api", "").Code; got != http.StatusNotFound {
		t.Errorf("service account outside its binding: %d", got)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/admin/access", "").Code; got != http.StatusForbidden {
		t.Errorf("service account read token on an admin route: %d", got)
	}
	if rec := tokenCall(f, c, http.MethodDelete, "/api/admin/service-accounts/ci-bot", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete account: %d", rec.Code)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusUnauthorized {
		t.Errorf("token of a deleted account: %d", got)
	}
	for _, a := range []string{"serviceaccount.create", "serviceaccount.update", "serviceaccount.delete", "token.create"} {
		if len(govEntries(f.st, a)) == 0 {
			t.Errorf("no %s audit entry in %v", a, f.st.auditActions())
		}
	}
}

func ingestFixture(t *testing.T) (*Server, *fakeStore) {
	t.Helper()
	st := &fakeStore{}
	s := New(Deps{Hub: newFakeHub(), UI: testUI, Store: st}, Options{Mode: core.ModeLocal, Repos: []string{"o/*"}, IngestToken: "shared-secret"})
	return s, st
}

func ingestTokenFor(t *testing.T, s *Server, scopes []string, repos []string) string {
	t.Helper()
	ctx := context.Background()
	if _, _, err := s.tokenSvc.PutServiceAccount(ctx, tokens.AccountInput{Name: "ci", Role: "viewer", CreatedBy: "admin"}); err != nil {
		t.Fatal(err)
	}
	issued, err := s.tokenSvc.Create(ctx, tokens.CreateInput{Name: "ci", OwnerKind: model.OwnerService, Owner: "ci", CreatedBy: "admin", Scopes: scopes, Repos: repos})
	if err != nil {
		t.Fatal(err)
	}
	return issued.Secret
}

func TestIngestScopedTokenWorksWhereTheSharedTokenDoes(t *testing.T) {
	t.Parallel()
	s, _ := ingestFixture(t)
	h := s.Handler()
	body := func() *bytes.Reader { return ndjson(`{"job_id":1}`) }
	if rec := postIngest(h, "/api/ingest?repo=o/r&run_id=5&run_attempt=1", "shared-secret", body()); rec.Code >= 400 {
		t.Fatalf("shared token: %d", rec.Code)
	}
	all := ingestTokenFor(t, s, []string{"ingest"}, nil)
	if rec := postIngest(h, "/api/ingest?repo=o/r&run_id=5&run_attempt=1", all, body()); rec.Code >= 400 {
		t.Fatalf("ingest token: %d %s", rec.Code, rec.Body)
	}
	limited := ingestTokenFor(t, s, []string{"ingest"}, []string{"o/web"})
	if rec := postIngest(h, "/api/ingest?repo=o/r&run_id=5&run_attempt=1", limited, body()); rec.Code != http.StatusForbidden {
		t.Errorf("repo outside the limit: %d", rec.Code)
	}
	if rec := postIngest(h, "/api/ingest?repo=o/web&run_id=5&run_attempt=1", limited, body()); rec.Code >= 400 {
		t.Errorf("repo inside the limit: %d %s", rec.Code, rec.Body)
	}
	readOnly := ingestTokenFor(t, s, []string{"read"}, nil)
	if rec := postIngest(h, "/api/ingest?repo=o/r&run_id=5&run_attempt=1", readOnly, body()); rec.Code != http.StatusUnauthorized {
		t.Errorf("read token on ingest: %d", rec.Code)
	}
	if rec := postIngest(h, "/api/ingest?repo=o/r&run_id=5&run_attempt=1", "mts_"+strings.Repeat("Z", 43), body()); rec.Code != http.StatusUnauthorized {
		t.Errorf("unknown token on ingest: %d", rec.Code)
	}
}

func TestAdminScopedTokenCannotManageTokensOrServiceAccounts(t *testing.T) {
	t.Parallel()
	f, c := govAdmin(t)
	f.readable["tok-alice|o/web"] = true
	admin := createToken(t, f, c, `{"name":"a","scopes":["admin"]}`)
	other := createToken(t, f, c, `{"name":"victim","scopes":["read"]}`)
	if rec := tokenCall(f, c, http.MethodPut, "/api/admin/service-accounts/ci-bot", `{"role":"viewer"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create account with the session: %d %s", rec.Code, rec.Body)
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/admin/service-accounts/ci-bot/tokens", `{"name":"mint","scopes":["admin"]}`},
		{http.MethodPut, "/api/admin/service-accounts/ci-bot", `{"role":"admin"}`},
		{http.MethodDelete, "/api/admin/service-accounts/ci-bot", ""},
		{http.MethodGet, "/api/admin/service-accounts", ""},
		{http.MethodGet, "/api/admin/tokens", ""},
		{http.MethodDelete, "/api/admin/tokens/" + other.ID, ""},
	} {
		if got := bearerCall(f, admin.Secret, tc.method, tc.path, tc.body).Code; got != http.StatusForbidden {
			t.Errorf("%s %s with an admin token = %d, want 403", tc.method, tc.path, got)
		}
	}
	if got := bearerCall(f, other.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusOK {
		t.Errorf("the other token was revoked by an admin token: %d", got)
	}
	list := tokenCall(f, c, http.MethodGet, "/api/admin/tokens", "")
	if strings.Contains(list.Body.String(), `"name":"mint"`) {
		t.Errorf("an admin token minted a service account token: %s", list.Body)
	}
}

func TestDeniedTokenUseNamesTheTokenAndNeverLeaksASecret(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	tok := createToken(t, f, c, `{"name":"laptop","scopes":["read"]}`)
	if rec := tokenCall(f, c, http.MethodDelete, "/api/tokens/"+tok.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if got := bearerCall(f, tok.Secret, http.MethodGet, "/api/runs?repo=o/web", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("revoked token: %d", got)
	}
	denied := govEntries(f.st, "token.denied")
	if len(denied) != 1 || denied[0].Target != tok.ID || denied[0].Actor == "anonymous" || !strings.Contains(denied[0].Detail, "reason=revoked") {
		t.Fatalf("denial does not name the token and its owner: %+v", denied)
	}
	stored, _, err := f.srv.tokenSvc.Get(context.Background(), tok.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range f.st.audits {
		for _, v := range []string{e.Actor, e.Target, e.Detail} {
			if strings.Contains(v, tok.Secret) || strings.Contains(v, model.TokenPrefix) || strings.Contains(v, stored.Hash) {
				t.Fatalf("audit entry holds a secret or a hash: %+v", e)
			}
		}
	}
}

func TestUserIngestTokenDiesWhenTheOwnerLosesAccess(t *testing.T) {
	t.Parallel()
	f, c := tokenViewer(t)
	tok := createToken(t, f, c, `{"name":"ci","scopes":["ingest"]}`)
	ingest := func() int {
		return postIngest(f.h, "/api/ingest?repo=o/web&run_id=5&run_attempt=1", tok.Secret, ndjson(`{"job_id":1}`)).Code
	}
	if got := ingest(); got >= 400 {
		t.Fatalf("before the owner lost access: %d", got)
	}
	f.setMember(auth.Membership{}, nil)
	f.now = f.now.Add(10 * time.Minute)
	if got := ingest(); got != http.StatusUnauthorized {
		t.Fatalf("after the owner lost every binding: %d", got)
	}
}
