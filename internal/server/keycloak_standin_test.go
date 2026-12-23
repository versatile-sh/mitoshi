package server

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const standInToken = "token-of-the-administrator"

type standInPerson struct {
	realmPerson

	id      string
	enabled bool
	groups  []string
}

type standInLogin struct {
	sid     string
	who     *standInPerson
	at      time.Time
	factors []string
	clients map[string]bool
}

type standInCode struct {
	client string
	query  url.Values
	login  *standInLogin
	acr    string
	used   bool
}

type standInKey struct {
	id  string
	key *rsa.PrivateKey
}

type keycloakStandIn struct {
	*httptest.Server
	t       *testing.T
	mu      sync.Mutex
	doc     realmDoc
	people  []*standInPerson
	clients map[string]map[string]any
	factors map[string]string
	keys    []standInKey
	visits  map[string]url.Values
	codes   map[string]*standInCode
	logins  map[string]*standInLogin
	out     *http.Client
}

func newKeycloakStandIn(t *testing.T) *keycloakStandIn {
	t.Helper()
	first, _ := testKeys(t)
	s := &keycloakStandIn{
		t: t, doc: readRealm(t), clients: map[string]map[string]any{}, factors: map[string]string{}, keys: []standInKey{{"key-1", first}},
		visits: map[string]url.Values{}, codes: map[string]*standInCode{}, logins: map[string]*standInLogin{}, out: ownClient(nil),
	}
	raw, err := os.ReadFile(realmFile)
	if err != nil {
		t.Fatal(err)
	}
	var whole struct {
		Clients []map[string]any `json:"clients"`
	}
	if err := json.Unmarshal(raw, &whole); err != nil {
		t.Fatal(err)
	}
	for i, c := range whole.Clients {
		c["id"] = fmt.Sprintf("client-%d", i)
		s.clients[c["clientId"].(string)] = c
	}
	for _, p := range s.doc.Users {
		s.make(p)
	}
	realm := "/realms/" + s.doc.Realm
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+realm+"/.well-known/openid-configuration", s.discovery)
	mux.HandleFunc("GET "+realm+"/protocol/openid-connect/certs", s.certs)
	mux.HandleFunc("GET "+realm+"/protocol/openid-connect/auth", s.authorize)
	mux.HandleFunc("POST "+realm+"/login-actions/authenticate", s.authenticate)
	mux.HandleFunc("POST "+realm+"/protocol/openid-connect/token", s.token)
	mux.HandleFunc("GET "+realm+"/protocol/openid-connect/logout", s.logout)
	mux.HandleFunc("/admin"+realm+"/", s.admin)
	mux.HandleFunc("/admin"+realm, s.admin)
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *keycloakStandIn) make(p realmPerson) {
	one := &standInPerson{realmPerson: p, id: rand.Text(), enabled: true}
	for _, g := range p.Groups {
		one.groups = append(one.groups, strings.TrimPrefix(g, "/"))
	}
	s.people = append(s.people, one)
}

func (s *keycloakStandIn) issuer() string { return s.URL + "/realms/" + s.doc.Realm }

func answerJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *keycloakStandIn) discovery(w http.ResponseWriter, _ *http.Request) {
	at := s.issuer() + "/protocol/openid-connect"
	answerJSON(w, http.StatusOK, map[string]any{
		"issuer": s.issuer(), "authorization_endpoint": at + "/auth", "token_endpoint": at + "/token", "jwks_uri": at + "/certs", "end_session_endpoint": at + "/logout",
		"scopes_supported": []string{"openid", "profile", "email", "acr", "basic", "roles"}, "acr_values_supported": []string{"0", "1"},
		"claims_supported":                      []string{"iss", "sub", "aud", "exp", "iat", "auth_time", "name", "given_name", "family_name", "preferred_username", "email", "acr", "azp", "nonce"},
		"id_token_signing_alg_values_supported": []string{"PS384", "RS384", "ES384", "ES256", "RS256", "ES512", "PS256", "PS512", "RS512"},
		"token_endpoint_auth_methods_supported": []string{"private_key_jwt", "client_secret_basic", "client_secret_post", "tls_client_auth", "client_secret_jwt"},
		"backchannel_logout_supported":          true, "backchannel_logout_session_supported": true,
	})
}

