package server

import (
	"cmp"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
)

type endless struct {
	head string
	read int64
}

func (e *endless) Read(p []byte) (int, error) {
	n := copy(p, e.head)
	e.head = e.head[n:]
	for i := n; i < len(p); i++ {
		p[i] = 'x'
	}
	e.read += int64(len(p))
	return len(p), nil
}

func (e *endless) Close() error { return nil }

func teamRoutes(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/routes.golden")
	if err != nil {
		t.Fatal(err)
	}
	_, team, _ := strings.Cut(string(raw), "\n# server-auth\n")
	var out []string
	for line := range strings.Lines(team) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	if len(out) < 100 {
		t.Fatalf("only %d routes", len(out))
	}
	return out
}

func requestTo(pattern string, body io.ReadCloser) *http.Request {
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		method, path = http.MethodGet, pattern
	}
	path = strings.ReplaceAll(path, "{$}", "")
	for strings.Contains(path, "{") {
		head, rest, _ := strings.Cut(path, "{")
		_, tail, _ := strings.Cut(rest, "}")
		path = head + "x" + tail
	}
	r := httptest.NewRequest(method, "https://va.example.com"+path, nil)
	if body != nil {
		r.Body, r.ContentLength = body, -1
	}
	return r
}

func TestEveryRouteOfATeamServerCountsRequests(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{
		Auth: &auth.Auth{ClientID: "c", ClientSecret: secrets.Fixed("s")}, SCIMToken: secrets.Fixed("scim"), Repos: []string{"o/web"},
		Limits: guard.Limits{AddressRate: 1e-9, AddressBurst: 1, CallerRate: 1, CallerBurst: 1e6, AddressAtOnce: 8, CallerAtOnce: 8, AtOnce: 8},
	})
	h := s.Handler()
	for i, pattern := range teamRoutes(t) {
		var last *httptest.ResponseRecorder
		for range 2 {
			r := requestTo(pattern, nil)
			r.RemoteAddr = fmt.Sprintf("10.0.%d.%d:4000", i/250, i%250)
			last = httptest.NewRecorder()
			h.ServeHTTP(last, r)
		}
		if pattern == "GET /healthz" || pattern == "GET /readyz" {
			if last.Code != http.StatusOK {
				t.Errorf("%s answered %d: a probe must pass, or a flood restarts the server", pattern, last.Code)
			}
			continue
		}
		if last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") != "1" {
			t.Errorf("%s answered %d to an address over its limit, retry after %q", pattern, last.Code, last.Header().Get("Retry-After"))
		}
	}
}

func TestEveryRouteStopsReadingABodyThatIsTooLarge(t *testing.T) {
	t.Parallel()
	f, admin := govAdmin(t)
	ingest := createToken(t, f, admin, `{"name":"ingest","scopes":["ingest"],"expires_in_days":1}`)
	const slack = 1 << 20
	read := 0
	routes := teamRoutes(t)
	slices.SortStableFunc(routes, func(a, b string) int {
		return cmp.Compare(strings.Count(a, " /auth/"), strings.Count(b, " /auth/"))
	})
	for _, pattern := range routes {
		body := &endless{head: `{"a":"`}
		r := requestTo(pattern, body)
		most := int64(guard.MaxRequestBody)
		switch path := r.URL.Path; {
		case path == "/api/webhook":
			r.Header.Set("X-Hub-Signature-256", "sha256="+strings.Repeat("0", 64))
			r.Header.Set("X-GitHub-Event", "push")
			r.Header.Set("X-GitHub-Delivery", "d")
			most = guard.MaxAnyBody
		case strings.HasPrefix(path, "/api/ingest"), path == "/api/mcp/report":
			r.Header.Set("Authorization", "Bearer "+ingest.Secret)
		default:
			r.AddCookie(admin)
			r.Header.Set("Origin", "https://va.example.com")
			r.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, r)
		if body.read > most+slack {
			t.Errorf("%s read %d bytes", pattern, body.read)
		}
		if body.read > 0 && rec.Code < 300 {
			t.Errorf("%s accepted a body without an end: %d", pattern, rec.Code)
		}
		if body.read > 0 {
			read++
		}
	}
	if read < 16 {
		t.Fatalf("only %d routes read a body", read)
	}
}
