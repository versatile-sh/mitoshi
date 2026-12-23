package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	realmFile    = "testdata/keycloak/mitoshi-test-realm.json"
	maxTestPage  = 4 << 20
	maxRedirects = 12
	rotatedKey   = "rotated-by-the-test"
	keyProviders = "org.keycloak.keys.KeyProvider"
)

type realmCredential struct {
	Type       string `json:"type"`
	Value      string `json:"value"`
	SecretData string `json:"secretData"`
}

type realmPerson struct {
	Username    string              `json:"username"`
	Email       string              `json:"email"`
	First       string              `json:"firstName"`
	Last        string              `json:"lastName"`
	Groups      []string            `json:"groups"`
	Credentials []realmCredential   `json:"credentials"`
	ClientRoles map[string][]string `json:"clientRoles"`
}

type realmMapper struct {
	Kind   string            `json:"protocolMapper"`
	Config map[string]string `json:"config"`
}

type realmClient struct {
	ClientID   string            `json:"clientId"`
	Secret     string            `json:"secret"`
	Redirects  []string          `json:"redirectUris"`
	Attributes map[string]string `json:"attributes"`
	Mappers    []realmMapper     `json:"protocolMappers"`
}

type realmGroup struct {
	Name  string   `json:"name"`
	Roles []string `json:"realmRoles"`
}

type realmDoc struct {
	ID      string        `json:"id"`
	Realm   string        `json:"realm"`
	Clients []realmClient `json:"clients"`
	Users   []realmPerson `json:"users"`
	Groups  []realmGroup  `json:"groups"`
}

func readRealm(t *testing.T) realmDoc {
	t.Helper()
	raw, err := os.ReadFile(realmFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc realmDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func (d realmDoc) person(t *testing.T, name string) realmPerson {
	t.Helper()
	for _, p := range d.Users {
		if p.Username == name {
			return p
		}
	}
	t.Fatalf("nobody is called %s in %s", name, realmFile)
	return realmPerson{}
}

func (d realmDoc) client(t *testing.T, id string) realmClient {
	t.Helper()
	for _, c := range d.Clients {
		if c.ClientID == id {
			return c
		}
	}
	t.Fatalf("no client %s in %s", id, realmFile)
	return realmClient{}
}

func (p realmPerson) password() string {
	for _, c := range p.Credentials {
		if c.Type == "password" {
			return c.Value
		}
	}
	return ""
}

func (p realmPerson) seed() string {
	for _, c := range p.Credentials {
		var data struct {
			Value string `json:"value"`
		}
		if c.Type == "otp" && json.Unmarshal([]byte(c.SecretData), &data) == nil {
			return data.Value
		}
	}
	return ""
}

func oneTimeCode(seed string, at time.Time) string {
	var step [8]byte
	binary.BigEndian.PutUint64(step[:], uint64(at.Unix()/30))
	m := hmac.New(sha256.New, []byte(seed))
	m.Write(step[:])
	sum := m.Sum(nil)
	from := sum[len(sum)-1] & 0xf
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[from:])&0x7fffffff)%1_000_000)
}

func TestOneTimeCodeMatchesTheStandard(t *testing.T) {
	t.Parallel()
	seed := "12345678901234567890123456789012"
	for at, want := range map[int64]string{59: "119246", 1111111109: "084774", 1234567890: "819424", 2000000000: "698825"} {
		if got := oneTimeCode(seed, time.Unix(at, 0)); got != want {
			t.Errorf("RFC 6238 at %d: %s, want %s", at, got, want)
		}
	}
}

type testPage struct {
	at   *url.URL
	code int
	body string
}

var formAction = map[string]*regexp.Regexp{
	"kc-form-login":     regexp.MustCompile(`<form[^>]*\bid="kc-form-login"[^>]*\baction="([^"]+)"`),
	"kc-otp-login-form": regexp.MustCompile(`<form[^>]*\bid="kc-otp-login-form"[^>]*\baction="([^"]+)"`),
}

func (p testPage) form(id string) (string, bool) {
	m := formAction[id].FindStringSubmatch(p.body)
	if m == nil {
		return "", false
	}
	return html.UnescapeString(m[1]), true
}

func ownClient(redirect func(*http.Request, []*http.Request) error) *http.Client {
	return &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, IdleConnTimeout: 5 * time.Second}, CheckRedirect: redirect}
}

