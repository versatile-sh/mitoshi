package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type answers func(r *http.Request) *http.Response

func (a answers) RoundTrip(r *http.Request) (*http.Response, error) { return a(r), nil }

func TestTestsAreAskedAgainWhileTheServerReadsThem(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		asked := 0
		say := func(code int, wait, body string) *http.Response {
			return &http.Response{StatusCode: code, Header: http.Header{"Retry-After": {wait}}, Body: io.NopCloser(strings.NewReader(body))}
		}
		c := New("https://mitoshi.example.com", Credential{Session: "s"})
		c.HTTP = &http.Client{Transport: answers(func(r *http.Request) *http.Response {
			if asked++; asked%3 != 0 {
				return say(http.StatusServiceUnavailable, "5", `{"code":"not_ready"}`)
			}
			if r.URL.RawQuery != "attempt=2&id=7&repo=o%2Fr" {
				t.Errorf("asked %s", r.URL)
			}
			return say(http.StatusOK, "", `{"runs":[{"framework":"go"}],"causes":[{"framework":"go"}],"total":1}`)
		})}
		ref, start := model.RunRef{Repo: "o/r", ID: 7, Attempt: 2}, time.Now()
		if got, err := c.Comparison(t.Context(), ref); err != nil || len(got.Runs) != 1 || time.Since(start) != 10*time.Second {
			t.Errorf("%+v, %v after %v", got, err, time.Since(start))
		}
		if got, err := c.Causes(t.Context(), ref); err != nil || got.Total != 1 {
			t.Errorf("%+v, %v", got, err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		var refused *StatusError
		if _, err := c.Causes(ctx, ref); !errors.As(err, &refused) || refused.Wait != 5*time.Second {
			t.Errorf("a server that never ends: %v", err)
		}
	})
}

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func saved(t *testing.T, server string, exp time.Time) (home func() (string, error), getenv func(string) string) {
	t.Helper()
	xdg := t.TempDir()
	dir, _ := CredentialDir(func(string) string { return xdg }, nil)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(Credential{Server: server, Login: "alice", Session: "sess-1", ExpiresAt: exp})
	if err := os.WriteFile(CredentialFile(dir, server), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return func() (string, error) { return "", errors.New("no home") }, func(k string) string {
		if k == "XDG_CONFIG_HOME" {
			return xdg
		}
		return ""
	}
}

func TestOpenReadsTheSavedSession(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sess-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"repos": []string{"o/r"}})
	}))
	defer srv.Close()
	home, getenv := saved(t, srv.URL, now.Add(time.Hour))
	c, err := Open(srv.URL, getenv, home, now)
	if err != nil {
		t.Fatal(err)
	}
	repos, err := c.Repos(context.Background())
	if err != nil || len(repos) != 1 || repos[0] != "o/r" {
		t.Fatalf("repos = %v err=%v", repos, err)
	}
}

