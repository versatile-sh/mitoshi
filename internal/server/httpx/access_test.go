package httpx

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type browser struct {
	host    string
	accept  string
	cookies []*http.Cookie
}

func (b *browser) open(g *AccessGate, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	req.Host = b.host
	req.Header.Set("Accept", b.accept)
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	g.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })).ServeHTTP(rec, req)
	b.cookies = append(b.cookies, rec.Result().Cookies()...)
	return rec
}

func TestABrowserStaysSignedInOverARestart(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	o := AccessOptions{File: filepath.Join(t.TempDir(), "state", "browsers.json"), Now: func() time.Time { return now }}
	b := &browser{host: "127.0.0.1:7788"}
	if rec := b.open(NewAccessGate("first", o), http.MethodGet, "/?access=first"); rec.Code != http.StatusSeeOther || len(b.cookies) != 1 {
		t.Fatalf("the link: %d, cookies %v", rec.Code, b.cookies)
	}
	c := b.cookies[0]
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.MaxAge != int(accessTTL/time.Second) {
		t.Errorf("cookie = %+v", c)
	}
	kept, err := os.ReadFile(o.File)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(o.File); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
	if strings.Contains(string(kept), c.Value) || strings.Contains(string(kept), "first") {
		t.Error("the file holds what opens the pages")
	}
	for _, step := range []struct {
		after time.Duration
		want  int
	}{{time.Hour, http.StatusNoContent}, {accessTTL - 2*time.Hour, http.StatusNoContent}, {time.Hour, http.StatusUnauthorized}} {
		now = now.Add(step.after)
		if rec := b.open(NewAccessGate("other", o), http.MethodGet, "/api/runs"); rec.Code != step.want {
			t.Errorf("%s later: %d, want %d", step.after, rec.Code, step.want)
		}
	}
}

func TestTheLinkIsForOneNewBrowser(t *testing.T) {
	t.Parallel()
	o := AccessOptions{File: filepath.Join(t.TempDir(), "browsers.json")}
	known := &browser{host: "localhost:7788"}
	known.open(NewAccessGate("first", o), http.MethodGet, "/?access=first")
	g := NewAccessGate("second", o)
	guest := &browser{host: "localhost:7788"}
	for _, step := range []struct {
		name   string
		b      *browser
		method string
		path   string
		want   int
	}{
		{"a browser that is in opens the link", known, http.MethodGet, "/?access=second", http.StatusSeeOther},
		{"a wrong link", guest, http.MethodGet, "/?access=first", http.StatusUnauthorized},
		{"the link on another address", guest, http.MethodGet, "/api/runs?access=second", http.StatusUnauthorized},
		{"the link as a form", guest, http.MethodPost, "/?access=second", http.StatusUnauthorized},
		{"the link", guest, http.MethodGet, "/?access=second", http.StatusSeeOther},
		{"the page", guest, http.MethodGet, "/api/runs", http.StatusNoContent},
		{"the link again elsewhere", &browser{host: "localhost:7788"}, http.MethodGet, "/?access=second", http.StatusUnauthorized},
		{"what a machine calls", &browser{host: "localhost:7788"}, http.MethodPost, "/api/ingest", http.StatusNoContent},
	} {
		if rec := step.b.open(g, step.method, step.path); rec.Code != step.want {
			t.Errorf("%s: %d, want %d", step.name, rec.Code, step.want)
		}
	}
	if len(known.cookies) != 1 {
		t.Errorf("the browser that was in got %d cookies", len(known.cookies))
	}
}

func TestTheLinkOpensThePageItNames(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		"/?access=once":                              "/",
		"/?range=7d&access=once":                     "/?range=7d",
		"/run/acme/web/12/1?access=once&tab=jobs":    "/run/acme/web/12/1?tab=jobs",
		"/r/acme/a%2Fb.js?access=once":               "/r/acme/a%2Fb.js",
		"//run/acme?access=once":                     "",
		"/no-such-page?access=once":                  "",
		"/assets/index-AbCd1234.js?access=once":      "",
		"http://elsewhere.example/runs?access=once":  "/runs",
		"http://elsewhere.example//runs?access=once": "",
	} {
		b := &browser{host: "localhost:7788"}
		rec := b.open(NewAccessGate("once", AccessOptions{}), http.MethodGet, path)
		code := http.StatusSeeOther
		if want == "" {
			code = http.StatusUnauthorized
		}
		if got := rec.Header().Get("Location"); rec.Code != code || got != want {
			t.Errorf("%s: %d to %q, want %d to %q", path, rec.Code, got, code, want)
		}
	}
}