type testBrowser struct {
	client *http.Client
	home   string
	ip     string
	stop   string
	jar    map[string]string
}

func newTestBrowser(home, ip, github string) *testBrowser {
	return &testBrowser{
		client: ownClient(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }),
		home:   home, ip: ip, jar: map[string]string{"gh_login": github},
	}
}

func (b *testBrowser) once(t *testing.T, method, address, host string, form url.Values) (testPage, string) {
	t.Helper()
	if form == nil {
		return b.send(t, method, address, host, "", nil)
	}
	return b.send(t, method, address, host, "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
}

func (b *testBrowser) send(t *testing.T, method, address, host, kind string, body io.Reader) (testPage, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, body)
	if err != nil {
		t.Fatal(err)
	}
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	req.Header.Set("Accept", "text/html,application/json")
	if host != "" {
		req.Host = host
	}
	if strings.HasPrefix(address, b.home) || host != "" {
		req.Header.Set("X-Forwarded-For", b.ip)
		req.Header.Set("Origin", b.home)
	}
	for name, value := range b.jar {
		req.Header.Add("Cookie", name+"="+value)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxTestPage))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 || c.Value == "" || (!c.Expires.IsZero() && c.Expires.Before(time.Now())) {
			delete(b.jar, c.Name)
			continue
		}
		b.jar[c.Name] = c.Value
		if c.Quoted {
			b.jar[c.Name] = `"` + c.Value + `"`
		}
	}
	page := testPage{at: req.URL, code: resp.StatusCode, body: string(raw)}
	if resp.StatusCode < 300 || resp.StatusCode > 399 {
		return page, ""
	}
	next, err := req.URL.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return page, next.String()
}

func (b *testBrowser) open(t *testing.T, method, address string, form url.Values) testPage {
	t.Helper()
	for range maxRedirects {
		page, next := b.once(t, method, address, "", form)
		if next == "" {
			page.at, _ = url.Parse(address)
			return page
		}
		if b.stop != "" && strings.HasPrefix(next, b.stop) {
			to, _ := url.Parse(next)
			return testPage{at: to, code: page.code}
		}
		method, address, form = http.MethodGet, next, nil
	}
	t.Fatalf("more than %d redirects, the last one to %s", maxRedirects, strings.SplitN(address, "?", 2)[0])
	return testPage{}
}

func (b *testBrowser) answer(t *testing.T, p testPage, who realmPerson, password string) testPage {
	t.Helper()
	next, ok := p.form("kc-form-login")
	if !ok {
		return p
	}
	p = b.open(t, http.MethodPost, next, url.Values{"username": {who.Username}, "password": {password}, "credentialId": {""}})
	if next, ok = p.form("kc-otp-login-form"); ok {
		p = b.open(t, http.MethodPost, next, url.Values{"otp": {oneTimeCode(who.seed(), time.Now())}})
	}
	return p
}

type realmAdmin struct {
	server string
	realm  string
	who    realmPerson
	client *http.Client
}

func (a *realmAdmin) token(t *testing.T) string {
	t.Helper()
	form := url.Values{"grant_type": {"password"}, "client_id": {"admin-cli"}, "username": {a.who.Username}, "password": {a.who.password()}}
	req, err := http.NewRequestWithContext(context.WithoutCancel(t.Context()), http.MethodPost, a.server+"/realms/"+a.realm+"/protocol/openid-connect/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Token string `json:"access_token"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxTestPage)).Decode(&out); err != nil || out.Token == "" {
		t.Fatalf("the administrator of the realm did not get a token: %d %s %v", resp.StatusCode, out.Error, err)
	}
	return out.Token
}

