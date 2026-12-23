package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/github"
)

func TestTheTerminalSaysOnceWhyGitHubIsNotRead(t *testing.T) {
	t.Parallel()
	refused := &github.APIError{Status: 401, Message: "Bad credentials"}
	away := fmt.Errorf("github: GET request failed: %w", &net.OpError{Op: "dial", Err: errors.New("lookup api.github.com: no such host")})
	at := time.Date(2026, 12, 23, 9, 5, 0, 0, time.Local)
	for name, c := range map[string]struct {
		source string
		said   []error
		want   string
	}{
		"nothing to say": {"gh", []error{nil, context.Canceled, nil}, ""},
		"the token of gh": {"gh", []error{refused, refused}, `mitoshi: GitHub refuses the token of the gh CLI, it may have expired. Sign in again in another terminal, and Mitoshi goes on by itself:
  gh auth login
`},
		"a token of the environment": {"GH_TOKEN", []error{refused}, `mitoshi: GitHub refuses the token in GH_TOKEN, it may have expired or lost a character. Make another one. This page fills in what it may read, only choose "All repositories" on it:
  https://github.com/settings/personal-access-tokens/new?name=Mitoshi&actions=read&contents=read&pull_requests=read
Then start Mitoshi again with it:
  export GH_TOKEN=<token>
`},
		"no network, and back": {"gh", []error{away, away, nil, nil}, `mitoshi: GitHub cannot be reached from this machine: lookup api.github.com: no such host. Until it answers, you see only what was read before.
mitoshi: GitHub answers again.
`},
		"the limit": {"gh", []error{&github.RateLimitError{Reset: at}}, `mitoshi: GitHub answers this token again at 09:05, its limit of an hour is used up. Until then you see what was read before.
`},
		"a token that may not list": {"GITHUB_TOKEN", []error{&github.APIError{Status: 403, Message: "Resource not accessible by integration"}}, `mitoshi: GitHub does not tell this token which repositories there are (403, Resource not accessible by integration). Name yours with --repo owner/name.
`},
	} {
		var out strings.Builder
		n := &githubNews{to: &out, source: c.source, web: githubWeb}
		for _, err := range c.said {
			n.answered(err)
		}
		if out.String() != c.want {
			t.Errorf("%s:\n%s", name, out.String())
		}
	}
}

func TestATokenIsMadeOnTheGitHubThatIsRead(t *testing.T) {
	t.Parallel()
	known := func(context.Context) github.Status { return github.Status{Source: "GH_TOKEN", Connected: true} }
	if st := withTokenPage(known, "https://ghes.example.org")(t.Context()); !st.Connected || st.TokenPage != "https://ghes.example.org/settings/tokens" {
		t.Errorf("an Enterprise Server: %+v", st)
	}
	const want = `To see the runs of your repositories, make a token. It has to read Actions, Contents and Pull requests:
  https://ghes.example.org/settings/tokens
Then start Mitoshi again with it:
  export MITOSHI_TOKEN=<token>`
	if got := howToSignIn("https://ghes.example.org", true); got != want {
		t.Errorf("an Enterprise Server: %s", got)
	}
}

func TestTheTerminalSaysWhichRepositoriesAreLeftOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		res    discover.Result
		most   int
		owners []string
		want   string
	}{
		"all of them": {discover.Result{Found: 69}, 100, nil, ""},
		"more than it takes": {discover.Result{Found: 196, Capped: true}, 100, nil,
			"mitoshi: it follows 100 repositories that you can see, those with the newest push. --org <owner> chooses whose, --max-repos 200 takes more, --repo owner/name adds one.\n"},
		"more than it can take": {discover.Result{Found: 390, Capped: true}, 200, nil,
			"mitoshi: it follows 200 repositories that you can see, those with the newest push. --org <owner> chooses whose, --repo owner/name adds one.\n"},
		"those of two owners": {discover.Result{Found: 69, Capped: true}, 100, []string{"acme", "widgets"},
			"mitoshi: it follows 69 repositories of acme and widgets, those with the newest push. --repo owner/name adds one.\n"},
	} {
		var out strings.Builder
		n := &githubNews{to: &out, source: "gh", web: githubWeb}
		for range 2 {
			n.listed(c.res, c.most, c.owners, nil)
		}
		if out.String() != c.want {
			t.Errorf("%s: %s", name, out.String())
		}
	}
}

func TestTheTerminalSaysOnceThatASingleSignOnKeepsRepositoriesBack(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		source, web string
		orgs        []int
		want        string
	}{
		"nobody is missing": {"gh", githubWeb, []int{0, 0}, ""},
		"with the token of gh": {"gh", githubWeb, []int{1, 1, 0}, `mitoshi: The repositories of 1 organization are missing: its single sign-on (SSO) has not let this token in yet. Sign in on the page of the organization in your browser, then sign in with gh again and start Mitoshi again:
  https://github.com/orgs/<organization>/sso
  gh auth login
`},
		"with a token of an Enterprise Server": {"GH_TOKEN", "https://ghes.example.org", []int{2}, `mitoshi: The repositories of 2 organizations are missing: their single sign-on (SSO) has not let this token in yet. Choose Configure SSO beside the token on this page, then press refresh in Mitoshi:
  https://ghes.example.org/settings/tokens
`},
	} {
		var out strings.Builder
		n := &githubNews{to: &out, source: c.source, web: c.web}
		for _, orgs := range c.orgs {
			n.keptOut(orgs)
		}
		if out.String() != c.want {
			t.Errorf("%s: %s", name, out.String())
		}
	}
}
