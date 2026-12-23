package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/state"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	keycloakURLEnv  = "MITOSHI_TEST_KEYCLOAK_URL"
	byGroup         = "keycloak"
	byFactor        = "keycloak-otp"
	logoutArrives   = 20 * time.Second
	keycloakAnswers = 30 * time.Second
)

type keycloakRun struct {
	realm  realmDoc
	server string
	public string
	second string
	github string
	mark   string
	admin  *realmAdmin
	store  model.Store
	log    syncBuffer
	ahead  atomic.Int64
	seats  atomic.Int64
}

func (k *keycloakRun) now() time.Time { return time.Now().Add(time.Duration(k.ahead.Load())) }

func (k *keycloakRun) gitHubAccount(person string) string { return person + "-" + k.mark }

func (k *keycloakRun) provider(t *testing.T, id string, change func(*oidc.IDP)) *oidc.IDP {
	t.Helper()
	conf := auth.ProviderConfig{
		ID: id, Kind: "keycloak", Issuer: k.server + "/realms/" + k.realm.Realm, ClientID: "mitoshi", GroupsClaim: "groups",
		Scopes: []string{"openid", "email", "profile"}, Logout: auth.LogoutProvider,
	}
	if id == byFactor {
		conf.ClientID, conf.GroupsClaim, conf.Require = "mitoshi-otp", "realm_access.roles", auth.LevelConfig{AMR: []string{"otp"}}
	}
	p := oidc.New(conf, secrets.Fixed(k.realm.client(t, conf.ClientID).Secret), k.public)
	p.Now = k.now
	if change != nil {
		change(p)
	}
	return p
}

type signedReader string

func (r signedReader) GetJSON(_ context.Context, path string, v any) error {
	switch path {
	case "/user":
		return json.Unmarshal(fmt.Appendf(nil, `{"login":%q}`, strings.TrimPrefix(string(r), "tok-")), v)
	case "/repos/o/web":
		return json.Unmarshal([]byte(`{"full_name":"o/web","visibility":"private","topics":[]}`), v)
	}
	return errors.New("not found")
}

func gitHubStandIn(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login/oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		who, err := r.Cookie("gh_login")
		if err != nil {
			http.Error(w, "nobody is signed in", http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {"gh-" + who.Value}, "state": {q.Get("state")}}.Encode(), http.StatusFound)
	})
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		login, ok := strings.CutPrefix(r.PostForm.Get("code"), "gh-")
		if !ok || r.PostForm.Get("code_verifier") == "" {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-" + login})
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s.URL
}

func (k *keycloakRun) replica(t *testing.T, name string, shared *state.Stores) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(&k.log, nil)).With("replica", name)
	bindings, err := rbac.NewBindingStore([]rbac.Binding{
		{Provider: byGroup, Group: "platform", Role: "admin"},
		{Provider: byGroup, Group: "quality", Role: "viewer"},
		{Provider: byFactor, Group: "ci-viewer", Role: "viewer"},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	a := &auth.Auth{
		Keys: secrets.FixedRing(testKey), ClientID: "cid", ClientSecret: secrets.Fixed("csecret"), PublicURL: k.public, WebBase: k.github,
		Now: k.now, State: shared, Log: log, Bindings: bindings, NewClient: func(token string) core.RepoReader { return signedReader(token) },
		IDPs: map[string]auth.IdentityProvider{byGroup: k.provider(t, byGroup, nil), byFactor: k.provider(t, byFactor, nil)},
	}
	policy := rbac.BindingsPolicy()
	return New(Deps{Hub: newFakeHub(), UI: testUI, Now: k.now, Logger: log, Store: k.store}, Options{
		Mode: core.ModeServer, Auth: a, Policy: policy, Authz: &guard.PolicyAuthorizer{Auth: a, Policy: policy}, PublicURL: k.public, State: shared,
		Repos: []string{"o/web"}, SCIMToken: secrets.Fixed(ssoScimToken), SCIMProvider: byGroup, TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
	}).Handler()
}

func sharedStates(t *testing.T) (first, second *state.Stores) {
	t.Helper()
	if dsn := os.Getenv("MITOSHI_TEST_POSTGRES_DSN"); dsn != "" {
		return postgresStatesForTest(t, dsn), postgresStatesForTest(t, dsn)
	}
	one := state.NewMemory()
	return one, one
}

func newKeycloakRun(t *testing.T, server string, first, second *state.Stores) *keycloakRun {
	t.Helper()
	doc := readRealm(t)
	k := &keycloakRun{realm: doc, server: strings.TrimRight(server, "/"), github: gitHubStandIn(t), mark: strings.ToLower(rand.Text()[:8])}
	k.admin = &realmAdmin{server: k.server, realm: doc.Realm, who: doc.person(t, "root"), client: ownClient(nil)}
	var err error
	if k.store, err = store.Open("memory"); err != nil {
		t.Fatal(err)
	}
	one, two := httptest.NewUnstartedServer(nil), httptest.NewUnstartedServer(nil)
	k.public, k.second = "http://"+one.Listener.Addr().String(), "http://"+two.Listener.Addr().String()
	one.Config.Handler, two.Config.Handler = k.replica(t, "first", first), k.replica(t, "second", second)
	one.Start()
	two.Start()
	t.Cleanup(one.Close)
	t.Cleanup(two.Close)
	k.admin.register(t, "mitoshi", byGroup, k.public)
	k.admin.register(t, "mitoshi-otp", byFactor, k.public)
	k.admin.nameFactors(t)
	return k
}

func (k *keycloakRun) browser(person string) *testBrowser {
	return newTestBrowser(k.public, fmt.Sprintf("198.51.100.%d", k.seats.Add(1)), k.gitHubAccount(person))
}

func (k *keycloakRun) showsItsLog(t *testing.T) {
	t.Helper()
	before := len(k.log.String())
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("the servers wrote:\n%s", k.log.String()[before:])
		}
	})
}