func (a *realmAdmin) call(t *testing.T, method, path string, in, out any) {
	t.Helper()
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.WithoutCancel(t.Context()), method, a.server+"/admin/realms/"+a.realm+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+a.token(t))
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxTestPage))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		t.Fatalf("%s %s: %d %.200s", method, path, resp.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

type named struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"providerId"`
	Config   string `json:"authenticationConfig"`
}

func (a *realmAdmin) idOf(t *testing.T, path string) string {
	t.Helper()
	var found []named
	a.call(t, http.MethodGet, path, nil, &found)
	if len(found) != 1 {
		t.Fatalf("%s found %d, want 1", path, len(found))
	}
	return found[0].ID
}

func (a *realmAdmin) person(t *testing.T, name string) string {
	t.Helper()
	return "/users/" + a.idOf(t, "/users?exact=true&username="+url.QueryEscape(name))
}

func (a *realmAdmin) move(t *testing.T, name, from, to string) {
	t.Helper()
	who := a.person(t, name)
	a.call(t, http.MethodDelete, who+"/groups/"+a.idOf(t, "/groups?exact=true&search="+url.QueryEscape(from)), nil, nil)
	a.call(t, http.MethodPut, who+"/groups/"+a.idOf(t, "/groups?exact=true&search="+url.QueryEscape(to)), nil, nil)
}

func (a *realmAdmin) enable(t *testing.T, name string, on bool) {
	t.Helper()
	a.call(t, http.MethodPut, a.person(t, name), map[string]bool{"enabled": on}, nil)
}

func (a *realmAdmin) makeAgain(t *testing.T, who realmPerson) {
	t.Helper()
	a.call(t, http.MethodDelete, a.person(t, who.Username), nil, nil)
	a.call(t, http.MethodPost, "/users", map[string]any{
		"username": who.Username, "email": who.Email, "emailVerified": true, "firstName": who.First, "lastName": who.Last, "enabled": true, "groups": who.Groups,
		"credentials": []map[string]any{{"type": "password", "value": who.password(), "temporary": false}},
	}, nil)
}

func (a *realmAdmin) signOut(t *testing.T, name string) {
	t.Helper()
	a.call(t, http.MethodPost, a.person(t, name)+"/logout", nil, nil)
}

func (a *realmAdmin) register(t *testing.T, client, provider, public string) {
	t.Helper()
	var found []map[string]any
	a.call(t, http.MethodGet, "/clients?clientId="+url.QueryEscape(client), nil, &found)
	if len(found) != 1 {
		t.Fatalf("%d clients are called %s", len(found), client)
	}
	doc := found[0]
	attributes, _ := doc["attributes"].(map[string]any)
	if attributes == nil {
		t.Fatalf("the client %s has no attributes", client)
	}
	doc["redirectUris"] = []string{public + "/auth/callback/" + provider}
	attributes["post.logout.redirect.uris"] = public + "/"
	attributes["backchannel.logout.url"] = public + "/auth/backchannel-logout/" + provider
	a.call(t, http.MethodPut, "/clients/"+fmt.Sprint(doc["id"]), doc, nil)
}

func (a *realmAdmin) nameFactors(t *testing.T) {
	t.Helper()
	var steps []named
	a.call(t, http.MethodGet, "/authentication/flows/browser/executions", nil, &steps)
	done := 0
	for _, s := range steps {
		value := map[string]string{"auth-username-password-form": "pwd", "auth-otp-form": "otp"}[s.Provider]
		if value == "" {
			continue
		}
		done++
		if s.Config != "" {
			continue
		}
		a.call(t, http.MethodPost, "/authentication/executions/"+s.ID+"/config", map[string]any{
			"alias": "mitoshi-test-" + value, "config": map[string]string{"default.reference.value": value, "default.reference.maxAge": "3600"},
		}, nil)
	}
	if done != 2 {
		t.Fatalf("the browser flow has %d of the two steps that sign a person in", done)
	}
}

func (a *realmAdmin) rotate(t *testing.T) {
	t.Helper()
	var realm named
	a.call(t, http.MethodGet, "", nil, &realm)
	a.call(t, http.MethodPost, "/components", map[string]any{
		"name": rotatedKey, "providerId": "rsa-generated", "providerType": keyProviders, "parentId": realm.ID,
		"config": map[string][]string{"priority": {"200"}, "enabled": {"true"}, "active": {"true"}, "algorithm": {"RS256"}, "keySize": {"2048"}},
	}, nil)
}

func (a *realmAdmin) dropRotated(t *testing.T) {
	t.Helper()
	var keys []named
	a.call(t, http.MethodGet, "/components?type="+keyProviders, nil, &keys)
	for _, k := range keys {
		if k.Name == rotatedKey {
			a.call(t, http.MethodDelete, "/components/"+k.ID, nil, nil)
		}
	}
}
