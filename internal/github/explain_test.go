package github

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestExplainSaysWhatIsWrongAndWhatHelps(t *testing.T) {
	t.Setenv("MITOSHI_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	reset := time.Date(2026, 12, 20, 14, 5, 0, 0, time.Local)
	for name, tc := range map[string]struct {
		err   error
		wants []string
	}{
		"a wrong token":        {&APIError{Status: 401, Message: "Bad credentials"}, []string{"refused the token of the gh CLI (Bad credentials). Sign in again with gh auth login."}},
		"an unknown run":       {&APIError{Status: 404, Message: "Not Found"}, []string{"knows no such run or repository", "may not see it", "private repository", "gh auth status"}},
		"single sign-on":       {&APIError{Status: 403, Message: "Resource protected by organization SAML enforcement. You must grant your Personal Access token access to this organization."}, []string{"single sign-on", "gh auth login"}},
		"a token without read": {&APIError{Status: 403, Message: "Resource not accessible by personal access token"}, []string{"Resource not accessible", "read access to the Actions"}},
		"an expired log":       {&APIError{Status: 410, Message: "Gone"}, []string{"deleted it", "limited time"}},
		"a problem of GitHub":  {&APIError{Status: 502, Message: "Bad Gateway"}, []string{"HTTP 502", "githubstatus.com"}},
		"anything else":        {&APIError{Status: 422, Message: "No commit found"}, []string{"HTTP 422: No commit found."}},
		"the hourly limit":     {fmt.Errorf("runs: %w", &RateLimitError{Reset: reset}), []string{"hourly limit", "opens again at 14:05"}},
		"no network":           {fmt.Errorf("github: GET request failed: %w", &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "api.github.com"}}), []string{"could not be reached", "no such host", "HTTPS_PROXY"}},
		"no answer in time":    {fmt.Errorf("github: %w", context.DeadlineExceeded), []string{"did not answer in time"}},
	} {
		text := Explain(tc.err).Error()
		if !errors.Is(Explain(tc.err), tc.err) {
			t.Errorf("%s: the cause is lost", name)
		}
		for _, want := range tc.wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q: %s", name, want, text)
			}
		}
	}
	signed := &url.Error{Op: "Get", URL: "https://logs.example.net/9.txt?sig=secret", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}
	if text := Explain(fmt.Errorf("log: %w", signed)).Error(); !strings.Contains(text, "connection refused") || strings.Contains(text, "secret") || strings.Contains(text, "example.net/") {
		t.Errorf("a signed address is printed, or the reason is lost: %s", text)
	}
	t.Setenv("GH_TOKEN", "x")
	if text := Explain(&APIError{Status: 401, Message: "Bad credentials"}).Error(); !strings.Contains(text, "the token from GH_TOKEN (Bad credentials). Set a valid one there, or take GH_TOKEN away") {
		t.Errorf("the place of the token and its repair are not named: %s", text)
	}
	for _, err := range []error{nil, context.Canceled, errors.New("disk full")} {
		if got := Explain(err); got != err {
			t.Errorf("Explain(%v) = %v", err, got)
		}
	}
}