func (k *keycloakRun) signIn(t *testing.T, b *testBrowser, provider, name string) testPage {
	t.Helper()
	who := k.realm.person(t, name)
	return b.answer(t, b.open(t, http.MethodGet, k.public+"/auth/login/"+provider, nil), who, who.password())
}

func (k *keycloakRun) enter(t *testing.T, provider, name string) *testBrowser {
	t.Helper()
	b := k.browser(name)
	if p := k.signIn(t, b, provider, name); p.at.String() != k.public+"/" || p.code != http.StatusOK {
		t.Fatalf("%s did not arrive: %d at %s, error %q, reason %q", name, p.code, p.at.Path, p.at.Query().Get("error"), p.at.Query().Get("reason"))
	}
	return b
}

func (k *keycloakRun) asks(t *testing.T, b *testBrowser, replica, path string) testPage {
	t.Helper()
	p, _ := b.once(t, http.MethodGet, replica+path, strings.TrimPrefix(k.public, "http://"), nil)
	return p
}

func (k *keycloakRun) tells(t *testing.T, b *testBrowser, replica, path string, body map[string]any) testPage {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := b.send(t, http.MethodPost, replica+path, strings.TrimPrefix(k.public, "http://"), "application/json", bytes.NewReader(raw))
	return p
}

func (k *keycloakRun) signedIn(t *testing.T, b *testBrowser) [2]bool {
	t.Helper()
	var out [2]bool
	for i, replica := range []string{k.public, k.second} {
		switch code := k.asks(t, b, replica, "/api/runs?repo=o/web").code; code {
		case http.StatusOK:
			out[i] = true
		case http.StatusUnauthorized:
		default:
			t.Fatalf("replica %d answers %d", i+1, code)
		}
	}
	return out
}

func (k *keycloakRun) ends(t *testing.T, b *testBrowser) {
	t.Helper()
	for limit := time.Now().Add(logoutArrives); ; time.Sleep(50 * time.Millisecond) {
		in := k.signedIn(t, b)
		if in == [2]bool{} {
			return
		}
		if time.Now().After(limit) {
			t.Fatalf("the session is still good on a replica after %s: %v", logoutArrives, in)
		}
	}
}

func (k *keycloakRun) holds(t *testing.T, b *testBrowser, role string, admin int) {
	t.Helper()
	var doc struct {
		User  string   `json:"user"`
		Roles []string `json:"roles"`
		Repos []string `json:"repos"`
	}
	for _, replica := range []string{k.public, k.second} {
		if err := json.Unmarshal([]byte(k.asks(t, b, replica, "/api/config").body), &doc); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(doc.Roles, []string{role}) || !slices.Equal(doc.Repos, []string{"o/web"}) || !strings.HasSuffix(doc.User, "-"+k.mark) {
			t.Fatalf("role %v, repositories %v, user %q; want the role %s", doc.Roles, doc.Repos, doc.User, role)
		}
		if got := k.asks(t, b, replica, "/api/admin/access").code; got != admin {
			t.Fatalf("the access page answers %d to a %s, want %d", got, role, admin)
		}
	}
}

