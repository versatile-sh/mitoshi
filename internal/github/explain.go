package github

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Explanation is an error of GitHub in words for a person: why there is no answer and what helps. It unwraps to the error it explains.
type Explanation struct {
	Text string
	err  error
}

// Error implements error.
func (e *Explanation) Error() string { return e.Text }

// Unwrap returns the error that was explained.
func (e *Explanation) Unwrap() error { return e.err }

// Explain puts an error of GitHub into words, as an *Explanation; an error with another cause is returned as it is.
func Explain(err error) error {
	if text := explain(err); text != "" {
		return &Explanation{Text: text, err: err}
	}
	return err
}

func explain(err error) string {
	var limited *RateLimitError
	var refused *APIError
	var network net.Error
	switch {
	case err == nil, errors.Is(err, context.Canceled):
		return ""
	case errors.As(err, &limited):
		return "the hourly limit of requests to GitHub is used up. " + opensAgain(limited.Reset)
	case errors.As(err, &refused):
		return explainAnswer(refused)
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return "GitHub did not answer in time. Try again in a moment."
	case errors.As(err, &network):
		return fmt.Sprintf("GitHub could not be reached (%v). Check the network of this machine, and HTTPS_PROXY when it is behind a proxy.", withoutAddress(network))
	}
	return ""
}

func withoutAddress(err error) error {
	var request *url.Error
	if errors.As(err, &request) {
		return withoutAddress(request.Err)
	}
	return err
}

func opensAgain(at time.Time) string {
	if at.IsZero() {
		return "Try again later."
	}
	return "It opens again at " + at.Local().Format("15:04") + "."
}

func explainAnswer(e *APIError) string {
	said := strings.TrimSuffix(e.Message, ".")
	switch {
	case e.Status == http.StatusUnauthorized:
		place, help := "of the gh CLI", "Sign in again with gh auth login."
		if _, name := tokenVariable(); name != "" {
			place, help = "from "+name, "Set a valid one there, or take "+name+" away and sign in with gh auth login."
		}
		return fmt.Sprintf("GitHub refused the token %s (%s). %s", place, said, help)
	case e.Status == http.StatusNotFound:
		return "GitHub knows no such run or repository, or this token may not see it. Check the address. A private repository needs a token that may read it and its Actions; gh auth status shows which account is signed in."
	case e.Status == http.StatusForbidden && strings.Contains(said, "SAML"):
		return "the organization takes only a token that was approved for its single sign-on. Sign in again with gh auth login, or approve the token on GitHub under Settings, Developer settings, Personal access tokens."
	case e.Status == http.StatusForbidden:
		return fmt.Sprintf("GitHub does not let this token read it (%s). The token needs read access to the Actions of the repository.", said)
	case e.Status == http.StatusGone:
		return fmt.Sprintf("GitHub has deleted it (%s). It keeps logs and artifacts for a limited time.", said)
	case e.Status >= http.StatusInternalServerError:
		return fmt.Sprintf("GitHub has a problem of its own (HTTP %d, %s). Try again in a few minutes; www.githubstatus.com says more.", e.Status, said)
	}
	return fmt.Sprintf("GitHub answered HTTP %d: %s.", e.Status, said)
}