func TestTwoServersOfOneHostKeepTheirOwnBrowsers(t *testing.T) {
	t.Parallel()
	b := &browser{host: "localhost:7788"}
	first, second := NewAccessGate("a", AccessOptions{}), NewAccessGate("b", AccessOptions{})
	b.open(first, http.MethodGet, "/?access=a")
	b.host = "localhost:7799"
	if rec := b.open(second, http.MethodGet, "/"); rec.Code != http.StatusUnauthorized {
		t.Errorf("the cookie of the other server: %d", rec.Code)
	}
	b.open(second, http.MethodGet, "/?access=b")
	b.host = "localhost:7788"
	if rec := b.open(first, http.MethodGet, "/"); rec.Code != http.StatusNoContent {
		t.Errorf("the first server after the second: %d", rec.Code)
	}
}

func TestACookieOverHTTPSHasThePrefixOfItsHost(t *testing.T) {
	t.Parallel()
	g, b := NewAccessGate("once", AccessOptions{Secure: true}), &browser{host: "ci.example.com:8443"}
	b.open(g, http.MethodGet, "/?access=once")
	if len(b.cookies) != 1 {
		t.Fatalf("%d cookies", len(b.cookies))
	}
	c := b.cookies[0]
	if c.Name != "__Host-mitoshi_access_8443" || !c.Secure || c.Path != "/" || c.Domain != "" {
		t.Errorf("a browser refuses this cookie: %s", c.Raw)
	}
	if rec := b.open(g, http.MethodGet, "/"); rec.Code != http.StatusNoContent {
		t.Errorf("the browser that was let in: %d", rec.Code)
	}
	b.cookies = []*http.Cookie{{Name: "mitoshi_access_8443", Value: c.Value}}
	if rec := b.open(g, http.MethodGet, "/"); rec.Code != http.StatusUnauthorized {
		t.Errorf("the same value under a name that every host of the domain may set: %d", rec.Code)
	}
}

func TestWhoIsNotSignedInIsToldHow(t *testing.T) {
	t.Parallel()
	g := NewAccessGate("once", AccessOptions{})
	for _, tc := range []struct{ accept, path, kind string }{
		{"text/html,*/*;q=0.8", "/", "text/html; charset=utf-8"},
		{"text/html,*/*;q=0.8", "/api/runs", "application/problem+json"},
		{"application/json", "/", "application/problem+json"},
		{"", "/api/runs", "application/problem+json"},
	} {
		b := &browser{host: "localhost:7788", accept: tc.accept}
		rec := b.open(g, http.MethodGet, tc.path)
		if got := rec.Header().Get("Content-Type"); rec.Code != http.StatusUnauthorized || got != tc.kind {
			t.Errorf("%q asks %s: %d %q, want %q", tc.accept, tc.path, rec.Code, got, tc.kind)
		}
		if strings.Contains(rec.Body.String(), "once\"") || strings.Contains(rec.Body.String(), "access=once") {
			t.Errorf("%s tells the link", tc.path)
		}
	}
}

func TestTheListOfBrowsersIsBoundedAndSurvivesABrokenFile(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "browsers.json")
	for _, text := range []string{"null", "[1]", "{\"a\":", "{\"a\":\"yesterday\"}"} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if g := NewAccessGate("x", AccessOptions{File: file}); len(g.browsers) != 0 {
			t.Errorf("%s: %v", text, g.browsers)
		}
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	o := AccessOptions{File: file, Now: func() time.Time { return now }}
	all := make([]*browser, accessKept+3)
	for i := range all {
		now = now.Add(time.Minute)
		all[i] = &browser{host: "localhost:7788"}
		all[i].open(NewAccessGate(strconv.Itoa(i), o), http.MethodGet, "/?access="+strconv.Itoa(i))
	}
	g := NewAccessGate("x", o)
	if len(g.browsers) != accessKept {
		t.Errorf("%d browsers kept, want %d", len(g.browsers), accessKept)
	}
	for i, want := range map[int]int{0: http.StatusUnauthorized, 2: http.StatusUnauthorized, 3: http.StatusNoContent, len(all) - 1: http.StatusNoContent} {
		if rec := all[i].open(g, http.MethodGet, "/"); rec.Code != want {
			t.Errorf("browser %d: %d, want %d", i, rec.Code, want)
		}
	}
}
