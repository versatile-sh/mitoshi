package auth

import (
	"context"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// WithoutGitHub reports whether the session has no GitHub account and holds a binding that needs none.
func (s *Session) WithoutGitHub() bool {
	return !s.linked && s.sub != "" && len(rbac.OnlyWithoutGitHub(s.grants)) > 0
}

// Admitted reports whether the session can be served data at all: it has a GitHub account, or a binding that needs none.
func (s *Session) Admitted() bool { return s.linked || s.WithoutGitHub() }

// Named is the login of the person, or the email or the subject when there is no GitHub account.
func (s *Session) Named() string {
	for _, v := range []string{s.login, s.email} {
		if v != "" {
			return v
		}
	}
	return s.sub
}

func (s *Session) settle(in *arrival) {
	if !s.WithoutGitHub() {
		return
	}
	s.exp, in.access = s.cap, " access=without-github"
	if !slices.ContainsFunc(s.grants, func(g rbac.Grant) bool { return !g.WithoutGitHub }) {
		in.next = pathHome
	}
}

func lostEverything(before, after *Session) bool {
	return (len(after.grants) == 0 && before.linked) || (before.WithoutGitHub() && !after.WithoutGitHub())
}

// AppRepoInfo reads the repository with the GitHub App; ok is false without an App, when GitHub refuses it and when the repository answers under another name.
// The answer is kept as long as the one of a person, and forgotten by the same notices.
func (a *Auth) AppRepoInfo(ctx context.Context, repo string) (RepoMeta, bool) {
	if a.AppReader == nil {
		return RepoMeta{}, false
	}
	return a.repoInfo(ctx, "\x00"+strings.ToLower(repo), repo, true, func() (core.RepoReader, error) { return a.AppReader(ctx) })
}