func TestOpenExplainsMissingAndExpiredSessions(t *testing.T) {
	t.Parallel()
	const server = "http://127.0.0.1:9"
	if _, err := Open(server, func(string) string { return t.TempDir() }, nil, now); err == nil || !contains(err.Error(), "mitoshi login --server "+server) {
		t.Fatalf("missing: %v", err)
	}
	home, getenv := saved(t, server, now.Add(-time.Minute))
	if _, err := Open(server, getenv, home, now); err == nil || !contains(err.Error(), "expired") {
		t.Fatalf("expired: %v", err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestA401BecomesAClearLoginInstruction(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	c := New(srv.URL, Credential{Session: "old"})
	_, err := c.Runs(context.Background(), "o/r")
	if !errors.Is(err, ErrUnauthorized) || !contains(err.Error(), "mitoshi login --server "+srv.URL) {
		t.Fatalf("err = %v", err)
	}
}

func TestOtherFailuresCarryTheServerDetail(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"detail":"not found"}`))
	}))
	defer srv.Close()
	_, err := New(srv.URL, Credential{Session: "s"}).RunView(context.Background(), "o/r", 1, 2)
	var se *StatusError
	if !errors.As(err, &se) || se.Code != http.StatusNotFound {
		t.Fatalf("err = %v", err)
	}
}

func TestLogoutToleratesServersWithoutTheEndpoint(t *testing.T) {
	t.Parallel()
	var method, path, auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, auth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	if err := New(srv.URL, Credential{Session: "s"}).Logout(context.Background()); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/auth/logout" || auth != "Bearer s" {
		t.Fatalf("request = %s %s %s", method, path, auth)
	}
}

func TestDeleteCredentialIsIdempotent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	server := "https://mitoshi.example.com"
	file := CredentialFile(dir, server)
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := DeleteCredential(dir, server); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("file still there: %v", err)
	}
	if filepath.Dir(file) != dir {
		t.Fatalf("file outside dir: %s", file)
	}
}

func TestClientNeverFollowsARedirectWithTheBearer(t *testing.T) {
	t.Parallel()
	var leaked bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("Authorization") != ""
	}))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer srv.Close()
	c := New(srv.URL, Credential{Login: "alice", Session: "sess-1"})
	if _, err := c.Repos(context.Background()); err == nil || leaked {
		t.Fatalf("err = %v leaked = %v", err, leaked)
	}
}

func TestClientKeepsTheTransportCauseWithoutTheURL(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	c := New(url, Credential{Session: "sess-1"})
	_, err := c.Repos(context.Background())
	if err == nil || !contains(err.Error(), "not reachable") || contains(err.Error(), "/api/config") {
		t.Fatalf("err = %v", err)
	}
	var ue *neturl.Error
	if errors.As(err, &ue) {
		t.Fatalf("url.Error leaked: %v", err)
	}
}

func TestTheQuarantineOfARepositoryIsRead(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "/api/flaky/quarantine?repo=acme%2Fshop" || r.Header.Get("Authorization") != "Bearer s" {
			t.Errorf("asked %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"quarantined":[{"repo":"acme/shop","suite":"pkg","name":"TestPay","actor":"alice","until":"2027-01-01T00:00:00Z"}]}`))
	}))
	defer srv.Close()
	got, err := New(srv.URL, Credential{Session: "s"}).Quarantine(context.Background(), "acme/shop")
	if err != nil || len(got) != 1 || got[0].Name != "TestPay" || got[0].Until == nil {
		t.Errorf("%+v %v", got, err)
	}
}

func TestAFailedRunComesWithItsReasons(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		conclusion string
		diagnosis  int
		asked      bool
		found      int
	}{
		"failed":                   {"failure", http.StatusOK, true, 1},
		"ran into its limit":       {"timed_out", http.StatusOK, true, 1},
		"passed":                   {"success", http.StatusOK, false, 0},
		"the server cannot say it": {"failure", http.StatusServiceUnavailable, true, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asked := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/run" {
					_, _ = fmt.Fprintf(w, `{"repo":"o/r","id":7,"attempt":2,"conclusion":%q,"jobs":[{"id":1,"name":"unit","status":"completed","conclusion":%q}]}`, tc.conclusion, tc.conclusion)
					return
				}
				asked = r.URL.Path == "/api/run/diagnosis" && r.URL.RawQuery == "attempt=2&id=7&repo=o%2Fr"
				w.WriteHeader(tc.diagnosis)
				_, _ = w.Write([]byte(`{"failures":[{"job_id":1,"kind":"test_failure","title":"TestAdd failed"}],"annotations":[],"delivery":[]}`))
			}))
			defer srv.Close()
			v, err := New(srv.URL, Credential{Session: "s"}).RunView(context.Background(), "o/r", 7, 2)
			if err != nil || len(v.Jobs) != 1 {
				t.Fatalf("view %+v, %v", v, err)
			}
			found := 0
			if v.Diagnosis != nil {
				found = len(v.Diagnosis.Failures)
			}
			if asked != tc.asked || found != tc.found {
				t.Errorf("asked %v, found %d", asked, found)
			}
		})
	}
}