func (k *keycloakRun) code(t *testing.T, b *testBrowser, idp *oidc.IDP, name, nonce, verifier string) string {
	t.Helper()
	address, err := idp.AuthorizeURL(t.Context(), "state-of-the-test", nonce, verifier)
	if err != nil {
		t.Fatal(err)
	}
	who := k.realm.person(t, name)
	b.stop = k.public + "/auth/callback/"
	defer func() { b.stop = "" }()
	p := b.answer(t, b.open(t, http.MethodGet, address, nil), who, who.password())
	q := p.at.Query()
	if q.Get("code") == "" || q.Get("state") != "state-of-the-test" {
		t.Fatalf("no code for %s: %d at %s, error %q", name, p.code, p.at.Path, q.Get("error"))
	}
	return q.Get("code")
}

var keycloakScenarios = []struct {
	name string
	run  func(*testing.T, *keycloakRun)
}{
	{"the check of the configuration finds what is wrong", kcCheck},
	{"a code works once, for its verifier and its nonce", kcCode},
	{"a sign-in carries the claims that are read", kcClaims},
	{"a group gives the role, and a changed group changes it", kcGroups},
	{"a person outside the groups is refused", kcOutside},
	{"a second factor is demanded and recognised", kcFactor},
	{"a sign-out here ends the session there", kcSignOutHere},
	{"a sign-out there ends the session on every replica", kcSignOutThere},
	{"a rotated key is picked up", kcRotation},
	{"a disabled person cannot renew", kcDisabled},
	{"a directory that takes a person off wins over the provider", kcDirectory},
	{"a person who was made again gets the GitHub account once it is released", kcMadeAgain},
}

func runKeycloakScenarios(t *testing.T, k *keycloakRun) {
	t.Helper()
	for _, s := range keycloakScenarios {
		t.Run(s.name, func(t *testing.T) {
			k.showsItsLog(t)
			s.run(t, k)
		})
	}
}

// TestKeycloak drives sign-in and sign-out against a real Keycloak that imported the realm of testdata/keycloak.
func TestKeycloak(t *testing.T) {
	server := os.Getenv(keycloakURLEnv)
	if server == "" {
		t.Skip(keycloakURLEnv + " is not set")
	}
	address := strings.TrimRight(server, "/") + "/realms/" + readRealm(t).Realm + "/.well-known/openid-configuration"
	for limit := time.Now().Add(keycloakAnswers); ; time.Sleep(time.Second) {
		resp, err := http.Get(address)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
			err = fmt.Errorf("it answers %d", resp.StatusCode)
		}
		if time.Now().After(limit) {
			t.Fatalf("no realm at %s: %v", address, err)
		}
	}
	first, second := sharedStates(t)
	runKeycloakScenarios(t, newKeycloakRun(t, server, first, second))
}

func failed(steps []auth.CheckStep) []string {
	var out []string
	for _, s := range steps {
		if s.Status == auth.CheckFail {
			out = append(out, s.Name)
		}
	}
	return out
}

func kcCheck(t *testing.T, k *keycloakRun) {
	names := oidc.Names{Secret: "KEYCLOAK_CLIENT_SECRET", Guide: "docs/AUTH-PROVIDERS.md"}
	for _, id := range []string{byGroup, byFactor} {
		steps := k.provider(t, id, nil).Check(t.Context(), names)
		if got := failed(steps); got != nil {
			t.Errorf("%s: %v failed: %+v", id, got, steps)
		}
	}
	for step, broken := range map[string]func(*oidc.IDP){
		"client":    func(p *oidc.IDP) { p.ClientSecret = secrets.Fixed("another secret") },
		"redirect":  func(p *oidc.IDP) { p.PublicURL = "http://127.0.0.1:1" },
		"discovery": func(p *oidc.IDP) { p.Issuer += "-of-nobody" },
	} {
		if got := failed(k.provider(t, byGroup, broken).Check(t.Context(), names)); !slices.Equal(got, []string{step}) {
			t.Errorf("a wrong %s: the check blames %v", step, got)
		}
	}
}

