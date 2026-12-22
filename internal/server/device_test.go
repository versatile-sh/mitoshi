package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

type fakeDeviceGitHub struct {
	srv        *httptest.Server
	mu         sync.Mutex
	replies    []string
	tokenCalls int
	codeBody   string
	codeStatus int
}

func newFakeDeviceGitHub(t *testing.T, replies ...string) *fakeDeviceGitHub {
	t.Helper()
	f := &fakeDeviceGitHub{
		replies:    replies,
		codeStatus: http.StatusOK,
		codeBody:   `{"device_code":"dev-123","user_code":"WDJB-MJHT","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`,
	}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		switch r.URL.Path {
		case "/login/device/code":
			if r.PostForm.Get("client_id") != "cid" {
				http.Error(w, "bad client", http.StatusBadRequest)
				return
			}
			w.WriteHeader(f.codeStatus)
			_, _ = w.Write([]byte(f.codeBody))
		case "/login/oauth/access_token":
			if r.PostForm.Get("device_code") != "dev-123" || r.PostForm.Get("grant_type") != auth.DeviceGrant {
				http.Error(w, "bad grant", http.StatusBadRequest)
				return
			}
			f.tokenCalls++
			body := `{"error":"authorization_pending"}`
			if len(f.replies) > 0 {
				body, f.replies = f.replies[0], f.replies[1:]
			}
			_, _ = w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDeviceGitHub) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenCalls
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newDeviceFlow(gh *fakeDeviceGitHub, c *clock) *auth.DeviceFlow {
	return &auth.DeviceFlow{ClientID: "cid", WebBase: gh.srv.URL, Now: c.now}
}

func TestDeviceFlowStateMachine(t *testing.T) {
	t.Parallel()
	gh := newFakeDeviceGitHub(t,
		`{"error":"authorization_pending"}`,
		`{"error":"slow_down"}`,
		`{"access_token":"gho_device","token_type":"bearer"}`,
	)
	c := &clock{t: time.Unix(1700000000, 0)}
	d := newDeviceFlow(gh, c)
	ctx := context.Background()
	start, err := d.Start(ctx)
	if err != nil || start.UserCode != "WDJB-MJHT" || start.Interval != 5 || start.Handle == "" {
		t.Fatalf("start = %+v %v", start, err)
	}

	step := func(wait time.Duration, want auth.DeviceStatus, interval int) auth.DevicePoll {
		t.Helper()
		c.advance(wait)
		p, err := d.Poll(ctx, start.Handle)
		if err != nil || p.Status != want || (interval != 0 && p.Interval != interval) {
			t.Fatalf("poll = %+v %v, want %s interval %d", p, err, want, interval)
		}
		return p
	}

	step(0, auth.DeviceSlowDown, 10)
	if gh.calls() != 0 {
		t.Fatalf("an early poll must not reach GitHub, calls = %d", gh.calls())
	}
	step(10*time.Second, auth.DevicePending, 10)
	step(10*time.Second, auth.DeviceSlowDown, 15)
	done := step(15*time.Second, auth.DeviceAuthorized, 0)
	if done.Token != "gho_device" {
		t.Fatalf("token = %q", done.Token)
	}
	if b, _ := json.Marshal(done); strings.Contains(string(b), "gho_device") {
		t.Fatalf("the token must never be serialized: %s", b)
	}
	step(15*time.Second, auth.DeviceExpired, 0)
}

func TestDeviceFlowTerminalStates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		reply string
		want  auth.DeviceStatus
	}{
		{`{"error":"access_denied"}`, auth.DeviceDenied},
		{`{"error":"expired_token"}`, auth.DeviceExpired},
		{`{"error":"incorrect_device_code"}`, auth.DeviceDenied},
	}
	for _, tc := range tests {
		gh := newFakeDeviceGitHub(t, tc.reply)
		c := &clock{t: time.Unix(1700000000, 0)}
		d := newDeviceFlow(gh, c)
		start, err := d.Start(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		c.advance(6 * time.Second)
		p, err := d.Poll(context.Background(), start.Handle)
		if err != nil || p.Status != tc.want || p.Token != "" {
			t.Fatalf("%s: poll = %+v %v", tc.reply, p, err)
		}
		again, _ := d.Poll(context.Background(), start.Handle)
		if again.Status != auth.DeviceExpired {
			t.Fatalf("a finished flow must be gone, got %s", again.Status)
		}
	}
}

