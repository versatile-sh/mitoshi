package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
)

func testAppPEM(t *testing.T) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}

func newFlow(t *testing.T, ex appExchange) *appCreateFlow {
	t.Helper()
	return &appCreateFlow{
		manifest: localManifest("mitoshi-test", "http://127.0.0.1:1/callback"),
		action:   appActionURL("https://github.com", ""),
		state:    "state-123",
		exchange: ex,
		stateDir: filepath.Join(t.TempDir(), "state"),
		webHost:  "https://github.com",
		done:     make(chan appResult, 1),
	}
}

func TestTheLocalAppAsksForTheRightsOfTheTeamAppButTheMembers(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../deploy/github-app/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var deploy struct {
		Permissions map[string]string `json:"default_permissions"`
	}
	if err := json.Unmarshal(raw, &deploy); err != nil {
		t.Fatal(err)
	}
	want := maps.Clone(deploy.Permissions)
	delete(want, "members")
	if got := localManifest("n", "http://127.0.0.1:1/callback").Permissions; !maps.Equal(got, want) {
		t.Errorf("the App of one machine asks for %v, want what deploy/github-app/manifest.json asks for without the members: %v", got, want)
	}
	for name, right := range want {
		if right != "read" {
			t.Errorf("%s asks for %s", name, right)
		}
	}
}

func TestAppCreateFormPostsManifestToGitHub(t *testing.T) {
	t.Parallel()
	f := newFlow(t, nil)
	rec := httptest.NewRecorder()
	f.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `action="https://github.com/settings/apps/new?state=state-123"`) || !strings.Contains(body, "redirect_url") {
		t.Fatalf("code=%d body=%s", rec.Code, body)
	}
	if strings.Contains(body, "<script") || strings.Contains(body, "onload") || !strings.Contains(body, `<button class="button">Continue to GitHub</button>`) {
		t.Errorf("the page goes to GitHub before anybody read what it asks for: %s", body)
	}
}

func TestAppCreateSaysWhatEachRightIsForBeforeGitHubAsks(t *testing.T) {
	t.Parallel()
	f := newFlow(t, nil)
	rec := httptest.NewRecorder()
	f.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if !strings.Contains(body, "all of them read only") || !strings.Contains(body, "<dt>Contents</dt><dd>The workflow file, for the lines between jobs.") {
		t.Errorf("the page does not say that Contents is the workflow file, read only: %s", body)
	}
	if n := strings.Count(body, "<dt>"); n != len(f.manifest.Permissions) {
		t.Errorf("the page explains %d rights, the App asks for %d", n, len(f.manifest.Permissions))
	}
	guide, err := os.ReadFile("../../docs/guide/06-team-server.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "docs/guide/06-team-server.md#the-rights-of-the-app") || !strings.Contains(string(guide), "\n### The rights of the App\n") {
		t.Error("the page does not lead to the table of the rights")
	}
}

func TestAppCreateCallbackStoresKeyAndNeverEchoesIt(t *testing.T) {
	t.Parallel()
	pemText := testAppPEM(t)
	f := newFlow(t, func(_ context.Context, code string) (manifestConversion, error) {
		if code != "abc" {
			t.Errorf("code=%q", code)
		}
		return manifestConversion{ID: 42, Slug: "mitoshi-test", PEM: pemText}, nil
	})
	rec := httptest.NewRecorder()
	f.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/callback?code=abc&state=state-123", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "https://github.com/apps/mitoshi-test/installations/new") {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	secret := strings.Split(pemText, "\n")[1]
	res := <-f.done
	var out bytes.Buffer
	_, _ = out.WriteString(res.creds.String())
	if strings.Contains(rec.Body.String(), secret) || strings.Contains(out.String(), secret) || res.err != nil || len(res.creds.PrivateKeyPEM) != 0 {
		t.Fatal("key leaked into the response or the result")
	}
	creds, ok, err := github.LoadAppCredentials(f.stateDir)
	if err != nil || !ok || creds.AppID != 42 || string(creds.PrivateKeyPEM) != pemText {
		t.Fatalf("stored: %+v ok=%v err=%v", creds, ok, err)
	}
	info, _ := os.Stat(filepath.Join(f.stateDir, "app.pem"))
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode %v", info.Mode().Perm())
	}
}

func TestAppCreateCallbackRejectsBadState(t *testing.T) {
	t.Parallel()
	called := false
	f := newFlow(t, func(context.Context, string) (manifestConversion, error) {
		called = true
		return manifestConversion{}, nil
	})
	for _, q := range []string{"code=abc&state=wrong", "code=abc", "state=state-123"} {
		rec2 := httptest.NewRecorder()
		f.handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/callback?"+q, nil))
		if rec2.Code != http.StatusBadRequest {
			t.Fatalf("%q: code=%d", q, rec2.Code)
		}
	}
	if called {
		t.Fatal("exchange ran with an invalid state")
	}
}

func TestAppCreateExchangeFailureLeavesNothingStored(t *testing.T) {
	t.Parallel()
	f := newFlow(t, func(context.Context, string) (manifestConversion, error) {
		return manifestConversion{}, errors.New("github: HTTP 422: expired")
	})
	rec := httptest.NewRecorder()
	f.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/callback?code=abc&state=state-123", nil))
	if body := rec.Body.String(); rec.Code != http.StatusBadGateway || !strings.Contains(body, "The App was not created") || strings.Contains(body, "422") {
		t.Fatalf("code=%d body=%s", rec.Code, body)
	}
	if res := <-f.done; res.err == nil {
		t.Fatal("want the error reported")
	}
	if _, ok, _ := github.LoadAppCredentials(f.stateDir); ok {
		t.Fatal("credentials stored after a failed exchange")
	}
}

func TestAppActionURLForOrganization(t *testing.T) {
	t.Parallel()
	if got := appActionURL("https://github.com/", "my org"); got != "https://github.com/organizations/my%20org/settings/apps/new" {
		t.Fatal(got)
	}
}

func TestIdentityOfFallsBackToToken(t *testing.T) {
	t.Parallel()
	id := fleet.IdentityOf(nil, "gh", true, func() int { return 4000 })(context.Background(), "acme/web")
	if id.Kind != "token" || id.Name != "gh" || id.Remaining == nil || *id.Remaining != 4000 {
		t.Fatalf("%+v", id)
	}
	none := fleet.IdentityOf(nil, "", false, func() int { return -1 })(context.Background(), "acme/web")
	if none.Kind != "none" {
		t.Fatalf("%+v", none)
	}
}