func (s *keycloakStandIn) certs(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]string{}
	for _, k := range s.keys {
		out = append(out, jwk(k.id, &k.key.PublicKey))
	}
	answerJSON(w, http.StatusOK, map[string]any{"keys": out})
}

func (s *keycloakStandIn) sign(typ string, claims map[string]any) string {
	k := s.keys[len(s.keys)-1]
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": k.id, "typ": typ})
	body, _ := json.Marshal(claims)
	signing := b64(hdr) + "." + b64(body)
	sum := sha256.Sum256([]byte(signing))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, k.key, crypto.SHA256, sum[:])
	return signing + "." + b64(sig)
}

func attribute(client map[string]any, name string) string {
	list, _ := client["attributes"].(map[string]any)
	v, _ := list[name].(string)
	return v
}

func has(client map[string]any, list, want string) bool {
	many, _ := client[list].([]any)
	return slices.Contains(many, any(want))
}

func goBack(w http.ResponseWriter, r *http.Request, q, more url.Values) {
	more.Set("state", q.Get("state"))
	http.Redirect(w, r, q.Get("redirect_uri")+"?"+more.Encode(), http.StatusFound)
}

func (s *keycloakStandIn) authorize(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := r.URL.Query()
	c := s.clients[q.Get("client_id")]
	if c == nil || !has(c, "redirectUris", q.Get("redirect_uri")) {
		http.Error(w, "Invalid parameter: redirect_uri", http.StatusBadRequest)
		return
	}
	if q.Get("code_challenge") == "" || q.Get("code_challenge_method") != attribute(c, "pkce.code.challenge.method") {
		goBack(w, r, q, url.Values{"error": {"invalid_request"}, "error_description": {"Missing parameter: code_challenge_method"}})
		return
	}
	if id, err := r.Cookie("KEYCLOAK_IDENTITY"); err == nil {
		if login := s.logins[id.Value]; login != nil && login.who.enabled {
			s.grant(w, r, q, login, "0")
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "KEYCLOAK_IDENTITY", Path: "/realms/" + s.doc.Realm + "/", MaxAge: -1, Secure: true, HttpOnly: true})
	}
	if q.Get("prompt") == "none" {
		goBack(w, r, q, url.Values{"error": {"login_required"}})
		return
	}
	visit := httpx.RandomToken(12)
	s.visits[visit] = q
	s.page(w, "kc-form-login", visit)
}

func (s *keycloakStandIn) page(w http.ResponseWriter, form, visit string) {
	step := map[string]string{"kc-form-login": "password", "kc-otp-login-form": "otp"}[form]
	action := s.issuer() + "/login-actions/authenticate?" + url.Values{"execution": {step}, "tab_id": {visit}}.Encode()
	w.Header().Set("Content-Type", "text/html;charset=utf-8")
	_, _ = fmt.Fprintf(w, "<!DOCTYPE html>\n<form id=%q class=\"form\" onsubmit=\"login.disabled = true; return true;\"\n action=%q method=\"post\"></form>", form, html.EscapeString(action))
}