func TestDeviceFlowExpiresByClock(t *testing.T) {
	t.Parallel()
	gh := newFakeDeviceGitHub(t)
	c := &clock{t: time.Unix(1700000000, 0)}
	d := newDeviceFlow(gh, c)
	start, err := d.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	c.advance(16 * time.Minute)
	p, err := d.Poll(context.Background(), start.Handle)
	if err != nil || p.Status != auth.DeviceExpired || gh.calls() != 0 {
		t.Fatalf("poll = %+v %v calls=%d", p, err, gh.calls())
	}
	if p, _ := d.Poll(context.Background(), "unknown"); p.Status != auth.DeviceExpired {
		t.Fatalf("unknown handle = %s", p.Status)
	}
}

func TestDeviceFlowStartRefusesBadUpstream(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		status int
		body   string
	}{{http.StatusInternalServerError, `{}`}, {http.StatusOK, `{"user_code":"X"}`}, {http.StatusOK, `not json`}} {
		gh := newFakeDeviceGitHub(t)
		gh.codeStatus, gh.codeBody = tc.status, tc.body
		if _, err := newDeviceFlow(gh, &clock{t: time.Unix(1700000000, 0)}).Start(context.Background()); err == nil {
			t.Errorf("status %d body %q must fail", tc.status, tc.body)
		}
	}
}

func postJSON(h http.Handler, target, body string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestDeviceEndpointsIssueABearerSession(t *testing.T) {
	t.Parallel()
	gh := newFakeDeviceGitHub(t, `{"error":"authorization_pending"}`, `{"access_token":"tok-alice"}`)
	f := newAuthFixture(t)
	c := &clock{t: time.Unix(1700000000, 0)}
	f.auth.Device = newDeviceFlow(gh, c)
	st := &fakeStore{}
	s := newTestServer(t, newFakeHub(), st, Options{Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/r"}, SecureCookies: true})
	h := s.Handler()

	rec := postJSON(h, "/auth/device/start", "", nil)
	var start auth.DeviceStart
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &start) != nil || start.UserCode == "" {
		t.Fatalf("start = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "dev-123") {
		t.Fatal("the device code must stay on the server")
	}
	poll := func() map[string]any {
		c.advance(6 * time.Second)
		rec := postJSON(h, "/auth/device/poll", `{"handle":"`+start.Handle+`"}`, nil)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	if got := poll(); got["status"] != "pending" {
		t.Fatalf("first poll = %v", got)
	}
	done := poll()
	session, _ := done["session"].(string)
	if done["status"] != "authorized" || done["login"] != "alice" || session == "" {
		t.Fatalf("second poll = %v", done)
	}
	if strings.Contains(session, "tok-alice") {
		t.Fatal("the GitHub token leaked into the session value")
	}
	cfg := do(h, http.MethodGet, "/api/config", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+session) })
	var doc map[string]any
	_ = json.Unmarshal(cfg.Body.Bytes(), &doc)
	if doc["user"] != "alice" {
		t.Fatalf("config with bearer = %v", doc)
	}
	if bad := postJSON(h, "/auth/device/poll", `{}`, nil); bad.Code != http.StatusBadRequest {
		t.Fatalf("poll without a handle = %d", bad.Code)
	}
	if actions := st.auditActions(); len(actions) == 0 || actions[len(actions)-1] != "login" {
		t.Fatalf("audit = %v", actions)
	}
}

func TestDeviceClientLoginPollsAtTheServerPace(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	replies := []string{
		`{"status":"pending","interval":5}`,
		`{"status":"slow_down","interval":10}`,
		`{"status":"authorized","login":"alice","session":"signed.value","expires_at":"2030-01-01T00:00:00Z"}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/device/start":
			_, _ = w.Write([]byte(`{"handle":"h1","user_code":"AAAA-BBBB","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`))
		case "/auth/device/poll":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["handle"] != "h1" {
				http.Error(w, "bad handle", http.StatusBadRequest)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			_, _ = w.Write([]byte(replies[0]))
			replies = replies[1:]
		}
	}))
	t.Cleanup(srv.Close)
	var out bytes.Buffer
	var waits []time.Duration
	c := &deviceClient{
		Server: srv.URL, HTTP: srv.Client(), Out: &out, Now: func() time.Time { return time.Unix(1700000000, 0) },
		Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil },
	}
	cred, err := c.Login(context.Background())
	if err != nil || cred.Login != "alice" || cred.Session != "signed.value" || cred.Server != srv.URL {
		t.Fatalf("cred = %+v %v", cred, err)
	}
	if !strings.Contains(out.String(), "AAAA-BBBB") || strings.Contains(out.String(), "signed.value") {
		t.Fatalf("output = %q", out.String())
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second}
	if len(waits) != 3 || waits[0] != want[0] || waits[1] != want[1] || waits[2] != want[2] {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
}

func TestDeviceClientLoginReportsDenial(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/device/start" {
			_, _ = w.Write([]byte(`{"handle":"h","user_code":"X","verification_uri":"u","expires_in":900,"interval":1}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"denied","reason":"no_access"}`))
	}))
	t.Cleanup(srv.Close)
	c := &deviceClient{
		Server: srv.URL, HTTP: srv.Client(), Out: &bytes.Buffer{},
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	if _, err := c.Login(context.Background()); err == nil || !strings.Contains(err.Error(), "no access binding") {
		t.Fatalf("err = %v", err)
	}
}

