package guard

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func TestPolicyAdmitsOnlyTheStyleOfThePage(t *testing.T) {
	t.Parallel()
	const first, second = "body{margin:0}", ".boot{\n  display: grid;\n}"
	for name, tc := range map[string]struct {
		page string
		want string
	}{
		"no page":          {"", ContentSecurityPolicy},
		"no style":         {"<head><title>x</title></head>", ContentSecurityPolicy},
		"one style":        {"<style>" + first + "</style>", strings.Replace(ContentSecurityPolicy, "style-src 'self'", "style-src 'self' "+hashOf(first), 1)},
		"over two lines":   {"<style>" + second + "</style>", strings.Replace(ContentSecurityPolicy, "style-src 'self'", "style-src 'self' "+hashOf(second), 1)},
		"two styles":       {"<style>" + first + "</style><p>x</p><style>" + second + "</style>", strings.Replace(ContentSecurityPolicy, "style-src 'self'", "style-src 'self' "+hashOf(first)+" "+hashOf(second), 1)},
		"a script as well": {"<script>alert(1)</script><style>" + first + "</style>", strings.Replace(ContentSecurityPolicy, "style-src 'self'", "style-src 'self' "+hashOf(first), 1)},
	} {
		if got := PolicyFor([]byte(tc.page)); got != tc.want {
			t.Errorf("%s: policy = %q, want %q", name, got, tc.want)
		}
	}
}

func TestEveryAnswerCarriesThePolicyOfThePage(t *testing.T) {
	t.Parallel()
	page := []byte("<style>body{margin:0}</style>")
	g := New(Config{Page: page})
	rec := httptest.NewRecorder()
	g.SecureHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/runs", nil))
	got := rec.Header().Get("Content-Security-Policy")
	if got != PolicyFor(page) || !strings.Contains(got, hashOf("body{margin:0}")) || !strings.Contains(got, "script-src 'self';") {
		t.Fatalf("policy = %q", got)
	}
}

func TestOnlyGitHubComShowsPictures(t *testing.T) {
	t.Parallel()
	page := []byte("<style>body{margin:0}</style>")
	for name, tc := range map[string]struct {
		other bool
		want  string
	}{
		"github.com":     {false, "img-src 'self' data: https://avatars.githubusercontent.com https://github.com;"},
		"another GitHub": {true, "img-src 'self' data:;"},
	} {
		got := New(Config{Page: page, OtherGitHub: tc.other}).csp
		if !strings.Contains(got, tc.want) || !strings.Contains(got, hashOf("body{margin:0}")) || tc.other && strings.Contains(got, "https:") {
			t.Errorf("%s: %s", name, got)
		}
	}
}