func (s *keycloakStandIn) authenticate(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = r.ParseForm()
	visit := r.URL.Query().Get("tab_id")
	q := s.visits[visit]
	if q == nil {
		http.Error(w, "this page has expired", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("execution") == "password" {
		who := s.find(r.PostForm.Get("username"))
		if who == nil || !who.enabled || r.PostForm.Get("password") != who.password() {
			s.page(w, "kc-form-login", visit)
			return
		}
		if who.seed() != "" {
			q.Set("who", who.Username)
			s.page(w, "kc-otp-login-form", visit)
			return
		}
		s.begin(w, r, q, who, "auth-username-password-form")
		return
	}
	who := s.find(q.Get("who"))
	now := time.Now()
	if who == nil || !slices.Contains([]string{oneTimeCode(who.seed(), now), oneTimeCode(who.seed(), now.Add(-30*time.Second))}, r.PostForm.Get("otp")) {
		s.page(w, "kc-otp-login-form", visit)
		return
	}
	s.begin(w, r, q, who, "auth-username-password-form", "auth-otp-form")
}

func (s *keycloakStandIn) find(name string) *standInPerson {
	for _, p := range s.people {
		if p.Username == name || p.id == name {
			return p
		}
	}
	return nil
}

func (s *keycloakStandIn) begin(w http.ResponseWriter, r *http.Request, q url.Values, who *standInPerson, steps ...string) {
	login := &standInLogin{sid: httpx.RandomToken(12), who: who, at: time.Now(), clients: map[string]bool{}}
	for _, step := range steps {
		if v := s.factors[step]; v != "" {
			login.factors = append(login.factors, v)
		}
	}
	s.logins[login.sid] = login
	http.SetCookie(w, &http.Cookie{Name: "KEYCLOAK_IDENTITY", Value: login.sid, Path: "/realms/" + s.doc.Realm + "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteNoneMode})
	s.grant(w, r, q, login, "1")
}

func (s *keycloakStandIn) grant(w http.ResponseWriter, r *http.Request, q url.Values, login *standInLogin, acr string) {
	code := httpx.RandomToken(16)
	login.clients[q.Get("client_id")] = true
	s.codes[code] = &standInCode{client: q.Get("client_id"), query: q, login: login, acr: acr}
	goBack(w, r, q, url.Values{"session_state": {login.sid}, "iss": {s.issuer()}, "code": {code}})
}

func (s *keycloakStandIn) token(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = r.ParseForm()
	if r.PostForm.Get("grant_type") == "password" {
		who := s.find(r.PostForm.Get("username"))
		if r.PostForm.Get("client_id") != "admin-cli" || who == nil || r.PostForm.Get("password") != who.password() || !slices.Contains(who.ClientRoles["realm-management"], "realm-admin") {
			answerJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_grant"})
			return
		}
		answerJSON(w, http.StatusOK, map[string]string{"access_token": standInToken})
		return
	}
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	c := s.clients[id]
	if c == nil || c["secret"] != secret {
		answerJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized_client", "error_description": "Invalid client or Invalid client credentials"})
		return
	}
	code := s.codes[r.PostForm.Get("code")]
	if why := code.refused(id, r.PostForm); why != "" {
		answerJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": why})
		return
	}
	answerJSON(w, http.StatusOK, map[string]string{"access_token": "opaque", "token_type": "Bearer", "id_token": s.sign("JWT", s.claims(id, code))})
}

func (c *standInCode) refused(client string, form url.Values) string {
	if c == nil {
		return "Code not valid"
	}
	if c.used {
		delete(c.login.clients, c.client)
		return "Code not valid"
	}
	c.used = true
	if !c.login.clients[c.client] {
		return "User session not found"
	}
	if c.client != client || c.query.Get("redirect_uri") != form.Get("redirect_uri") || auth.PKCEChallenge(form.Get("code_verifier")) != c.query.Get("code_challenge") {
		return "Code not valid"
	}
	return ""
}

func (s *keycloakStandIn) claims(id string, code *standInCode) map[string]any {
	now, who := time.Now(), code.login.who
	out := map[string]any{
		"iss": s.issuer(), "aud": id, "azp": id, "typ": "ID", "sub": who.id, "sid": code.login.sid, "nonce": code.query.Get("nonce"), "acr": code.acr,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "auth_time": code.login.at.Unix(), "jti": httpx.RandomToken(8),
		"email": who.Email, "email_verified": true, "preferred_username": who.Username,
	}
	for _, m := range s.doc.client(s.t, id).Mappers {
		if m.Config["id.token.claim"] != "true" {
			continue
		}
		switch m.Kind {
		case "oidc-group-membership-mapper":
			out[m.Config["claim.name"]] = who.groups
		case "oidc-usermodel-realm-role-mapper":
			head, tail, _ := strings.Cut(m.Config["claim.name"], ".")
			out[head] = map[string]any{tail: s.rolesOf(who)}
		case "oidc-amr-mapper":
			if len(code.login.factors) > 0 {
				out["amr"] = code.login.factors
			}
		}
	}
	return out
}

func (s *keycloakStandIn) rolesOf(who *standInPerson) []string {
	roles := []string{"default-roles-" + s.doc.Realm}
	for _, g := range s.doc.Groups {
		if slices.Contains(who.groups, g.Name) {
			roles = append(roles, g.Roles...)
		}
	}
	return roles
}

func (s *keycloakStandIn) end(login *standInLogin) {
	type notice struct{ to, token string }
	var out []notice
	s.mu.Lock()
	delete(s.logins, login.sid)
	for id := range login.clients {
		now := time.Now()
		if to := attribute(s.clients[id], "backchannel.logout.url"); to != "" {
			out = append(out, notice{to, s.sign("logout+jwt", map[string]any{
				"iss": s.issuer(), "aud": id, "sub": login.who.id, "sid": login.sid, "iat": now.Unix(), "exp": now.Add(2 * time.Minute).Unix(),
				"jti": httpx.RandomToken(8), "typ": "Logout", "events": map[string]any{logoutEvent: map[string]any{}},
			})})
		}
	}
	s.mu.Unlock()
	for _, n := range out {
		resp, err := s.out.PostForm(n.to, url.Values{"logout_token": {n.token}})
		if err != nil {
			s.t.Errorf("the back-channel sign-out was not delivered: %v", err)
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
			s.t.Errorf("the back-channel sign-out was answered with %d", resp.StatusCode)
		}
	}
}

func (s *keycloakStandIn) logout(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, err := r.Cookie("KEYCLOAK_IDENTITY")
	s.mu.Lock()
	c := s.clients[q.Get("client_id")]
	var login *standInLogin
	if err == nil {
		login = s.logins[id.Value]
	}
	s.mu.Unlock()
	if c == nil || attribute(c, "post.logout.redirect.uris") != q.Get("post_logout_redirect_uri") || q.Get("id_token_hint") == "" {
		http.Error(w, "Invalid redirect uri", http.StatusBadRequest)
		return
	}
	if login != nil && tokenPart(s.t, q.Get("id_token_hint"), 1)["sid"] == login.sid {
		s.end(login)
	}
	http.SetCookie(w, &http.Cookie{Name: "KEYCLOAK_IDENTITY", Path: "/realms/" + s.doc.Realm + "/", MaxAge: -1, Secure: true, HttpOnly: true})
	http.Redirect(w, r, q.Get("post_logout_redirect_uri"), http.StatusFound)
}

func (s *keycloakStandIn) admin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+standInToken {
		answerJSON(w, http.StatusUnauthorized, map[string]string{"error": "HTTP 401 Unauthorized"})
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/realms/"+s.doc.Realm), "/")
	parts := strings.Split(path, "/")
	if len(parts) == 3 && parts[0] == "users" && parts[2] == "logout" && r.Method == http.MethodPost {
		s.mu.Lock()
		mine := slices.DeleteFunc(slices.Collect(maps.Values(s.logins)), func(l *standInLogin) bool { return l.who.id != parts[1] })
		s.mu.Unlock()
		for _, l := range mine {
			s.end(l)
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var in map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&in)
	}
	q := r.URL.Query()
	switch {
	case path == "":
		answerJSON(w, http.StatusOK, map[string]string{"id": s.doc.ID, "realm": s.doc.Realm})
	case path == "clients":
		answerJSON(w, http.StatusOK, []map[string]any{s.clients[q.Get("clientId")]})
	case parts[0] == "clients" && r.Method == http.MethodPut:
		s.clients[in["clientId"].(string)] = in
		w.WriteHeader(http.StatusNoContent)
	case path == "groups":
		answerJSON(w, http.StatusOK, []named{{ID: "group-" + q.Get("search"), Name: q.Get("search")}})
	case path == "users" && r.Method == http.MethodPost:
		var p realmPerson
		raw, _ := json.Marshal(in)
		if err := json.Unmarshal(raw, &p); err != nil || s.find(p.Username) != nil {
			answerJSON(w, http.StatusConflict, map[string]string{"errorMessage": "User exists with same username"})
			return
		}
		s.make(p)
		w.WriteHeader(http.StatusCreated)
	case len(parts) == 2 && parts[0] == "users" && r.Method == http.MethodDelete:
		s.people = slices.DeleteFunc(s.people, func(p *standInPerson) bool { return p.id == parts[1] })
		maps.DeleteFunc(s.logins, func(_ string, l *standInLogin) bool { return l.who.id == parts[1] })
		w.WriteHeader(http.StatusNoContent)
	case path == "users":
		answerJSON(w, http.StatusOK, []named{{ID: s.find(q.Get("username")).id}})
	case len(parts) == 2 && parts[0] == "users" && r.Method == http.MethodPut:
		s.find(parts[1]).enabled = in["enabled"] == true
		w.WriteHeader(http.StatusNoContent)
	case len(parts) == 4 && parts[2] == "groups":
		who, group := s.find(parts[1]), strings.TrimPrefix(parts[3], "group-")
		who.groups = slices.DeleteFunc(who.groups, func(g string) bool { return g == group })
		if r.Method == http.MethodPut {
			who.groups = append(who.groups, group)
		}
		w.WriteHeader(http.StatusNoContent)
	case path == "authentication/flows/browser/executions":
		answerJSON(w, http.StatusOK, []named{{ID: "auth-cookie", Provider: "auth-cookie"}, {ID: "auth-username-password-form", Provider: "auth-username-password-form"}, {ID: "auth-otp-form", Provider: "auth-otp-form"}})
	case len(parts) == 4 && parts[1] == "executions" && parts[3] == "config":
		conf, _ := in["config"].(map[string]any)
		s.factors[parts[2]] = fmt.Sprint(conf["default.reference.value"])
		w.WriteHeader(http.StatusCreated)
	case path == "components" && r.Method == http.MethodPost:
		_, second := testKeys(s.t)
		s.keys = append(s.keys, standInKey{fmt.Sprint(in["name"]), second})
		w.WriteHeader(http.StatusCreated)
	case path == "components":
		out := []named{}
		for _, k := range s.keys {
			out = append(out, named{ID: k.id, Name: k.id})
		}
		answerJSON(w, http.StatusOK, out)
	case parts[0] == "components" && r.Method == http.MethodDelete:
		s.keys = slices.DeleteFunc(s.keys, func(k standInKey) bool { return k.id == parts[1] })
		w.WriteHeader(http.StatusNoContent)
	default:
		s.t.Errorf("the stand-in has no %s %s", r.Method, path)
		w.WriteHeader(http.StatusNotFound)
	}
}

// TestKeycloakScenariosWithAStandIn keeps the scenarios and the realm file working; only TestKeycloak proves anything about Keycloak.
func TestKeycloakScenariosWithAStandIn(t *testing.T) {
	t.Parallel()
	first, second := sharedStates(t)
	runKeycloakScenarios(t, newKeycloakRun(t, newKeycloakStandIn(t).URL, first, second))
	again := newKeycloakRun(t, newKeycloakStandIn(t).URL, first, second)
	t.Run("a realm that was imported again finds the links of the old one", func(t *testing.T) {
		again.showsItsLog(t)
		kcGroups(t, again)
	})
}

func TestTheRealmFileHoldsTestValuesOnly(t *testing.T) {
	t.Parallel()
	doc := readRealm(t)
	for _, p := range doc.Users {
		if !strings.HasSuffix(p.Email, "@mitoshi.test") || !strings.HasPrefix(p.password(), "test-value-") {
			t.Errorf("%s has an address or a password that does not say that it is a test value", p.Username)
		}
	}
	for _, c := range doc.Clients {
		if !strings.HasPrefix(c.Secret, "test-value-") || attribute(map[string]any{"attributes": anyMap(c.Attributes)}, "pkce.code.challenge.method") != "S256" {
			t.Errorf("client %s: the secret must say that it is a test value, and PKCE must be required", c.ClientID)
		}
	}
}

func anyMap(in map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		out[k] = v
	}
	return out
}