func kcCode(t *testing.T, k *keycloakRun) {
	idp, verifier := k.provider(t, byGroup, nil), strings.Repeat("v", 64)
	good := k.code(t, k.browser("vera"), idp, "vera", "nonce-1", verifier)
	if _, err := idp.Exchange(t.Context(), good, verifier, "nonce-1"); err != nil {
		t.Fatalf("a good code: %v", err)
	}
	if _, err := idp.Exchange(t.Context(), good, verifier, "nonce-1"); auth.ReasonOf(err) != auth.ReasonCode {
		t.Errorf("a code that is used twice: %v, want %s", err, auth.ReasonCode)
	}
	for _, c := range []struct{ name, verifier, nonce, want string }{
		{"another nonce", verifier, "nonce-3", auth.ReasonNonce},
		{"another verifier", strings.Repeat("w", 64), "nonce-2", auth.ReasonCode},
	} {
		code := k.code(t, k.browser("vera"), idp, "vera", "nonce-2", verifier)
		if _, err := idp.Exchange(t.Context(), code, c.verifier, c.nonce); auth.ReasonOf(err) != c.want {
			t.Errorf("%s: %v, want %s", c.name, err, c.want)
		}
	}
}

func tokenPart(t *testing.T, token string, part int) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatal("not a signed token")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[part])
	var out map[string]any
	if err != nil || json.Unmarshal(raw, &out) != nil {
		t.Fatal("a part of the token is not readable")
	}
	return out
}

func kcClaims(t *testing.T, k *keycloakRun) {
	idp := k.provider(t, byGroup, nil)
	verifier := strings.Repeat("c", 64)
	who, err := idp.Exchange(t.Context(), k.code(t, k.browser("ada"), idp, "ada", "n", verifier), verifier, "n")
	if err != nil {
		t.Fatal(err)
	}
	raw := tokenPart(t, who.Token, 1)
	if who.Subject == "" || raw["sub"] != who.Subject || who.SID == "" || raw["sid"] != who.SID {
		t.Errorf("subject %q, session %q", who.Subject, who.SID)
	}
	if who.Email != "ada@mitoshi.test" || raw["email_verified"] != true || raw["preferred_username"] != "ada" || who.Claims["preferred_username"] != "ada" {
		t.Errorf("email %q verified %v, name %v", who.Email, raw["email_verified"], raw["preferred_username"])
	}
	if !slices.Contains(who.Groups, "platform") {
		t.Errorf("groups = %v", who.Groups)
	}
	if who.ACR == "" || !slices.Contains(who.AMR, "pwd") || slices.Contains(who.AMR, "otp") {
		t.Errorf("acr %q, amr %v", who.ACR, who.AMR)
	}
	if age := k.now().Sub(who.AuthTime); age < -time.Minute || age > 5*time.Minute {
		t.Errorf("signed in %s ago", age)
	}
	roles, err := k.provider(t, byFactor, nil).Exchange(t.Context(), k.code(t, k.browser("tess"), k.provider(t, byFactor, nil), "tess", "n", verifier), verifier, "n")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(roles.Groups, "ci-viewer") || !slices.Contains(roles.AMR, "otp") || !slices.Contains(roles.AMR, "pwd") {
		t.Errorf("realm roles %v, amr %v", roles.Groups, roles.AMR)
	}
}

func kcGroups(t *testing.T, k *keycloakRun) {
	vera, ada := k.enter(t, byGroup, "vera"), k.enter(t, byGroup, "ada")
	k.holds(t, vera, "viewer", http.StatusNotFound)
	k.holds(t, ada, "admin", http.StatusOK)
	k.admin.move(t, "ada", "platform", "quality")
	t.Cleanup(func() { k.admin.move(t, "ada", "quality", "platform") })
	if p := k.signIn(t, ada, byGroup, "ada"); p.at.String() != k.public+"/" {
		t.Fatalf("the second sign-in ended at %s", p.at.Path)
	}
	k.holds(t, ada, "viewer", http.StatusNotFound)
}

func (k *keycloakRun) refusal(t *testing.T, p testPage) url.Values {
	t.Helper()
	if !strings.HasPrefix(p.at.String(), k.public+"/login?") {
		t.Fatalf("not at the sign-in page of Mitoshi: %d at %s", p.code, p.at.Path)
	}
	return p.at.Query()
}

