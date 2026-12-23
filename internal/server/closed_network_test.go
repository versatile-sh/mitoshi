package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	replicaNamesEnv = "MITOSHI_TEST_REPLICA_NAMES"

	companyGitHub = "github.example.com"
	companyLogin  = "login.example.com"
	companySIEM   = "siem.example.com"
)

func noNames(path string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		here, there := net.Pipe()
		go knowNoName(there, path)
		return here, nil
	}}
}

func knowNoName(conn net.Conn, path string) {
	defer func() { _ = conn.Close() }()
	for {
		var size [2]byte
		if _, err := io.ReadFull(conn, size[:]); err != nil {
			return
		}
		ask := make([]byte, binary.BigEndian.Uint16(size[:]))
		if _, err := io.ReadFull(conn, ask); err != nil {
			return
		}
		var name []string
		at := 12
		for ask[at] != 0 {
			name = append(name, string(ask[at+1:at+1+int(ask[at])]))
			at += 1 + int(ask[at])
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			panic(err)
		}
		_, _ = f.WriteString(strings.Join(name, ".") + "\n")
		_ = f.Close()
		answer := slices.Concat(ask[:2], []byte{0x81, 0x83, 0, 1, 0, 0, 0, 0, 0, 0}, ask[12:at+5])
		if _, err := conn.Write(binary.BigEndian.AppendUint16(nil, uint16(len(answer)))); err != nil {
			return
		}
		if _, err := conn.Write(answer); err != nil {
			return
		}
	}
}

type wayOut struct {
	mu    sync.Mutex
	ways  map[string]string
	asked map[string]int
}

func (g *wayOut) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	g.asked[r.Host]++
	to := g.ways[r.Host]
	g.mu.Unlock()
	if r.Method != http.MethodConnect || to == "" {
		http.Error(w, "this network has no way there", http.StatusForbidden)
		return
	}
	there, err := net.Dial("tcp", to)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	here, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		panic(err)
	}
	_, _ = io.WriteString(here, "HTTP/1.1 200 OK\r\n\r\n")
	pass := func(to, from net.Conn) {
		_, _ = io.Copy(to, from)
		_ = to.Close()
	}
	go pass(there, here)
	pass(here, there)
}

func (g *wayOut) hosts() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Sorted(maps.Keys(g.asked))
}

func (g *wayOut) open(t *testing.T, host string, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ways[host+":443"] = srv.Listener.Addr().String()
	return srv
}