func TestCredentialStoreIsPrivate(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir, err := CredentialDir(func(k string) string {
		if k == "XDG_CONFIG_HOME" {
			return filepath.Join(home, "xdg")
		}
		return ""
	}, func() (string, error) { return home, nil })
	if err != nil || dir != filepath.Join(home, "xdg", "mitoshi", "keyring") {
		t.Fatalf("dir = %q %v", dir, err)
	}
	fallback, _ := CredentialDir(func(string) string { return "" }, func() (string, error) { return home, nil })
	if fallback != filepath.Join(home, ".config", "mitoshi", "keyring") {
		t.Fatalf("fallback = %q", fallback)
	}
	cred := Credential{Server: "https://mitoshi.example.com", Login: "alice", Session: "s", ExpiresAt: time.Unix(1700003600, 0)}
	if err := SaveCredential(dir, cred); err != nil {
		t.Fatal(err)
	}
	di, _ := os.Stat(dir)
	fi, _ := os.Stat(credentialFile(dir, cred.Server))
	if di.Mode().Perm() != 0o700 || fi.Mode().Perm() != 0o600 {
		t.Fatalf("modes = %v %v", di.Mode().Perm(), fi.Mode().Perm())
	}
	got, err := LoadCredential(dir, "https://mitoshi.example.com/")
	if err != nil || got.Session != "s" || got.Expired(time.Unix(1700000000, 0)) || !got.Expired(time.Unix(1700003600, 0)) {
		t.Fatalf("got = %+v %v", got, err)
	}
	if err := os.Chmod(credentialFile(dir, cred.Server), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCredential(dir, cred.Server); err == nil {
		t.Fatal("a world-readable credential must be refused")
	}
}

func TestNormalizeServer(t *testing.T) {
	t.Parallel()
	for in, ok := range map[string]bool{
		"https://m.example.com": true, "https://m.example.com/": true, "http://127.0.0.1:8080": true,
		"http://localhost:8080": true, "http://m.example.com": false, "https://u:p@m.example.com": false,
		"https://m.example.com/x": false, "": false, "ftp://m.example.com": false,
	} {
		if _, err := normalizeServer(in); (err == nil) != ok {
			t.Errorf("%q: err = %v, want ok=%v", in, err, ok)
		}
	}
}

func TestDeviceFlowIsOffWhenGitHubIsNotASignInMethod(t *testing.T) {
	t.Parallel()
	gh := newFakeDeviceGitHub(t, `{"access_token":"tok-alice"}`)
	f := newAuthFixture(t)
	f.auth.IDP = &oidc.IDP{Issuer: "https://idp.example.com", ClientID: "c", ClientSecret: secrets.Fixed("s"), PublicURL: "https://va.example.com"}
	f.auth.Device = newDeviceFlow(gh, &clock{t: time.Unix(1700000000, 0)})
	s := newTestServer(t, newFakeHub(), &fakeStore{}, Options{Mode: core.ModeServer, Auth: f.auth, Repos: []string{"o/r"}})
	for _, path := range []string{"/auth/device/start", "/auth/device/poll"} {
		if rec := postJSON(s.Handler(), path, `{"handle":"x"}`, nil); rec.Code == http.StatusOK {
			t.Fatalf("%s must not issue a GitHub session when the identity provider is the sign-in method", path)
		}
	}
	if gh.calls() != 0 {
		t.Fatal("GitHub must not be asked")
	}
}