func kcOutside(t *testing.T, k *keycloakRun) {
	b := k.browser("otto")
	if q := k.refusal(t, k.signIn(t, b, byGroup, "otto")); q.Get("error") != "no_access" || q.Get("request") == "" {
		t.Fatalf("refusal = %v", q)
	}
	if got := k.signedIn(t, b); got != [2]bool{} {
		t.Fatal("a person outside the groups has a session")
	}
}

func kcFactor(t *testing.T, k *keycloakRun) {
	k.holds(t, k.enter(t, byFactor, "tess"), "viewer", http.StatusNotFound)
	b := k.browser("vera")
	if q := k.refusal(t, k.signIn(t, b, byFactor, "vera")); q.Get("error") != "login_failed" || q.Get("reason") != auth.ReasonLevel {
		t.Fatalf("a password alone: %v", q)
	}
	if got := k.signedIn(t, b); got != [2]bool{} {
		t.Fatal("a person without a second factor has a session")
	}
}

func kcSignOutHere(t *testing.T, k *keycloakRun) {
	b := k.enter(t, byGroup, "vera")
	if again := b.open(t, http.MethodGet, k.public+"/auth/login/"+byGroup, nil); again.at.String() != k.public+"/" {
		t.Fatalf("Keycloak asks for the password again while its own session is alive: %s", again.at.Path)
	}
	out := b.open(t, http.MethodPost, k.public+"/auth/logout", url.Values{})
	var next struct {
		Redirect string `json:"redirect"`
	}
	if err := json.Unmarshal([]byte(out.body), &next); err != nil || !strings.HasPrefix(next.Redirect, "/auth/logout/continue?ticket=") {
		t.Fatalf("sign-out: %d %.200s %v", out.code, out.body, err)
	}
	if home := b.open(t, http.MethodGet, k.public+next.Redirect, nil); home.at.String() != k.public+"/" || home.code != http.StatusOK {
		t.Fatalf("the sign-out ended at %s with %d", home.at.Path, home.code)
	}
	if got := k.signedIn(t, b); got != [2]bool{} {
		t.Fatal("the session is still good")
	}
	if _, asked := b.open(t, http.MethodGet, k.public+"/auth/login/"+byGroup, nil).form("kc-form-login"); !asked {
		t.Fatal("the session at Keycloak outlived the sign-out")
	}
}

func (k *keycloakRun) audited(t *testing.T, action string) bool {
	t.Helper()
	rows, _, _, err := store.PageAudit(t.Context(), k.store.(store.AuditScanner), rbac.SystemTenant, store.AuditFilter{Action: action}, 0, true, 10)
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(rows, func(e store.ChainedEntry) bool { return e.Target == byGroup })
}

func kcSignOutThere(t *testing.T, k *keycloakRun) {
	laptop, phone, other := k.enter(t, byGroup, "ada"), k.enter(t, byGroup, "ada"), k.enter(t, byGroup, "vera")
	for _, b := range []*testBrowser{laptop, phone, other} {
		if got := k.signedIn(t, b); got != [2]bool{true, true} {
			t.Fatalf("before the sign-out: %v", got)
		}
	}
	k.admin.signOut(t, "ada")
	k.ends(t, laptop)
	k.ends(t, phone)
	if got := k.signedIn(t, other); got != [2]bool{true, true} {
		t.Fatal("the sign-out of one person ended the session of another")
	}
	if !k.audited(t, "logout.provider") {
		t.Fatal("the audit log does not say that the provider ended the sessions")
	}
}

func kcRotation(t *testing.T, k *keycloakRun) {
	idp, verifier := k.provider(t, byGroup, nil), strings.Repeat("r", 64)
	key := func() string {
		who, err := idp.Exchange(t.Context(), k.code(t, k.browser("vera"), idp, "vera", "n", verifier), verifier, "n")
		if err != nil {
			t.Fatal(err)
		}
		id, _ := tokenPart(t, who.Token, 0)["kid"].(string)
		return id
	}
	before := key()
	t.Cleanup(func() { k.admin.dropRotated(t) })
	k.admin.rotate(t)
	k.ahead.Add(int64(oidc.JWKSMinRefetch + time.Second))
	if after := key(); after == before || after == "" {
		t.Fatalf("the token is still signed with the key %s", before)
	}
	k.holds(t, k.enter(t, byGroup, "vera"), "viewer", http.StatusNotFound)
}

