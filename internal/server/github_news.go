package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
)

const (
	githubWeb     = "https://github.com"
	readOnlyToken = "/settings/personal-access-tokens/new?name=Mitoshi&actions=read&contents=read&pull_requests=read"
	anyToken      = "/settings/tokens"
)

func tokenPage(web string) string {
	if web == githubWeb {
		return web + readOnlyToken
	}
	return web + anyToken
}

func whereToMakeOne(web string) string {
	if web == githubWeb {
		return "This page fills in what it may read, only choose \"All repositories\" on it:\n  " + tokenPage(web)
	}
	return "It has to read Actions, Contents and Pull requests:\n  " + tokenPage(web)
}

func withTokenPage(ask func(context.Context) github.Status, web string) func(context.Context) github.Status {
	return func(ctx context.Context) github.Status {
		st := github.Status{Source: "none"}
		if ask != nil {
			st = ask(ctx)
		}
		st.TokenPage = tokenPage(web)
		return st
	}
}

func startWith(name string) string {
	return "\nThen start Mitoshi again with it:\n  export " + name + "=<token>"
}

func howToSignIn(web string, gh bool) string {
	const want = "To see the runs of your repositories, "
	token := "make a token. " + whereToMakeOne(web) + startWith("MITOSHI_TOKEN")
	switch {
	case web != githubWeb:
		return want + token
	case gh:
		return want + "sign in to GitHub in another terminal. Mitoshi notices it and goes on by itself:\n  gh auth login"
	}
	return want + "install the GitHub CLI, https://cli.github.com, and sign in with it.\nMitoshi notices it and goes on by itself:\n  gh auth login\nOr " + token
}

type githubNews struct {
	to          io.Writer
	source, web string

	mu              sync.Mutex
	trouble, limits string
	kept            int
}

func (n *githubNews) answered(err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	text := ""
	if err != nil {
		text = whyNotRead(err, n.source, n.web)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case text == n.trouble:
	case text == "":
		say(n.to, "mitoshi: GitHub answers again.")
	default:
		say(n.to, "mitoshi:", text)
	}
	n.trouble = text
}

func (n *githubNews) listed(res discover.Result, most int, owners []string, err error) {
	n.answered(err)
	if err != nil {
		return
	}
	text := leftOut(res, most, owners)
	n.mu.Lock()
	defer n.mu.Unlock()
	if text != "" && text != n.limits {
		say(n.to, "mitoshi:", text)
	}
	n.limits = text
}

func (n *githubNews) keptOut(orgs int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if orgs > 0 && orgs != n.kept {
		say(n.to, "mitoshi:", signOnFirst(orgs, n.source, n.web))
	}
	n.kept = orgs
}

func signOnFirst(orgs int, source, web string) string {
	missing := "The repositories of 1 organization are missing: its single sign-on (SSO) has not let this token in yet. "
	if orgs > 1 {
		missing = fmt.Sprintf("The repositories of %d organizations are missing: their single sign-on (SSO) has not let this token in yet. ", orgs)
	}
	if source == github.SourceGH {
		return missing + "Sign in on the page of the organization in your browser, then sign in with gh again and start Mitoshi again:\n  " + web + "/orgs/<organization>/sso\n  gh auth login"
	}
	return missing + "Choose Configure SSO beside the token on this page, then press refresh in Mitoshi:\n  " + web + anyToken
}

func whyNotRead(err error, source, web string) string {
	var limit *github.RateLimitError
	var api *github.APIError
	switch {
	case errors.As(err, &limit):
		return "GitHub answers this token again at " + limit.Reset.Local().Format("15:04") + ", its limit of an hour is used up. Until then you see what was read before."
	case errors.As(err, &api) && api.Status == http.StatusUnauthorized && source == github.SourceGH:
		return "GitHub refuses the token of the gh CLI, it may have expired. Sign in again in another terminal, and Mitoshi goes on by itself:\n  gh auth login"
	case errors.As(err, &api) && api.Status == http.StatusUnauthorized:
		return "GitHub refuses the token in " + source + ", it may have expired or lost a character. Make another one. " + whereToMakeOne(web) + startWith(source)
	case errors.As(err, &api):
		return fmt.Sprintf("GitHub does not tell this token which repositories there are (%d, %s). Name yours with --repo owner/name.", api.Status, api.Message)
	}
	return "GitHub cannot be reached from this machine: " + rootOf(err) + ". Until it answers, you see only what was read before."
}

func rootOf(err error) string {
	for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
		err = next
	}
	return strings.TrimSuffix(err.Error(), ".")
}

func aboutConnection(err error) bool {
	var api *github.APIError
	if errors.As(err, &api) {
		return api.Status == http.StatusUnauthorized
	}
	return errors.Unwrap(err) != nil || errors.As(err, new(*github.RateLimitError))
}

func leftOut(res discover.Result, most int, owners []string) string {
	if !res.Capped {
		return ""
	}
	whose, more := "that you can see", ""
	if len(owners) > 0 {
		whose = "of " + strings.Join(owners, " and ")
	} else {
		more = "--org <owner> chooses whose, "
	}
	if most < fleet.MaxFollowed && res.Found > most {
		more += fmt.Sprintf("--max-repos %d takes more, ", fleet.MaxFollowed)
	}
	return fmt.Sprintf("it follows %d repositories %s, those with the newest push. %s--repo owner/name adds one.", min(res.Found, most), whose, more)
}