func TestAServerInAClosedNetworkAsksOnlyWhomItsConfigurationNames(t *testing.T) {
	c := newCluster(t)
	c.github.set(1, "completed", "success")
	c.github.set(2, "completed", "failure")
	key, _ := testKeys(t)
	out := &wayOut{ways: map[string]string{}, asked: map[string]int{}}
	proxy := httptest.NewServer(out)
	t.Cleanup(proxy.Close)

	hub := http.NewServeMux()
	hub.Handle("/", c.github.handler("closed"))
	hub.HandleFunc("GET /_services/token/.well-known/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{jwk("job", &key.PublicKey)}})
	})
	hub.HandleFunc("POST /api/graphql", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":{"repository":{}}}`)
	})
	login := http.NewServeMux()
	login.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		const at = "https://" + companyLogin
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": at, "authorization_endpoint": at + "/authorize", "token_endpoint": at + "/token", "jwks_uri": at + "/jwks",
		})
	})
	ca := filepath.Join(c.dir, "company-ca.pem")
	cert := out.open(t, companyGitHub, hub).Certificate()
	out.open(t, companyLogin, login)
	out.open(t, companySIEM, c.siem)
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	names := filepath.Join(c.dir, "names")
	c.change = func(config map[string]any) []string {
		config["github"].(map[string]any)["api_url"] = "https://" + companyGitHub + "/api/v3"
		config["auth"] = map[string]any{"providers": []any{
			map[string]any{"kind": "github"},
			map[string]any{"kind": "oidc", "id": "corp", "issuer": "https://" + companyLogin, "client_id": "mitoshi", "client_secret_env": "MITOSHI_CLIENT_SECRET"},
		}}
		config["audit"].(map[string]any)["streams"].([]any)[0].(map[string]any)["address"] = "https://" + companySIEM + "/services/collector"
		return []string{"HTTPS_PROXY=" + proxy.URL, "HTTP_PROXY=" + proxy.URL, "SSL_CERT_FILE=" + ca, replicaNamesEnv + "=" + names}
	}

	r := c.start("closed")[0]
	alice := c.signIn(t, "alice", r, r)
	soon(t, "the server knows the runs", func() bool {
		_, body := alice.ask(r, http.MethodGet, "/api/runs?repo="+replicaRepo, "")
		return strings.Contains(body, `"id":1,`) && strings.Contains(body, `"id":2,`)
	})
	nobody := &visitor{t: t, cookies: map[string]string{}}
	if resp, body := nobody.ask(r, http.MethodGet, "/auth/login/corp", ""); !strings.HasPrefix(resp.Header.Get("Location"), "https://"+companyLogin+"/authorize?") {
		t.Errorf("sign-in at the provider of the company: %d %s %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	if _, body := nobody.ask(r, http.MethodGet, "/api/config", ""); strings.Contains(body, companyGitHub) {
		t.Errorf("somebody who is not signed in reads which GitHub the company has: %s", body)
	}
	if _, body := alice.ask(r, http.MethodGet, "/api/config", ""); !strings.Contains(body, `"github_web":"https://`+companyGitHub+`"`) {
		t.Errorf("the page does not know the GitHub of the company: %s", body)
	}
	now := time.Now().Unix()
	job := mint(t, key, "job", map[string]any{
		"iss": "https://" + companyGitHub + "/_services/token", "aud": "mitoshi", "iat": now, "exp": now + 300, "repository": replicaRepo, "run_id": "1", "run_attempt": "1",
	})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, r.url+"/api/ingest?repo="+replicaRepo+"&run_id=1&run_attempt=1", ndjson(`{"job_id":10}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = replicaHost
	req.Header.Set("Authorization", "Bearer "+job)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _ = resp.Body.Close(); resp.StatusCode >= 300 {
		t.Errorf("samples of a job of the company's GitHub: %d", resp.StatusCode)
	}
	deliver(t, r, "workflow_run", "delivery-1", c.runHook(2, "completed"))

	for _, path := range everyRead(t) {
		if resp, body := alice.ask(r, http.MethodGet, path, ""); resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusGatewayTimeout {
			t.Errorf("GET %s = %d %s", path, resp.StatusCode, tailOf(body, 200))
		}
	}
	c.assertAuditArrived(t)

	if resp, _ := alice.ask(r, http.MethodGet, "/", ""); strings.Contains(resp.Header.Get("Content-Security-Policy"), "https:") {
		t.Errorf("the page may load from outside: %s", resp.Header.Get("Content-Security-Policy"))
	}
	if got, want := out.hosts(), []string{companyGitHub + ":443", companyLogin + ":443", companySIEM + ":443"}; !slices.Equal(got, want) {
		t.Errorf("the server asked the proxy for %v, want %v", got, want)
	}
	if asked, err := os.ReadFile(names); err == nil {
		t.Errorf("the server looked up names past the proxy: %s", asked)
	}
	if _, err := noNames(names).LookupHost(t.Context(), "elsewhere.example.org"); err == nil {
		t.Error("a name was found")
	}
	if asked, _ := os.ReadFile(names); !strings.HasPrefix(string(asked), "elsewhere.example.org\n") {
		t.Errorf("this test does not hear who looks up a name: %q", asked)
	}
}

func everyRead(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/routes.golden")
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for line := range strings.Lines(string(raw)) {
		route, read := strings.CutPrefix(strings.TrimSpace(line), "GET ")
		if read && !strings.Contains(route, "{") {
			paths[route] = true
		}
	}
	for _, p := range aheadPages(e2eIDs{"none", "none", "none", "none"}) {
		paths[strings.NewReplacer("o/r", replicaRepo, "id=100", "id=1", "/100/", "/1/").Replace(p.address())] = true
	}
	maps.DeleteFunc(paths, func(path string, _ bool) bool {
		return strings.HasPrefix(path, "/api/stream") || strings.HasPrefix(path, "/auth/") || path == "/mcp" || path == "/metrics"
	})
	if len(paths) < 120 {
		t.Fatalf("only %d addresses", len(paths))
	}
	return slices.Sorted(maps.Keys(paths))
}