func kcDisabled(t *testing.T, k *keycloakRun) {
	b, who := k.enter(t, byGroup, "dora"), k.realm.person(t, "dora")
	k.admin.enable(t, "dora", false)
	t.Cleanup(func() { k.admin.enable(t, "dora", true) })
	asked := b.open(t, http.MethodGet, k.public+"/auth/login/"+byGroup, nil)
	if _, form := asked.form("kc-form-login"); !form {
		t.Fatalf("the session of a disabled person renews without a password: %s", asked.at.Path)
	}
	if p := b.answer(t, asked, who, who.password()); strings.HasPrefix(p.at.String(), k.public) {
		t.Fatalf("a disabled person came back to %s", p.at.Path)
	}
	k.admin.signOut(t, "dora")
	k.ends(t, b)
	another := k.browser("dora")
	p := k.signIn(t, another, byGroup, "dora")
	if got := k.signedIn(t, another); got != [2]bool{} {
		t.Fatalf("a disabled person signs in from another browser: %v", got)
	}
	if strings.HasPrefix(p.at.String(), k.public) {
		t.Fatalf("a disabled person came back from another browser: %d at %s, error %q", p.code, p.at.Path, p.at.Query().Get("error"))
	}
}

func (k *keycloakRun) scim(t *testing.T, method, path, body string) map[string]any {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, k.public+"/scim/v2"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+ssoScimToken)
	req.Header.Set("Content-Type", "application/scim+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode > 299 {
		t.Fatalf("SCIM %s: %d %v %v", method, resp.StatusCode, out, err)
	}
	return out
}

func kcDirectory(t *testing.T, k *keycloakRun) {
	b, email := k.enter(t, byGroup, "vera"), k.realm.person(t, "vera").Email
	var id string
	if known, _ := k.scim(t, http.MethodGet, "/Users?filter="+url.QueryEscape(fmt.Sprintf("userName eq %q", email)), "")["Resources"].([]any); len(known) == 1 {
		id, _ = known[0].(map[string]any)["id"].(string)
	} else {
		id, _ = k.scim(t, http.MethodPost, "/Users", scimUserBody(email, "vera-at-the-directory"))["id"].(string)
	}
	active := func(on bool) {
		k.scim(t, http.MethodPatch, "/Users/"+id, fmt.Sprintf(`{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"replace","path":"active","value":%t}]}`, on))
	}
	active(false)
	k.ends(t, b)
	if q := k.refusal(t, k.signIn(t, k.browser("vera"), byGroup, "vera")); q.Get("reason") != auth.ReasonBlocked {
		t.Fatalf("Keycloak signs the person in and Mitoshi says %v", q)
	}
	active(true)
	k.holds(t, k.enter(t, byGroup, "vera"), "viewer", http.StatusNotFound)
}

func kcMadeAgain(t *testing.T, k *keycloakRun) {
	old, ada := k.enter(t, byGroup, "vera"), k.enter(t, byGroup, "ada")
	k.admin.makeAgain(t, k.realm.person(t, "vera"))
	b := k.browser("vera")
	if q := k.refusal(t, k.signIn(t, b, byGroup, "vera")); q.Get("error") != "link_refused" || q.Get("reason") != auth.ReasonTaken {
		t.Fatalf("the same name with a new id: %v", q)
	}
	var doc struct {
		Links []map[string]any `json:"links"`
	}
	list := k.asks(t, ada, k.second, "/api/admin/access/links?q="+k.gitHubAccount("vera"))
	if err := json.Unmarshal([]byte(list.body), &doc); err != nil || len(doc.Links) != 1 || doc.Links[0]["issuer"] != k.provider(t, byGroup, nil).Issuer {
		t.Fatalf("links: %d %s %v", list.code, list.body, err)
	}
	link := map[string]any{"login": doc.Links[0]["login"], "issuer": doc.Links[0]["issuer"], "sub": doc.Links[0]["sub"]}
	if p := k.tells(t, ada, k.second, "/api/admin/access/release", link); p.code != http.StatusOK {
		t.Fatalf("the release: %d %s", p.code, p.body)
	}
	k.ends(t, old)
	if p := b.open(t, http.MethodGet, k.public+"/auth/link?account=choose", nil); p.at.String() != k.public+"/" || p.code != http.StatusOK {
		t.Fatalf("the link after the release: %d at %s, reason %q", p.code, p.at.Path, p.at.Query().Get("reason"))
	}
	k.holds(t, b, "viewer", http.StatusNotFound)
}
